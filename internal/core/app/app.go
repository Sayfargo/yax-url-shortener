// Package app отвечает за оркестрацию, сборку и жизненный цикл всего приложения.
// Он инициализирует зависимости, настраивает маршрутизацию, управляет
// переключением репозиториев и обеспечивает graceful shutdown.
package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	_ "net/http/pprof"

	"github.com/Sayfargo/yax-url-shortener/certs"
	"github.com/Sayfargo/yax-url-shortener/internal/audit"
	"github.com/Sayfargo/yax-url-shortener/internal/config"
	"github.com/Sayfargo/yax-url-shortener/internal/core/auth"
	"github.com/Sayfargo/yax-url-shortener/internal/core/cache"
	"github.com/Sayfargo/yax-url-shortener/internal/core/db/postgres"
	"github.com/Sayfargo/yax-url-shortener/internal/core/filestorage"
	"github.com/Sayfargo/yax-url-shortener/internal/core/grpcserver"
	"github.com/Sayfargo/yax-url-shortener/internal/core/httpserver"
	"github.com/Sayfargo/yax-url-shortener/internal/core/transport/http/middleware"
	"github.com/Sayfargo/yax-url-shortener/internal/grpcapi"
	"github.com/Sayfargo/yax-url-shortener/internal/handler"
	"github.com/Sayfargo/yax-url-shortener/internal/repository/url"
	"github.com/Sayfargo/yax-url-shortener/internal/service"
	"github.com/Sayfargo/yax-url-shortener/pkg/generator"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// App инкапсулирует в себе все ключевые компоненты запущенного приложения:
// HTTP-сервер, пулы соединений и слой бизнес-логики.
type App struct {
	// server управляет жизненным циклом HTTP-сервера.
	server *httpserver.HTTPServer
	// gRPCServer управляет жизненным циклом gRPC-сервера.
	gRPCServer *grpcserver.GRPCServer
	// db хранит пул соединений с PostgreSQL. Может быть nil, если выбран другой тип хранилища.
	db *pgxpool.Pool
	// storage управляет дескриптором файла для сохранения кэша на диск. Может быть nil.
	storage *filestorage.FileStorage
	// svc представляет собой слой ключевой бизнес-логики по сокращению URL.
	svc *service.URLShortenerService
	// auditFileSub пишет события аудита в файл. Может быть nil.
	auditFileSub *audit.FileSubscriber
	auditSvc     *audit.AuditService
}

const (
	defaultSecretKey = "0123456789abcdef0123456789abcdef"
	alphabet         = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	size             = 8

	auditBufferSize = 1024
	auditWorkers    = 16
	auditTimeout    = 15 * time.Second
	shutdownTimeout = 5 * time.Second
)

// New создает, связывает зависимости и инициализирует новый экземпляр [App].
//
// Если любой из шагов завершается ошибкой, все уже открытые ресурсы закрываются.
func New(cfg *config.Config, log *slog.Logger) (_ *App, err error) {
	app := &App{}

	// Единая точка очистки: срабатывает при любом возврате с ошибкой.
	defer func() {
		if err != nil {
			err = errors.Join(err, app.close())
		}
	}()

	repo, err := app.initStorage(cfg, log)
	if err != nil {
		return nil, err
	}

	if err := app.initAudit(cfg, log); err != nil {
		return nil, err
	}

	if err := app.initService(cfg, log, repo); err != nil {
		return nil, err
	}

	if err := app.initServers(cfg, log); err != nil {
		return nil, err
	}

	return app, nil
}

// initStorage поднимает репозиторий нужного типа (DB, File, In-Memory).
// Открытые ресурсы сразу сохраняются в App, чтобы close мог их освободить.
func (a *App) initStorage(cfg *config.Config, log *slog.Logger) (service.URLRepository, error) {
	switch storageType := cfg.StorageType(); storageType {
	case config.StorageTypeDB:
		db, err := postgres.New(*cfg.DB, log)
		if err != nil {
			log.Error("failed to create db connection pool", "err", err)
			return nil, fmt.Errorf("database initialize: %w", err)
		}
		a.db = db

		return url.NewPgRepo(db), nil

	case config.StorageTypeFile:
		fileStorage, err := filestorage.Init(cfg.FileStorage)
		if err != nil {
			log.Error("failed to initialize file storage", "err", err)
			return nil, fmt.Errorf("file storage init: %w", err)
		}
		a.storage = fileStorage

		log.Info(
			"initialized file storage with cache repository",
			"file_storage_path", cfg.FileStorage.FilePath,
		)

		repo, err := url.NewFileInMemoryRepository(url.NewInMemoryRepo(cache.Init()), fileStorage)
		if err != nil {
			log.Error("failed to initialize file cache repository", "err", err)
			return nil, fmt.Errorf("restore cache: %w", err)
		}

		return repo, nil

	case config.StorageTypeMemory:
		log.Info("initialized only cache repository")

		return url.NewInMemoryRepo(cache.Init()), nil

	default:
		return nil, fmt.Errorf("unknown storage type: %v", storageType)
	}
}

// initAudit настраивает подписчиков аудита (в файл и/или по HTTP) и сам сервис аудита.
func (a *App) initAudit(cfg *config.Config, log *slog.Logger) error {
	publisher := audit.NewPublisher()

	if cfg.Audit.File != "" {
		fileSub, err := audit.NewFileSubscriber(cfg.Audit.File)
		if err != nil {
			log.Error("failed to initialize file subscriber for audit", "err", err)
			return fmt.Errorf("audit file subscriber init: %w", err)
		}
		a.auditFileSub = fileSub
		publisher.Subscribe(fileSub)
	}

	if cfg.Audit.URL != "" {
		publisher.Subscribe(audit.NewHTTPSubscriber(cfg.Audit.URL))
	}

	a.auditSvc = audit.NewAuditService(publisher, log, auditBufferSize, auditWorkers, auditTimeout)

	return nil
}

// initService создает генератор коротких кодов и сервис бизнес-логики.
func (a *App) initService(cfg *config.Config, log *slog.Logger, repo service.URLRepository) error {
	gen, err := generator.New(alphabet, size)
	if err != nil {
		log.Error("failed to initialize generator", "err", err)
		return fmt.Errorf("id generator init: %w", err)
	}

	a.svc = service.New(repo, gen, cfg.Common.BaseURL, log)

	return nil
}

// initServers собирает роутер, TLS-конфиг, HTTP- и gRPC-серверы.
func (a *App) initServers(cfg *config.Config, log *slog.Logger) error {
	key := secretKey(log)

	router, err := a.newRouter(cfg, log, key)
	if err != nil {
		return err
	}

	tlsCfg, err := newTLSConfig(cfg)
	if err != nil {
		log.Error("failed to initialize tls", "err", err)
		return err
	}

	grpcAPI := grpcapi.NewServer(a.svc, log, a.auditSvc)

	a.server = httpserver.New(router, cfg.HTTPServer, log, tlsCfg)
	a.gRPCServer = grpcserver.New(log, cfg.GRPCServer.Addr, tlsCfg, key, grpcAPI)

	return nil
}

// newRouter настраивает middleware и регистрирует все группы эндпоинтов.
func (a *App) newRouter(cfg *config.Config, log *slog.Logger, key string) (*chi.Mux, error) {
	router := chi.NewRouter()
	router.Use(middleware.Logging(log))
	router.Use(middleware.GzipCompress())
	router.Mount("/debug", chimiddleware.Profiler())

	h := handler.New(a.svc, log, a.db, a.auditSvc)
	h.RegisterPublicAPI(router)

	router.Group(func(r chi.Router) {
		r.Use(middleware.Auth(auth.NewTokenManager(key)))
		h.RegisterPrivateAPI(r)
	})

	subnetAuth, err := middleware.SubnetAuth(cfg.Common.TrustedSubnet, log)
	if err != nil {
		log.Error("subnet auth", "err", err)
		return nil, fmt.Errorf("init subnet auth middleware: %w", err)
	}
	router.Group(func(r chi.Router) {
		r.Use(subnetAuth)
		h.RegisterTrustedSubnetAPI(r)
	})

	return router, nil
}

// secretKey читает ключ из CK_KEY. Если он не задан, используется ключ по умолчанию.
func secretKey(log *slog.Logger) string {
	if key := os.Getenv("CK_KEY"); key != "" {
		return key
	}

	log.Warn("CK_KEY is not set, using insecure default secret key")

	return defaultSecretKey
}

// newTLSConfig возвращает nil без ошибки, если HTTPS выключен.
func newTLSConfig(cfg *config.Config) (*tls.Config, error) {
	if !cfg.Common.EnableHTTPS {
		return nil, nil
	}

	cert, err := certs.LoadOrGenerateCert(cfg.Common.CertFile, cfg.Common.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load or generate cert: %w", err)
	}

	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// close освобождает все открытые ресурсы. Безопасен для частично инициализированного App.
func (a *App) close() error {
	var errs error

	if a.storage != nil {
		if err := a.storage.Close(); err != nil {
			errs = errors.Join(errs, fmt.Errorf("file storage close: %w", err))
		}
	}

	if a.auditFileSub != nil {
		if err := a.auditFileSub.Close(); err != nil {
			errs = errors.Join(errs, fmt.Errorf("audit file sub close: %w", err))
		}
	}

	if a.db != nil {
		a.db.Close()
	}

	return errs
}

// Run запускает асинхронные воркеры и разворачивает HTTP- и gRPC-серверы.
// Метод блокирует текущую горутину, пока не будет отменен контекст
// или один из серверов не завершится с ошибкой.
//
// Перед завершением все активные ресурсы закрываются через close.
func (a *App) Run(ctx context.Context) (errs error) {
	defer func() {
		errs = errors.Join(errs, a.close())
	}()

	g, gctx := errgroup.WithContext(ctx)

	a.svc.StartDeleteWorker(gctx)
	a.auditSvc.StartAuditWorkerPool(gctx)

	g.Go(func() error { return a.server.Run(gctx) })
	g.Go(func() error { return a.gRPCServer.Run(gctx) })

	errs = g.Wait()

	a.svc.Wait()

	graceCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	a.auditSvc.Shutdown(graceCtx)

	return errs
}

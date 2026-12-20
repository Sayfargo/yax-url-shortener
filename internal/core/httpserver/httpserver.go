package httpserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// HTTPServer инкапсулирует стандартный HTTP-сервер и логер для управления
// его жизненным циклом.
type HTTPServer struct {
	sv          *http.Server
	log         *slog.Logger
	enableHTTPS bool
	tlsConfig   *tls.Config
}

// New создает и инициализирует новый экземпляр [HTTPServer] с переданным
// маршрутизатором (обработчиком запросов) и конфигурацией.
func New(handler http.Handler, cfg *Config, log *slog.Logger, tlsConfig *tls.Config) *HTTPServer {
	return &HTTPServer{
		sv: &http.Server{
			Addr:    cfg.Addr,
			Handler: handler,
		},
		log:         log,
		enableHTTPS: cfg.EnableHTTPS,
		tlsConfig:   tlsConfig,
	}
}

// Run запускает HTTP-сервер на прослушивание входящих соединений в отдельной горутине
// и блокирует текущий поток до возникновения ошибки или отмены контекста [context.Context].
//
// При отмене переданного контекста метод автоматически инициирует процесс плавной остановки
// (graceful shutdown), выделяя фиксированный таймаут на завершение активных запросов.
// Если плавный останов завершается неудачно, сервер принудительно закрывает соединения.
//
// Возвращает ошибку запуска или ошибку останова, если они возникли.
func (s *HTTPServer) Run(ctx context.Context) error {

	chErr := make(chan error, 1)

	go func() {
		s.log.Info(
			"starting http server",
			slog.String("Addr", s.sv.Addr),
		)

		if err := s.listenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			chErr <- err
		}
	}()

	select {
	case err := <-chErr:
		s.log.Error(
			"failed to start server",
			"err",
			err,
			slog.String("Addr", s.sv.Addr),
		)
		return fmt.Errorf("listen and serve: %w", err)
	case <-ctx.Done():
		s.log.Info(
			"server starting shutdown",
		)

		if err := s.shutdown(); err != nil {
			s.log.Error(
				"failed to shutdown",
				"err",
				err,
				slog.String("Addr", s.sv.Addr),
			)
			_ = s.sv.Close()
			return fmt.Errorf("failed to shutdown: %w", err)
		}
	}

	s.log.Info(
		"server successfully closed",
		slog.String("Addr", s.sv.Addr),
	)

	return nil
}

func (s *HTTPServer) listenAndServe() error {
	if s.tlsConfig != nil {
		s.sv.TLSConfig = s.tlsConfig
		return s.sv.ListenAndServeTLS("", "")
	}
	return s.sv.ListenAndServe()
}

func (s *HTTPServer) shutdown() error {

	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second*15)
	defer cancel()

	if err := s.sv.Shutdown(shutdownCtx); err != nil {
		return err
	}

	return nil

}

package httpserver

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"time"
)

// HTTPServer инкапсулирует стандартный HTTP-сервер и логер для управления
// его жизненным циклом.
type HTTPServer struct {
	sv          *http.Server
	log         *slog.Logger
	enableHTTPS bool
}

// New создает и инициализирует новый экземпляр [HTTPServer] с переданным
// маршрутизатором (обработчиком запросов) и конфигурацией.
func New(handler http.Handler, cfg *Config, log *slog.Logger) *HTTPServer {
	return &HTTPServer{
		sv: &http.Server{
			Addr:    cfg.Addr,
			Handler: handler,
		},
		log:         log,
		enableHTTPS: cfg.EnableHTTPS,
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

		if err := s.listenAndServe(s.enableHTTPS); err != nil && !errors.Is(err, http.ErrServerClosed) {
			chErr <- err
		}

		close(chErr)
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

func (s *HTTPServer) listenAndServe(enableHTTPS bool) error {
	if enableHTTPS {
		cert, err := generateSelfSignedCert()
		if err != nil {
			return fmt.Errorf("generate self signed certificate: %w", err)
		}
		s.sv.TLSConfig = &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		}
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

func generateSelfSignedCert() (tls.Certificate, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate key: %w", err)
	}
	// self signed cert
	keyUsage := x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign

	notBefore := time.Now().Add(-time.Minute)
	notAfter := notBefore.Add(365 * 24 * time.Hour)

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Country:      []string{"RU"},
			Organization: []string{"Praktikum"},
		},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              keyUsage,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		DNSNames:              []string{"localhost"},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, pub, priv)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create certificate: %w", err)
	}

	var certPEM bytes.Buffer
	if err := pem.Encode(&certPEM, &pem.Block{Type: "CERTIFICATE", Bytes: derBytes}); err != nil {
		return tls.Certificate{}, fmt.Errorf("pem encode cert: %w", err)
	}

	privBytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("marshal private key: %w", err)
	}

	var keyPEM bytes.Buffer
	if err := pem.Encode(&keyPEM, &pem.Block{Type: "PRIVATE KEY", Bytes: privBytes}); err != nil {
		return tls.Certificate{}, err
	}

	return tls.X509KeyPair(certPEM.Bytes(), keyPEM.Bytes())
}

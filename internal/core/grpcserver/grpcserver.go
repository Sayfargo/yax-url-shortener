package grpcserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	shortenv1 "github.com/Sayfargo/yax-url-shortener/api/shorten/v1"
	"github.com/Sayfargo/yax-url-shortener/internal/core/auth"
	"github.com/Sayfargo/yax-url-shortener/internal/core/transport/grpc/interceptor"
	"github.com/Sayfargo/yax-url-shortener/internal/grpcapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type GRPCServer struct {
	s    *grpc.Server
	l    *slog.Logger
	addr string
}

func New(l *slog.Logger, addr string, tlsConfig *tls.Config, secretKey string, serverAPI *grpcapi.ServerAPI) *GRPCServer {
	var opts []grpc.ServerOption

	if tlsConfig != nil {
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsConfig)))
	}

	opts = append(opts, grpc.UnaryInterceptor(
		interceptor.AuthInterceptor(auth.NewTokenManager(secretKey),
			shortenv1.ShortenerService_ExpandURL_FullMethodName),
	),
	)

	srv := grpc.NewServer(opts...)
	shortenv1.RegisterShortenerServiceServer(srv, serverAPI)
	return &GRPCServer{
		s:    srv,
		l:    l,
		addr: addr,
	}
}

func (s *GRPCServer) Run(ctx context.Context) error {
	if strings.TrimSpace(s.addr) == "" {
		return errors.New("grpc server address is empty")
	}

	lis, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.addr, err)
	}

	s.l.Info(
		"starting gGRPC server", slog.String("Addr", s.addr),
	)

	chErr := make(chan error, 1)
	go func() {
		chErr <- s.s.Serve(lis)
	}()

	select {
	case err := <-chErr:
		s.l.Error("failed to start gRPC server", "err", err, slog.String("addr", s.addr))
		return fmt.Errorf("listen and server: %w", err)
	case <-ctx.Done():
		s.l.Info("gRPC server starting shutdown")
		s.shutdown()
	}
	return nil
}

func (s *GRPCServer) shutdown() {
	stopped := make(chan struct{})
	go func() {
		s.s.GracefulStop()
		close(stopped)
	}()
	timer := time.NewTimer(time.Second * 15)
	defer timer.Stop()
	select {
	case <-stopped:
		s.l.Info("gRPC server succefully closed")
	case <-timer.C:
		s.l.Warn("gRPC server graceful shutdown timed out, forcing Stop()")
		s.s.Stop()
	}
}

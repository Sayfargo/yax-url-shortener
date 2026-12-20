package grpcserver

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type GRPCServer struct {
	s    *grpc.Server
	l    *slog.Logger
	addr string
}

func New(l *slog.Logger, addr string, tlsConfig *tls.Config) *GRPCServer {
	var opts []grpc.ServerOption

	if tlsConfig != nil {
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsConfig)))
	}

	srv := grpc.NewServer(opts...)
	// регистрация api слоя где описан функционал
	// shortenv1.RegisterShortenerServiceServer()
	return &GRPCServer{
		s:    srv,
		l:    l,
		addr: addr,
	}
}

func (s *GRPCServer) Run(ctx context.Context) error {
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

package grpcserver

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Sayfargo/yax-url-shortener/internal/grpcapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestGRPCServer_Run_EmptyAddress(t *testing.T) {
	tests := []struct {
		name string
		addr string
	}{
		{
			name: "empty string",
			addr: "",
		},
		{
			name: "whitespace only",
			addr: "   \t\n  ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := New(newDiscardLogger(), tt.addr, nil, "test-secret", &grpcapi.ServerAPI{})

			err := srv.Run(context.Background())

			require.Error(t, err)
			assert.ErrorContains(t, err, "grpc server address is empty")
		})
	}
}

func TestGRPCServer_Run_GracefulShutdown(t *testing.T) {
	srv := New(
		newDiscardLogger(),
		"127.0.0.1:0",
		nil,
		"test-secret",
		&grpcapi.ServerAPI{},
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Run(ctx)
	}()

	time.Sleep(50 * time.Millisecond)

	cancel()

	select {
	case err := <-errCh:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("GRPCServer.Run did not stop after context cancellation")
	}
}

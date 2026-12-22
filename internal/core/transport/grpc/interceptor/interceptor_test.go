package interceptor

import (
	"context"
	"errors"
	"net"
	"testing"

	pb "github.com/Sayfargo/yax-url-shortener/api/shorten/v1"
	shortenv1 "github.com/Sayfargo/yax-url-shortener/api/shorten/v1"
	"github.com/Sayfargo/yax-url-shortener/internal/core/transport/ctxkeys"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type stubTokenManager struct {
	parseFn func(token string) (string, error)
	issueFn func() (string, string, error)
}

func (s *stubTokenManager) ParseToken(token string) (string, error) {
	if s.parseFn != nil {
		return s.parseFn(token)
	}
	return "", errors.New("unexpected ParseToken call")
}

func (s *stubTokenManager) IssueToken() (string, string, error) {
	if s.issueFn != nil {
		return s.issueFn()
	}
	return "", "", errors.New("unexpected IssueToken call")
}

type testShortenerServer struct {
	pb.UnimplementedShortenerServiceServer
	onCall func(ctx context.Context)
}

func (s *testShortenerServer) ExpandURL(ctx context.Context, req *pb.URLExpandRequest) (*pb.URLExpandResponse, error) {
	if s.onCall != nil {
		s.onCall(ctx)
	}
	return &pb.URLExpandResponse{}, nil
}

func (s *testShortenerServer) ShortenURL(ctx context.Context, req *pb.URLShortenRequest) (*pb.URLShortenResponse, error) {
	if s.onCall != nil {
		s.onCall(ctx)
	}
	return &pb.URLShortenResponse{}, nil
}

func TestAuthInterceptor_Bufconn(t *testing.T) {
	const publicMethod = shortenv1.ShortenerService_ExpandURL_FullMethodName

	tests := []struct {
		name            string
		callPublic      bool
		incomingToken   string
		tokens          *stubTokenManager
		wantCode        codes.Code
		wantUserID      string
		wantHeaderToken string
	}{
		{
			name:       "skips auth for public method",
			callPublic: true,
			tokens:     &stubTokenManager{},
			wantCode:   codes.OK,
			wantUserID: "",
		},
		{
			name:          "valid Bearer token sets userID",
			incomingToken: "Bearer valid-token",
			tokens: &stubTokenManager{
				parseFn: func(token string) (string, error) {
					require.Equal(t, "valid-token", token)
					return "user-123", nil
				},
			},
			wantCode:   codes.OK,
			wantUserID: "user-123",
		},
		{
			name:          "invalid token returns Unauthenticated",
			incomingToken: "bad-token",
			tokens: &stubTokenManager{
				parseFn: func(token string) (string, error) {
					return "", errors.New("decrypt failed")
				},
			},
			wantCode: codes.Unauthenticated,
		},
		{
			name: "missing token issues new token in response header",
			tokens: &stubTokenManager{
				issueFn: func() (string, string, error) {
					return "new-user-456", "encrypted-new-token", nil
				},
			},
			wantCode:        codes.OK,
			wantUserID:      "new-user-456",
			wantHeaderToken: "encrypted-new-token",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lis := bufconn.Listen(1024 * 1024)
			srv := grpc.NewServer(grpc.UnaryInterceptor(AuthInterceptor(tt.tokens, publicMethod)))

			var gotUserID string
			pb.RegisterShortenerServiceServer(srv, &testShortenerServer{
				onCall: func(ctx context.Context) {
					gotUserID, _ = ctx.Value(ctxkeys.UserIDKey).(string)
				},
			})

			go func() { _ = srv.Serve(lis) }()
			t.Cleanup(srv.Stop)

			conn, err := grpc.NewClient(
				"passthrough:///bufnet",
				grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
					return lis.DialContext(ctx)
				}),
				grpc.WithTransportCredentials(insecure.NewCredentials()),
			)
			require.NoError(t, err)
			t.Cleanup(func() { _ = conn.Close() })

			client := pb.NewShortenerServiceClient(conn)

			ctx := context.Background()
			if tt.incomingToken != "" {
				ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("authorization", tt.incomingToken))
			}

			var respHeader metadata.MD
			if tt.callPublic {
				_, err = client.ExpandURL(ctx, &pb.URLExpandRequest{}, grpc.Header(&respHeader))
			} else {
				_, err = client.ShortenURL(ctx, &pb.URLShortenRequest{}, grpc.Header(&respHeader))
			}

			if tt.wantCode == codes.OK {
				require.NoError(t, err)
				assert.Equal(t, tt.wantUserID, gotUserID)
			} else {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, status.Code(err))
			}

			if tt.wantHeaderToken != "" {
				assert.Equal(t, []string{tt.wantHeaderToken}, respHeader.Get("authorization"))
			}
		})
	}
}

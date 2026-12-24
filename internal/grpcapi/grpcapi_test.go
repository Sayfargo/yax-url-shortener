package grpcapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	shortenv1 "github.com/Sayfargo/yax-url-shortener/api/shorten/v1"
	"github.com/Sayfargo/yax-url-shortener/internal/core/transport/ctxkeys"
	"github.com/Sayfargo/yax-url-shortener/internal/model"
	"github.com/Sayfargo/yax-url-shortener/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubURLShortener struct {
	createShortURLFn func(ctx context.Context, url, uid string) (string, error)
	getOriginalURLFn func(ctx context.Context, shortCode string) (string, error)
	getUserURLsFn    func(ctx context.Context, uid string) ([]model.UserURL, error)
}

func (s *stubURLShortener) CreateShortURL(ctx context.Context, url, uid string) (string, error) {
	if s.createShortURLFn != nil {
		return s.createShortURLFn(ctx, url, uid)
	}
	return "", nil
}

func (s *stubURLShortener) GetOriginalURL(ctx context.Context, shortCode string) (string, error) {
	if s.getOriginalURLFn != nil {
		return s.getOriginalURLFn(ctx, shortCode)
	}
	return "", nil
}

func (s *stubURLShortener) GetUserURLs(ctx context.Context, uid string) ([]model.UserURL, error) {
	if s.getUserURLsFn != nil {
		return s.getUserURLsFn(ctx, uid)
	}
	return nil, nil
}

type auditCall struct {
	userID string
	url    string
}

type stubAuditService struct {
	shortenCalls []auditCall
	followCalls  []auditCall
}

func (a *stubAuditService) Shorten(userID, url string) {
	a.shortenCalls = append(a.shortenCalls, auditCall{userID: userID, url: url})
}

func (a *stubAuditService) Follow(userID, url string) {
	a.followCalls = append(a.followCalls, auditCall{userID: userID, url: url})
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func ctxWithUID(uid string) context.Context {
	return context.WithValue(context.Background(), ctxkeys.UserIDKey, uid)
}

func TestServerAPI_ShortenURL(t *testing.T) {
	const (
		validUID = "user-123"
		rawURL   = "https://yandex.ru"
		shortURL = "http://localhost:8080/abc123"
	)

	tests := []struct {
		name           string
		ctx            context.Context
		reqURL         string
		createFn       func(ctx context.Context, url, uid string) (string, error)
		wantResult     string
		wantCode       codes.Code
		wantAuditCalls []auditCall
	}{
		{
			name:   "success",
			ctx:    ctxWithUID(validUID),
			reqURL: rawURL,
			createFn: func(_ context.Context, url, uid string) (string, error) {
				assert.Equal(t, rawURL, url)
				assert.Equal(t, validUID, uid)
				return shortURL, nil
			},
			wantResult:     shortURL,
			wantCode:       codes.OK,
			wantAuditCalls: []auditCall{{userID: validUID, url: rawURL}},
		},
		{
			name:   "conflict returns existing short url without error and without audit",
			ctx:    ctxWithUID(validUID),
			reqURL: rawURL,
			createFn: func(_ context.Context, _, _ string) (string, error) {
				return shortURL, service.ErrOriginalURLConflict
			},
			wantResult:     shortURL,
			wantCode:       codes.OK,
			wantAuditCalls: nil,
		},
		{
			name:           "empty url returns InvalidArgument",
			ctx:            ctxWithUID(validUID),
			reqURL:         "",
			wantCode:       codes.InvalidArgument,
			wantAuditCalls: nil,
		},
		{
			name:           "missing uid in context returns Unauthenticated",
			ctx:            context.Background(),
			reqURL:         rawURL,
			wantCode:       codes.Unauthenticated,
			wantAuditCalls: nil,
		},
		{
			name:           "empty uid in context returns Unauthenticated",
			ctx:            ctxWithUID(""),
			reqURL:         rawURL,
			wantCode:       codes.Unauthenticated,
			wantAuditCalls: nil,
		},
		{
			name:   "incorrect url error maps to InvalidArgument",
			ctx:    ctxWithUID(validUID),
			reqURL: rawURL,
			createFn: func(_ context.Context, _, _ string) (string, error) {
				return "", service.ErrIncorrectURL
			},
			wantCode:       codes.InvalidArgument,
			wantAuditCalls: nil,
		},
		{
			name:   "unexpected error maps to Internal",
			ctx:    ctxWithUID(validUID),
			reqURL: rawURL,
			createFn: func(_ context.Context, _, _ string) (string, error) {
				return "", errors.New("db failure")
			},
			wantCode:       codes.Internal,
			wantAuditCalls: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &stubURLShortener{createShortURLFn: tt.createFn}
			audit := &stubAuditService{}
			srv := NewServer(svc, discardLogger(), audit)

			urlStr := tt.reqURL
			req := shortenv1.URLShortenRequest_builder{
				Url: &urlStr,
			}.Build()

			resp, err := srv.ShortenURL(tt.ctx, req)

			if tt.wantCode != codes.OK {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, status.Code(err))
				assert.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, tt.wantResult, resp.GetResult())
			}

			assert.Equal(t, tt.wantAuditCalls, audit.shortenCalls)
		})
	}
}

func TestServerAPI_ExpandURL(t *testing.T) {
	const (
		shortID     = "abc123"
		originalURL = "https://yandex.ru"
	)

	tests := []struct {
		name           string
		reqID          string
		getOriginalFn  func(ctx context.Context, shortCode string) (string, error)
		wantResult     string
		wantCode       codes.Code
		wantAuditCalls []auditCall
	}{
		{
			name:  "success",
			reqID: shortID,
			getOriginalFn: func(_ context.Context, code string) (string, error) {
				assert.Equal(t, shortID, code)
				return originalURL, nil
			},
			wantResult:     originalURL,
			wantCode:       codes.OK,
			wantAuditCalls: []auditCall{{userID: "", url: originalURL}},
		},
		{
			name:           "empty id returns InvalidArgument",
			reqID:          "",
			wantCode:       codes.InvalidArgument,
			wantAuditCalls: nil,
		},
		{
			name:  "deleted url maps to FailedPrecondition",
			reqID: shortID,
			getOriginalFn: func(_ context.Context, _ string) (string, error) {
				return "", service.ErrURLIsDeleted
			},
			wantCode:       codes.FailedPrecondition,
			wantAuditCalls: nil,
		},
		{
			name:  "non-existent url maps to NotFound",
			reqID: shortID,
			getOriginalFn: func(_ context.Context, _ string) (string, error) {
				return "", service.ErrURLDoesNotExists
			},
			wantCode:       codes.NotFound,
			wantAuditCalls: nil,
		},
		{
			name:  "unexpected error maps to Internal",
			reqID: shortID,
			getOriginalFn: func(_ context.Context, _ string) (string, error) {
				return "", errors.New("storage timeout")
			},
			wantCode:       codes.Internal,
			wantAuditCalls: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &stubURLShortener{getOriginalURLFn: tt.getOriginalFn}
			audit := &stubAuditService{}
			srv := NewServer(svc, discardLogger(), audit)

			idStr := tt.reqID
			req := shortenv1.URLExpandRequest_builder{
				Id: &idStr,
			}.Build()

			resp, err := srv.ExpandURL(context.Background(), req)

			if tt.wantCode != codes.OK {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, status.Code(err))
				assert.Nil(t, resp)
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, tt.wantResult, resp.GetResult())
			}

			assert.Equal(t, tt.wantAuditCalls, audit.followCalls)
		})
	}
}

func TestServerAPI_ListUserURLs(t *testing.T) {
	const validUID = "user-123"

	tests := []struct {
		name        string
		ctx         context.Context
		getUserURLs func(ctx context.Context, uid string) ([]model.UserURL, error)
		wantItems   []model.UserURL
		wantCode    codes.Code
	}{
		{
			name: "success with multiple urls",
			ctx:  ctxWithUID(validUID),
			getUserURLs: func(_ context.Context, uid string) ([]model.UserURL, error) {
				assert.Equal(t, validUID, uid)
				return []model.UserURL{
					{ShortURL: "http://localhost:8080/1", OriginalURL: "https://example.com"},
					{ShortURL: "http://localhost:8080/2", OriginalURL: "https://example.com"},
				}, nil
			},
			wantItems: []model.UserURL{
				{ShortURL: "http://localhost:8080/1", OriginalURL: "https://example.com"},
				{ShortURL: "http://localhost:8080/2", OriginalURL: "https://example.com"},
			},
			wantCode: codes.OK,
		},
		{
			name: "ErrURLsNotFound returns empty list with OK status",
			ctx:  ctxWithUID(validUID),
			getUserURLs: func(_ context.Context, _ string) ([]model.UserURL, error) {
				return nil, service.ErrURLsNotFound
			},
			wantItems: []model.UserURL{},
			wantCode:  codes.OK,
		},
		{
			name:     "missing uid returns Unauthenticated",
			ctx:      context.Background(),
			wantCode: codes.Unauthenticated,
		},
		{
			name:     "empty uid returns Unauthenticated",
			ctx:      ctxWithUID(""),
			wantCode: codes.Unauthenticated,
		},
		{
			name: "unexpected error maps to Internal",
			ctx:  ctxWithUID(validUID),
			getUserURLs: func(_ context.Context, _ string) ([]model.UserURL, error) {
				return nil, errors.New("query failed")
			},
			wantCode: codes.Internal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &stubURLShortener{getUserURLsFn: tt.getUserURLs}
			audit := &stubAuditService{}
			srv := NewServer(svc, nil, audit)

			resp, err := srv.ListUserURLs(tt.ctx, &shortenv1.UserURLsRequest{})

			if tt.wantCode != codes.OK {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, status.Code(err))
				assert.Nil(t, resp)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, resp)

			got := resp.GetUrl()
			require.Len(t, got, len(tt.wantItems))
			for i, want := range tt.wantItems {
				assert.Equal(t, want.ShortURL, got[i].GetShortUrl())
				assert.Equal(t, want.OriginalURL, got[i].GetOriginalUrl())
			}
		})
	}
}

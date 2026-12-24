// Package grpcapi реализует gRPC-обработчики сервиса сокращения ссылок [shortenv1.ShortenerServiceServer],
// преобразуя входящие protobuf-запросы в вызовы бизнес-логики и маппя ошибки домена в статусы gRPC.
package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	shortenv1 "github.com/Sayfargo/yax-url-shortener/api/shorten/v1"
	"github.com/Sayfargo/yax-url-shortener/internal/core/transport/ctxkeys"
	"github.com/Sayfargo/yax-url-shortener/internal/model"
	"github.com/Sayfargo/yax-url-shortener/internal/service"
)

// URLShortener описывает контракт взаимодействия с сервисом бизнес-логики.
type URLShortener interface {
	CreateShortURL(ctx context.Context, url, uid string) (string, error)
	GetOriginalURL(ctx context.Context, shortCode string) (string, error)
	GetUserURLs(ctx context.Context, uid string) ([]model.UserURL, error)
}

// AuditService определяет методы логирования действий пользователей для системы аудита.
type AuditService interface {
	Shorten(userID, url string)
	Follow(userID, url string)
}

// ServerAPI реализует gRPC-сервис shortenv1.ShortenerServiceServer.
type ServerAPI struct {
	shortenv1.UnimplementedShortenerServiceServer
	svc      URLShortener
	l        *slog.Logger
	auditSvc AuditService
}

// NewServer создаёт новый экземпляр gRPC-сервера сокращения ссылок.
func NewServer(svc URLShortener, l *slog.Logger, auditSvc AuditService) *ServerAPI {
	if l == nil {
		l = slog.Default()
	}
	return &ServerAPI{
		svc:      svc,
		l:        l,
		auditSvc: auditSvc,
	}
}

// ShortenURL сокращает переданный URL.
func (s *ServerAPI) ShortenURL(ctx context.Context, req *shortenv1.URLShortenRequest) (*shortenv1.URLShortenResponse, error) {
	rawURL := req.GetUrl()
	if rawURL == "" {
		return nil, status.Error(codes.InvalidArgument, "url is required")
	}

	uid, ok := ctx.Value(ctxkeys.UserIDKey).(string)
	if !ok || uid == "" {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	shortURL, err := s.svc.CreateShortURL(ctx, rawURL, uid)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrOriginalURLConflict):
			st := status.New(codes.AlreadyExists, "original URL already exists")
			errInfo := &errdetails.ResourceInfo{
				ResourceType: shortenv1.ShortenerService_ShortenURL_FullMethodName,
				ResourceName: shortURL,
				Description:  "original URL has already been shortened",
			}
			st, errDetails := st.WithDetails(errInfo)
			if errDetails != nil {
				s.l.Error("failed to attach conflict details to gRPC status", slog.String("err", err.Error()))
				return nil, status.Error(codes.Internal, "internal server error")
			}
			s.auditSvc.Shorten(uid, rawURL)
			return nil, st.Err()
		default:
			return nil, s.mapServiceError("ShortenURL", err, slog.String("uid", uid), slog.String("url", rawURL))
		}
	}

	s.l.Info("ShortenURL: url shortened", slog.String("uid", uid), slog.String("short_url", shortURL))

	s.auditSvc.Shorten(uid, rawURL)
	return shortenv1.URLShortenResponse_builder{
		Result: &shortURL,
	}.Build(), nil
}

// ExpandURL возвращает оригинальный URL по его короткому идентификатору.
func (s *ServerAPI) ExpandURL(ctx context.Context, req *shortenv1.URLExpandRequest) (*shortenv1.URLExpandResponse, error) {
	id := req.GetId()
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	originalURL, err := s.svc.GetOriginalURL(ctx, id)
	if err != nil {
		return nil, s.mapServiceError("ExpandURL", err, slog.String("id", id))
	}

	s.l.Info("ExpandURL: url expanded", slog.String("id", id))

	s.auditSvc.Follow("", originalURL)
	return shortenv1.URLExpandResponse_builder{
		Result: &originalURL,
	}.Build(), nil
}

// ListUserURLs возвращает все сохранённые ссылки текущего пользователя.
func (s *ServerAPI) ListUserURLs(ctx context.Context, req *shortenv1.UserURLsRequest) (*shortenv1.UserURLsResponse, error) {
	uid, ok := ctx.Value(ctxkeys.UserIDKey).(string)
	if !ok || uid == "" {
		return nil, status.Error(codes.Unauthenticated, "user id is missing")
	}

	urls, err := s.svc.GetUserURLs(ctx, uid)
	if err != nil {
		if errors.Is(err, service.ErrURLsNotFound) {
			return shortenv1.UserURLsResponse_builder{
				Url: []*shortenv1.URLData{},
			}.Build(), nil
		}
		return nil, s.mapServiceError("ListUserURLs", err, slog.String("uid", uid))
	}

	items := make([]*shortenv1.URLData, 0, len(urls))
	for _, u := range urls {
		shortURL := u.ShortURL
		origURL := u.OriginalURL

		items = append(items, shortenv1.URLData_builder{
			ShortUrl:    &shortURL,
			OriginalUrl: &origURL,
		}.Build())
	}

	s.l.Info("ListUserURLs: user urls fetched", slog.String("uid", uid), slog.Int("count", len(items)))

	return shortenv1.UserURLsResponse_builder{
		Url: items,
	}.Build(), nil
}

func (s *ServerAPI) mapServiceError(method string, err error, attrs ...any) error {
	logAttrs := append([]any{slog.String("method", method), slog.Any("err", err)}, attrs...)

	switch {
	case errors.Is(err, service.ErrIncorrectURL):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, service.ErrURLIsDeleted):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, service.ErrURLDoesNotExists):
		return status.Error(codes.NotFound, err.Error())
	default:
		s.l.Error("unexpected service error", logAttrs...)
		return status.Error(codes.Internal, "internal server error")
	}
}

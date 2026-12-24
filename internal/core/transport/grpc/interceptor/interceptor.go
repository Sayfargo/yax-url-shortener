// Package interceptor предоставляет gRPC-интерсепторы для обработки входящих RPC-запросов.
package interceptor

import (
	"context"
	"strings"

	"github.com/Sayfargo/yax-url-shortener/internal/core/transport/ctxkeys"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const authMetadataKey = "authorization"

// TokenManager определяет контракт для выпуска и проверки пользовательских токенов аутентификации.
type TokenManager interface {
	ParseToken(token string) (string, error)
	IssueToken() (userID string, token string, err error)
}

// AuthInterceptor возвращает unary-интерсептор для аутентификации пользователей
// на основе зашифрованного значения "authorization" в gRPC metadata.
//
// Методы, перечисленные в publicMethods (в формате "/shorten.ServiceName/MethodName"),
// пропускаются без проверки и выпуска токена.
//
// Алгоритм работы:
//  1. Проверяется наличие непустого ключа "authorization" во входящих metadata ([metadata.FromIncomingContext]).
//     Если он есть, отбрасывается возможный префикс "Bearer ", после чего токен расшифровывается
//     через [TokenManager.ParseToken]. При ошибке возвращается статус [codes.Unauthenticated].
//  2. Если ключ отсутствует или пуст, выпускается новый идентификатор пользователя и токен
//     с помощью [TokenManager.IssueToken] и отправляется клиенту в заголовках ответа
//     через [grpc.SetHeader] под ключом "authorization". При ошибке возвращается [codes.Internal].
//  3. Полученный или сгенерированный строковый ID пользователя помещается в контекст
//     по ключу [ctxkeys.UserIDKey].
func AuthInterceptor(tokens TokenManager, publicMethods ...string) grpc.UnaryServerInterceptor {
	skip := make(map[string]struct{}, len(publicMethods))
	for _, m := range publicMethods {
		skip[m] = struct{}{}
	}
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		if _, ok := skip[info.FullMethod]; ok {
			return handler(ctx, req)
		}

		md, ok := metadata.FromIncomingContext(ctx)
		var values []string
		if ok {
			values = md.Get(authMetadataKey)
		}

		var userIDStr string
		if len(values) > 0 && strings.TrimSpace(values[0]) != "" {
			token := strings.TrimPrefix(strings.TrimSpace(values[0]), "Bearer ")
			var err error
			userIDStr, err = tokens.ParseToken(token)
			if err != nil {
				return nil, status.Error(codes.Unauthenticated, "invalid authorization token")
			}
		} else {
			var encryptedVal string
			var err error
			userIDStr, encryptedVal, err = tokens.IssueToken()
			if err != nil {
				return nil, status.Error(codes.Internal, "failed to issue auth token")
			}
			if err := grpc.SetHeader(ctx, metadata.Pairs(authMetadataKey, encryptedVal)); err != nil {
				return nil, status.Error(codes.Internal, "failed to set response header")
			}
		}
		ctx = context.WithValue(ctx, ctxkeys.UserIDKey, userIDStr)
		return handler(ctx, req)
	}
}

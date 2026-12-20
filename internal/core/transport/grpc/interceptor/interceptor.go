package interceptor

import (
	"context"
	"strings"

	"github.com/Sayfargo/yax-url-shortener/internal/core/transport/ctxkeys"
	mycrypto "github.com/Sayfargo/yax-url-shortener/pkg/crypto"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const authMetadataKey = "authorization"

// AuthInterceptor возвращает unary-интерсептор для аутентификации пользователей
// на основе зашифрованного значения "authorization" в gRPC metadata.
//
// Алгоритм работы:
//  1. Проверяется наличие ключа "authorization" во входящих metadata. Если он есть, значение расшифровывается
//     с помощью [mycrypto.DecryptAESGCM]. При ошибке расшифровки возвращается [codes.Unauthenticated].
//  2. Если ключ отсутствует, генерируется новый уникальный идентификатор [uuid.NewUUID],
//     шифруется через [mycrypto.EncryptAESGCM] и отправляется клиенту в заголовках ответа
//     через [grpc.SetHeader] под ключом "authorization".
//  3. Полученный или сгенерированный строковый ID пользователя помещается в контекст
//     по ключу [ctxkeys.UserIDKey].
func AuthInterceptor(secretKey string, publicMethods ...string) grpc.UnaryServerInterceptor {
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
		var userIDStr string

		md, ok := metadata.FromIncomingContext(ctx)
		var values []string
		if ok {
			values = md.Get(authMetadataKey)
		}

		switch {
		case len(values) > 0 && strings.TrimSpace(values[0]) != "":
			token := strings.TrimPrefix(strings.TrimSpace(values[0]), "Bearer ")

			var err error
			userIDStr, err = mycrypto.DecryptAESGCM(token, secretKey)
			if err != nil {
				return nil, status.Error(codes.Unauthenticated, "invalid authorization token")
			}

		default:
			userID, err := uuid.NewUUID()
			if err != nil {
				return nil, status.Error(codes.Internal, "failed to generate user id")
			}

			userIDStr = userID.String()

			encryptedVal, err := mycrypto.EncryptAESGCM(userIDStr, secretKey)
			if err != nil {
				return nil, status.Error(codes.Internal, "failed to encrypt user id")
			}

			header := metadata.Pairs(authMetadataKey, encryptedVal)
			if err := grpc.SetHeader(ctx, header); err != nil {
				return nil, status.Error(codes.Internal, "failed to set response header")
			}
		}

		ctx = context.WithValue(ctx, ctxkeys.UserIDKey, userIDStr)
		return handler(ctx, req)
	}
}

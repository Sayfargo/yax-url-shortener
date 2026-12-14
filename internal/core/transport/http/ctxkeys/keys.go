// Package ctxkeys определяет типы и константы для безопасной работы
// с ключами контекста ([context.Context]) внутри приложения.
package ctxkeys

type contextKey string

const (
	// UserIDKey используется для сохранения и извлечения идентификатора
	// пользователя из контекста.
	//
	// Ожидается, что значение, хранящееся по этому ключу, имеет тип string.
	UserIDKey contextKey = "userID"
	LoggerKey contextKey = "logger"
)

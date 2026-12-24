// Package auth предоставляет инструменты для выпуска и проверки
// зашифрованных токенов аутентификации пользователей.
package auth

import (
	"errors"
	"fmt"

	mycrypto "github.com/Sayfargo/yax-url-shortener/pkg/crypto"
	"github.com/google/uuid"
)

// ErrInvalidToken возвращается, если переданный токен не удалось расшифровать или он повреждён.
var ErrInvalidToken = errors.New("invalid auth token")

// TokenManager управляет созданием и разбором пользовательских токенов на основе AES-GCM.
type TokenManager struct {
	secretKey string
}

// NewTokenManager создаёт новый экземпляр TokenManager с заданным секретным ключом.
func NewTokenManager(secretKey string) *TokenManager {
	return &TokenManager{secretKey: secretKey}
}

// ParseToken расшифровывает токен и возвращает идентификатор пользователя.
// В случае ошибки расшифровки возвращает ошибку, обёрнутую в ErrInvalidToken.
func (m *TokenManager) ParseToken(token string) (string, error) {
	userID, err := mycrypto.DecryptAESGCM(token, m.secretKey)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	return userID, nil
}

// IssueToken генерирует новый UUID пользователя и возвращает его вместе с зашифрованным токеном.
func (m *TokenManager) IssueToken() (userID string, token string, err error) {
	id, err := uuid.NewUUID()
	if err != nil {
		return "", "", fmt.Errorf("generate uuid: %w", err)
	}

	userID = id.String()
	token, err = mycrypto.EncryptAESGCM(userID, m.secretKey)
	if err != nil {
		return "", "", fmt.Errorf("encrypt user id: %w", err)
	}

	return userID, token, nil
}

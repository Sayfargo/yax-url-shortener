package auth

import (
	"crypto/rand"
	"io"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func randomKey(t *testing.T) string {
	t.Helper()
	key := make([]byte, 16)
	_, err := io.ReadFull(rand.Reader, key)
	require.NoError(t, err)
	return string(key)
}

func TestTokenManager_IssueAndParse(t *testing.T) {
	secretKey := randomKey(t)
	otherKey := randomKey(t)

	manager := NewTokenManager(secretKey)
	otherManager := NewTokenManager(otherKey)

	issuedUserID, validToken, err := manager.IssueToken()
	require.NoError(t, err)
	require.NotEmpty(t, validToken)

	_, err = uuid.Parse(issuedUserID)
	require.NoError(t, err)

	tests := []struct {
		name       string
		manager    *TokenManager
		token      string
		wantUserID string
		wantErr    error
	}{
		{
			name:       "valid token returns original userID",
			manager:    manager,
			token:      validToken,
			wantUserID: issuedUserID,
			wantErr:    nil,
		},
		{
			name:    "corrupted token returns ErrInvalidToken",
			manager: manager,
			token:   "not-a-valid-encrypted-token",
			wantErr: ErrInvalidToken,
		},
		{
			name:    "empty token returns ErrInvalidToken",
			manager: manager,
			token:   "",
			wantErr: ErrInvalidToken,
		},
		{
			name:    "token encrypted with different key returns ErrInvalidToken",
			manager: otherManager,
			token:   validToken,
			wantErr: ErrInvalidToken,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotUserID, err := tt.manager.ParseToken(tt.token)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, gotUserID)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantUserID, gotUserID)
		})
	}
}

package url

import (
	"context"
	"testing"

	"github.com/Sayfargo/yax-url-shortener/internal/core/cache"
	"github.com/Sayfargo/yax-url-shortener/internal/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func canceledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestCacheRepository_Create(t *testing.T) {
	uid1 := uuid.New()
	uid2 := uuid.New()

	tests := []struct {
		name            string
		ctx             context.Context
		seed            []model.ShortenedURL
		input           model.ShortenedURL
		wantErr         error
		wantConflictURL string
	}{
		{
			name: "successfully creates new url",
			ctx:  context.Background(),
			input: model.ShortenedURL{
				ShortCode:   "abc123",
				OriginalURL: "https://example.com",
				UserID:      uid1,
			},
			wantErr: nil,
		},
		{
			name: "returns OriginalURLConflictError when original url already exists",
			ctx:  context.Background(),
			seed: []model.ShortenedURL{
				{ShortCode: "existing1", OriginalURL: "https://example.com", UserID: uid1},
			},
			input: model.ShortenedURL{
				ShortCode:   "newcode2",
				OriginalURL: "https://example.com",
				UserID:      uid2,
			},
			wantConflictURL: "existing1",
		},
		{
			name: "returns ErrConflictShortCode when short code is already taken",
			ctx:  context.Background(),
			seed: []model.ShortenedURL{
				{ShortCode: "taken123", OriginalURL: "https://first.com", UserID: uid1},
			},
			input: model.ShortenedURL{
				ShortCode:   "taken123",
				OriginalURL: "https://second.com",
				UserID:      uid2,
			},
			wantErr: ErrConflictShortCode,
		},
		{
			name: "returns context error when context is canceled",
			ctx:  canceledContext(),
			input: model.ShortenedURL{
				ShortCode:   "abc123",
				OriginalURL: "https://example.com",
				UserID:      uid1,
			},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewInMemoryRepo(cache.Init())
			for _, s := range tt.seed {
				require.NoError(t, repo.Create(context.Background(), s))
			}

			err := repo.Create(tt.ctx, tt.input)

			if tt.wantConflictURL != "" {
				var conflictErr *OriginalURLConflictError
				require.ErrorAs(t, err, &conflictErr)
				assert.Equal(t, tt.wantConflictURL, conflictErr.ShortCode)
				return
			}

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			got, err := repo.Get(context.Background(), tt.input.ShortCode)
			require.NoError(t, err)
			assert.Equal(t, tt.input.OriginalURL, got)
		})
	}
}

func TestCacheRepository_CreateBatch(t *testing.T) {
	uid := uuid.New()

	tests := []struct {
		name              string
		ctx               context.Context
		seed              []model.ShortenedURL
		batch             []model.ShortenedURL
		wantErr           error
		wantBatchConflict *BatchConflictError
		checkNotSaved     string
	}{
		{
			name: "successfully saves batch of urls",
			ctx:  context.Background(),
			batch: []model.ShortenedURL{
				{ShortCode: "b1", OriginalURL: "https://one.com", UserID: uid},
				{ShortCode: "b2", OriginalURL: "https://two.com", UserID: uid},
			},
		},
		{
			name: "returns BatchConflictError on duplicate short code inside batch without partial save",
			ctx:  context.Background(),
			batch: []model.ShortenedURL{
				{ShortCode: "dup", OriginalURL: "https://one.com", UserID: uid},
				{ShortCode: "dup", OriginalURL: "https://two.com", UserID: uid},
			},
			wantBatchConflict: &BatchConflictError{Index: 1, Err: ErrConflictShortCode},
			checkNotSaved:     "dup",
		},
		{
			name: "returns BatchConflictError when short code already exists in cache",
			ctx:  context.Background(),
			seed: []model.ShortenedURL{
				{ShortCode: "exists", OriginalURL: "https://existing.com", UserID: uid},
			},
			batch: []model.ShortenedURL{
				{ShortCode: "fresh", OriginalURL: "https://one.com", UserID: uid},
				{ShortCode: "exists", OriginalURL: "https://two.com", UserID: uid},
			},
			wantBatchConflict: &BatchConflictError{Index: 1, Err: ErrConflictShortCode},
			checkNotSaved:     "fresh",
		},
		{
			name:    "returns context error when context is canceled",
			ctx:     canceledContext(),
			batch:   []model.ShortenedURL{{ShortCode: "b1", OriginalURL: "https://one.com", UserID: uid}},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewInMemoryRepo(cache.Init())
			for _, s := range tt.seed {
				require.NoError(t, repo.Create(context.Background(), s))
			}

			err := repo.CreateBatch(tt.ctx, tt.batch)

			if tt.wantBatchConflict != nil {
				var batchErr *BatchConflictError
				require.ErrorAs(t, err, &batchErr)
				assert.Equal(t, tt.wantBatchConflict.Index, batchErr.Index)
				assert.ErrorIs(t, batchErr.Err, tt.wantBatchConflict.Err)

				if tt.checkNotSaved != "" {
					_, getErr := repo.Get(context.Background(), tt.checkNotSaved)
					assert.ErrorIs(t, getErr, ErrNotExists)
				}
				return
			}

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			for _, item := range tt.batch {
				got, err := repo.Get(context.Background(), item.ShortCode)
				require.NoError(t, err)
				assert.Equal(t, item.OriginalURL, got)
			}
		})
	}
}

func TestCacheRepository_Get(t *testing.T) {
	uid := uuid.New()

	tests := []struct {
		name      string
		ctx       context.Context
		setup     func(c *cache.Cache)
		shortCode string
		wantURL   string
		wantErr   error
	}{
		{
			name: "returns original url when found and active",
			ctx:  context.Background(),
			setup: func(c *cache.Cache) {
				c.Set("ok1", model.ShortenedURL{
					ShortCode:   "ok1",
					OriginalURL: "https://golang.org",
					UserID:      uid,
				})
			},
			shortCode: "ok1",
			wantURL:   "https://golang.org",
		},
		{
			name:      "returns ErrNotExists when short code is missing",
			ctx:       context.Background(),
			setup:     func(c *cache.Cache) {},
			shortCode: "missing",
			wantErr:   ErrNotExists,
		},
		{
			name: "returns ErrRowGone when url is soft deleted",
			ctx:  context.Background(),
			setup: func(c *cache.Cache) {
				c.Set("del1", model.ShortenedURL{
					ShortCode:   "del1",
					OriginalURL: "https://deleted.org",
					UserID:      uid,
					IsDeleted:   true,
				})
			},
			shortCode: "del1",
			wantErr:   ErrRowGone,
		},
		{
			name: "returns ErrUnexpectedType when cache holds corrupted value",
			ctx:  context.Background(),
			setup: func(c *cache.Cache) {
				c.Set("corrupted", "not-a-shortened-url-struct")
			},
			shortCode: "corrupted",
			wantErr:   ErrUnexpectedType,
		},
		{
			name:      "returns context error when context is canceled",
			ctx:       canceledContext(),
			setup:     func(c *cache.Cache) {},
			shortCode: "ok1",
			wantErr:   context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := cache.Init()
			tt.setup(c)
			repo := NewInMemoryRepo(c)

			got, err := repo.Get(tt.ctx, tt.shortCode)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantURL, got)
		})
	}
}

func TestCacheRepository_GetURLs(t *testing.T) {
	uid1 := uuid.New()
	uid2 := uuid.New()

	tests := []struct {
		name      string
		ctx       context.Context
		setup     func(c *cache.Cache)
		targetUID uuid.UUID
		wantCodes []string
		wantErr   error
	}{
		{
			name: "returns only active urls belonging to requested user",
			ctx:  context.Background(),
			setup: func(c *cache.Cache) {
				c.Set("u1_active1", model.ShortenedURL{ShortCode: "u1_active1", OriginalURL: "https://1.com", UserID: uid1})
				c.Set("u1_active2", model.ShortenedURL{ShortCode: "u1_active2", OriginalURL: "https://2.com", UserID: uid1})
				c.Set("u1_deleted", model.ShortenedURL{ShortCode: "u1_deleted", OriginalURL: "https://3.com", UserID: uid1, IsDeleted: true})
				c.Set("u2_active", model.ShortenedURL{ShortCode: "u2_active", OriginalURL: "https://4.com", UserID: uid2})
			},
			targetUID: uid1,
			wantCodes: []string{"u1_active1", "u1_active2"},
		},
		{
			name:      "returns empty slice when user has no urls",
			ctx:       context.Background(),
			setup:     func(c *cache.Cache) {},
			targetUID: uid1,
			wantCodes: []string{},
		},
		{
			name: "returns ErrUnexpectedType when cache contains invalid type",
			ctx:  context.Background(),
			setup: func(c *cache.Cache) {
				c.Set("bad", 12345)
			},
			targetUID: uid1,
			wantErr:   ErrUnexpectedType,
		},
		{
			name:      "returns context error when context is canceled",
			ctx:       canceledContext(),
			setup:     func(c *cache.Cache) {},
			targetUID: uid1,
			wantErr:   context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := cache.Init()
			tt.setup(c)
			repo := NewInMemoryRepo(c)

			got, err := repo.GetURLs(tt.ctx, tt.targetUID)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			gotCodes := make([]string, 0, len(got))
			for _, item := range got {
				gotCodes = append(gotCodes, item.ShortCode)
			}
			assert.ElementsMatch(t, tt.wantCodes, gotCodes)
		})
	}
}

func TestCacheRepository_SoftDeleteURLs(t *testing.T) {
	uid := uuid.New()

	tests := []struct {
		name        string
		ctx         context.Context
		seed        []model.ShortenedURL
		deleteCodes []string
		wantErr     error
		wantDeleted []string
		wantActive  []string
	}{
		{
			name: "soft deletes all specified short codes",
			ctx:  context.Background(),
			seed: []model.ShortenedURL{
				{ShortCode: "c1", OriginalURL: "https://1.com", UserID: uid},
				{ShortCode: "c2", OriginalURL: "https://2.com", UserID: uid},
				{ShortCode: "c3", OriginalURL: "https://3.com", UserID: uid},
			},
			deleteCodes: []string{"c1", "c2"},
			wantDeleted: []string{"c1", "c2"},
			wantActive:  []string{"c3"},
		},
		{
			name: "returns ErrNotExists when one of short codes is missing",
			ctx:  context.Background(),
			seed: []model.ShortenedURL{
				{ShortCode: "c1", OriginalURL: "https://1.com", UserID: uid},
			},
			deleteCodes: []string{"c1", "nonexistent"},
			wantErr:     ErrNotExists,
		},
		{
			name:        "returns context error when context is canceled",
			ctx:         canceledContext(),
			deleteCodes: []string{"c1"},
			wantErr:     context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewInMemoryRepo(cache.Init())
			for _, s := range tt.seed {
				require.NoError(t, repo.Create(context.Background(), s))
			}

			err := repo.SoftDeleteURLs(tt.ctx, uid, tt.deleteCodes...)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			for _, code := range tt.wantDeleted {
				_, getErr := repo.Get(context.Background(), code)
				assert.ErrorIs(t, getErr, ErrRowGone)
			}
			for _, code := range tt.wantActive {
				_, getErr := repo.Get(context.Background(), code)
				assert.NoError(t, getErr)
			}
		})
	}
}

func TestCacheRepository_GetStats(t *testing.T) {
	uid1 := uuid.New()
	uid2 := uuid.New()

	tests := []struct {
		name      string
		ctx       context.Context
		setup     func(c *cache.Cache)
		wantStats model.Stats
		wantErr   error
	}{
		{
			name:      "returns zeros on empty repository",
			ctx:       context.Background(),
			setup:     func(c *cache.Cache) {},
			wantStats: model.Stats{UserCount: 0, URLCount: 0},
		},
		{
			name: "counts active urls and unique users accurately",
			ctx:  context.Background(),
			setup: func(c *cache.Cache) {
				c.Set("1", model.ShortenedURL{ShortCode: "1", OriginalURL: "https://1.com", UserID: uid1})
				c.Set("2", model.ShortenedURL{ShortCode: "2", OriginalURL: "https://2.com", UserID: uid1})
				c.Set("3", model.ShortenedURL{ShortCode: "3", OriginalURL: "https://3.com", UserID: uid2, IsDeleted: true})
			},
			wantStats: model.Stats{UserCount: 2, URLCount: 2},
		},
		{
			name: "returns ErrUnexpectedType when cache contains corrupted value",
			ctx:  context.Background(),
			setup: func(c *cache.Cache) {
				c.Set("corrupted", "not-a-shortened-url")
			},
			wantErr: ErrUnexpectedType,
		},
		{
			name:    "returns context error when context is canceled",
			ctx:     canceledContext(),
			setup:   func(c *cache.Cache) {},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := cache.Init()
			tt.setup(c)
			repo := NewInMemoryRepo(c)

			got, err := repo.GetStats(tt.ctx)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, model.Stats{}, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantStats, got)
		})
	}
}

package url

import (
	"context"

	"github.com/Sayfargo/yax-url-shortener/internal/model"
	"github.com/google/uuid"
)

func (s *PostgresRepoSuite) cleanDB() {
	s.T().Helper()

	_, err := s.pool.Exec(context.Background(), `TRUNCATE shortened_urls RESTART IDENTITY`)
	s.Require().NoError(err)
}

func (s *PostgresRepoSuite) newRepo() *PostgresRepository {
	s.T().Helper()

	return NewPgRepo(s.pool)
}

func (s *PostgresRepoSuite) TestGetStats() {
	user1 := uuid.New()
	user2 := uuid.New()

	type seedRow struct {
		code      string
		userID    uuid.UUID
		isDeleted bool
	}

	tests := []struct {
		name     string
		rows     []seedRow
		expected model.Stats
	}{
		{
			name:     "empty database",
			rows:     nil,
			expected: model.Stats{URLCount: 0, UserCount: 0},
		},
		{
			name: "counts unique users and active urls",
			rows: []seedRow{
				{"c1", user1, false},
				{"c2", user1, false},
				{"c3", user2, false},
			},
			expected: model.Stats{URLCount: 3, UserCount: 2},
		},
		{
			name: "excludes deleted urls from url count",
			rows: []seedRow{
				{"c1", user1, false},
				{"c2", user1, true},
				{"c3", user2, true},
			},
			expected: model.Stats{URLCount: 1, UserCount: 2},
		},
	}

	queryCreate := `INSERT INTO shortened_urls 
						(uuid, short_code, original_url, user_id, is_deleted)
					VALUES ($1, $2, $3, $4, $5)`

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.cleanDB()
			ctx := context.Background()
			repo := s.newRepo()

			for _, r := range tt.rows {
				_, err := s.pool.Exec(ctx, queryCreate, uuid.New(), r.code, "https://example.com"+r.code, r.userID, r.isDeleted)
				s.Require().NoError(err)
			}

			stats, err := repo.GetStats(ctx)
			s.Require().NoError(err)
			s.Require().Equal(tt.expected, stats)
		})
	}
}

func (s *PostgresRepoSuite) TestSoftDeleteURLs_DoesNotDeleteOtherUsersURLs() {
	s.cleanDB()

	ctx := context.Background()
	repo := s.newRepo()

	userID := uuid.New()
	otherUserID := uuid.New()

	urls := []model.ShortenedURL{
		{
			UUID:        uuid.New(),
			ShortCode:   "MyURL123",
			OriginalURL: "https://google.com",
			UserID:      userID,
			IsDeleted:   false,
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "Other123",
			OriginalURL: "https://github.com",
			UserID:      otherUserID,
			IsDeleted:   false,
		},
	}

	queryCreate := `
		INSERT INTO shortened_urls 
			(uuid, short_code, original_url, user_id, is_deleted)
		VALUES ($1, $2, $3, $4, $5)
	`

	for _, u := range urls {
		_, err := s.pool.Exec(
			ctx,
			queryCreate,
			u.UUID,
			u.ShortCode,
			u.OriginalURL,
			u.UserID,
			u.IsDeleted,
		)
		s.Require().NoError(err)
	}

	err := repo.SoftDeleteURLs(
		ctx,
		userID,
		"MyURL123",
		"Other123",
	)
	s.Require().NoError(err)

	queryCheck := `
		SELECT short_code, is_deleted
		FROM shortened_urls
		WHERE short_code = ANY($1)
	`

	rows, err := s.pool.Query(
		ctx,
		queryCheck,
		[]string{
			"MyURL123",
			"Other123",
		},
	)
	s.Require().NoError(err)

	defer rows.Close()

	deletedStatus := make(map[string]bool)

	for rows.Next() {
		var (
			shortCode string
			isDeleted bool
		)

		err := rows.Scan(&shortCode, &isDeleted)
		s.Require().NoError(err)

		deletedStatus[shortCode] = isDeleted
	}

	s.Require().NoError(rows.Err())

	s.Assert().Equal(
		map[string]bool{
			"MyURL123": true,
			"Other123": false,
		},
		deletedStatus,
	)
}

func (s *PostgresRepoSuite) TestSoftDeleteURLs_Success() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	userUUID, err := uuid.NewUUID()
	s.Require().NoError(err)

	shortenedURLs := []model.ShortenedURL{
		{
			UUID:        uuid.New(),
			ShortCode:   "FaE9R129",
			OriginalURL: "https://google.com",
			UserID:      userUUID,
			IsDeleted:   false,
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "RbE9z121",
			OriginalURL: "https://github.com",
			UserID:      userUUID,
			IsDeleted:   false,
		},
	}

	queryCreate := `INSERT INTO shortened_urls 
						(uuid, short_code, original_url, user_id, is_deleted)
					VALUES ($1, $2, $3, $4, $5)`

	for _, u := range shortenedURLs {
		_, err = s.pool.Exec(
			ctx,
			queryCreate,
			u.UUID,
			u.ShortCode,
			u.OriginalURL,
			u.UserID,
			u.IsDeleted,
		)
		s.Require().NoError(err)
	}

	shortCodesToDelete := []string{"FaE9R129", "RbE9z121"}

	err = repo.SoftDeleteURLs(ctx, userUUID, shortCodesToDelete...)
	s.Require().NoError(err)

	queryCheck := `SELECT is_deleted FROM shortened_urls WHERE user_id = $1 AND short_code = ANY($2)`

	rows, err := s.pool.Query(ctx, queryCheck, userUUID, shortCodesToDelete)
	s.Require().NoError(err)

	defer rows.Close()

	for rows.Next() {
		var isDeleted bool
		err = rows.Scan(&isDeleted)
		s.Require().NoError(err)
		s.Assert().True(isDeleted)
	}

	err = rows.Err()
	s.Require().NoError(err)
}

func (s *PostgresRepoSuite) TestGetURLs_NoRows() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	existsUserID, err := uuid.NewUUID()
	s.Require().NoError(err)

	notExistsUserID, err := uuid.NewUUID()
	s.Require().NoError(err)

	queryCreate := `INSERT INTO shortened_urls 
						(uuid, short_code, original_url, user_id)
					VALUES ($1, $2, $3, $4)`

	_, err = s.pool.Exec(
		ctx,
		queryCreate,
		uuid.New(),
		"short-code",
		"original-url",
		existsUserID,
	)
	s.Require().NoError(err)

	result, err := repo.GetURLs(ctx, notExistsUserID)
	s.Require().ErrorIs(err, ErrNoRows)
	s.Require().Empty(result)
}

func (s *PostgresRepoSuite) TestGetURLs_Success() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	urlUUID, err := uuid.NewUUID()
	s.Require().NoError(err)

	userUUID, err := uuid.NewUUID()
	s.Require().NoError(err)

	shortenedURL := []model.ShortenedURL{
		{
			UUID:        urlUUID,
			ShortCode:   "short-code",
			OriginalURL: "original-url",
			UserID:      userUUID,
		},
	}

	queryCreate := `INSERT INTO shortened_urls 
						(uuid, short_code, original_url, user_id)
					VALUES ($1, $2, $3, $4)`

	_, err = s.pool.Exec(
		ctx,
		queryCreate,
		shortenedURL[0].UUID,
		shortenedURL[0].ShortCode,
		shortenedURL[0].OriginalURL,
		shortenedURL[0].UserID,
	)
	s.Require().NoError(err)

	result, err := repo.GetURLs(ctx, userUUID)
	s.Require().NoError(err)

	s.Require().ElementsMatch(shortenedURL, result)
}

func (s *PostgresRepoSuite) TestCreateBatch_Success() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	shortenedURLs := []model.ShortenedURL{
		{
			UUID:        uuid.New(),
			ShortCode:   "FaE9R129",
			OriginalURL: "https://google.com",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "RbE9z121",
			OriginalURL: "https://github.com",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "zBA12Hp1",
			OriginalURL: "https://yandex.ru",
		},
	}

	err := repo.CreateBatch(ctx, shortenedURLs)
	s.Require().NoError(err)

	gotURLs := make([]model.ShortenedURL, 0, len(shortenedURLs))

	query := `SELECT uuid, short_code, original_url FROM shortened_urls`

	rows, err := s.pool.Query(ctx, query)
	s.Require().NoError(err)

	defer rows.Close()

	for rows.Next() {
		var u model.ShortenedURL

		err = rows.Scan(&u.UUID, &u.ShortCode, &u.OriginalURL)
		s.Require().NoError(err)

		gotURLs = append(gotURLs, u)
	}

	err = rows.Err()
	s.Require().NoError(err)

	s.Require().Len(gotURLs, len(shortenedURLs))
	s.Require().ElementsMatch(shortenedURLs, gotURLs)
}

func (s *PostgresRepoSuite) TestCreateBatch_Rollback() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	conflictedShortCode := "FaE9R129"
	existsURL := "https://youtube.com"

	query := `INSERT INTO shortened_urls (uuid, short_code, original_url) VALUES ($1, $2, $3)`

	_, err := s.pool.Exec(ctx, query, uuid.New(), conflictedShortCode, existsURL)
	s.Require().NoError(err)

	shortenedURLs := []model.ShortenedURL{
		{
			UUID:        uuid.New(),
			ShortCode:   "Ppr22Zp1",
			OriginalURL: "https://github.com",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "zBA12Hp1",
			OriginalURL: "https://yandex.ru",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   conflictedShortCode,
			OriginalURL: "https://google.com",
		},
	}

	err = repo.CreateBatch(ctx, shortenedURLs)
	s.Require().Error(err)

	queryCheck := `SELECT COUNT(*) FROM shortened_urls`

	var count int

	err = s.pool.QueryRow(ctx, queryCheck).Scan(&count)
	s.Require().NoError(err)

	s.Require().Equal(1, count)

	queryCheckRow := `SELECT original_url FROM shortened_urls WHERE short_code = $1`

	var rawURL string

	err = s.pool.QueryRow(ctx, queryCheckRow, "FaE9R129").Scan(&rawURL)
	s.Require().NoError(err)
	s.Require().Equal(existsURL, rawURL)
}

func (s *PostgresRepoSuite) TestCreateBatch_ConflictShortCodeInDB() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	conflictedShortCode := "FaE9R129"
	conflictedIdx := 0

	query := `INSERT INTO shortened_urls (uuid, short_code, original_url) VALUES ($1, $2, $3)`

	_, err := s.pool.Exec(ctx, query, uuid.New(), conflictedShortCode, "https://youtube.com")
	s.Require().NoError(err)

	shortenedURLs := []model.ShortenedURL{
		{
			UUID:        uuid.New(),
			ShortCode:   conflictedShortCode,
			OriginalURL: "https://google.com",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "RbE9z121",
			OriginalURL: "https://github.com",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "zBA12Hp1",
			OriginalURL: "https://yandex.ru",
		},
	}

	err = repo.CreateBatch(ctx, shortenedURLs)
	var batchErr *BatchConflictError
	s.Require().ErrorAs(err, &batchErr)
	s.Require().ErrorIs(batchErr.Err, ErrConflictShortCode)
	s.Require().Equal(conflictedIdx, batchErr.Index)
}

func (s *PostgresRepoSuite) TestCreateBatch_ConflictShortCodeInBatch() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	conflictedShortCode := "FaE9R129"
	conflictedIdx := 1

	shortenedURLs := []model.ShortenedURL{
		{
			UUID:        uuid.New(),
			ShortCode:   conflictedShortCode,
			OriginalURL: "https://google.com",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   conflictedShortCode,
			OriginalURL: "https://github.com",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "zBA12Hp1",
			OriginalURL: "https://yandex.ru",
		},
	}

	err := repo.CreateBatch(ctx, shortenedURLs)
	var batchErr *BatchConflictError
	s.Require().ErrorAs(err, &batchErr)
	s.Require().ErrorIs(batchErr.Err, ErrConflictShortCode)
	s.Require().Equal(conflictedIdx, batchErr.Index)

	queryCheck := `SELECT COUNT(*) FROM shortened_urls`

	var count int

	err = s.pool.QueryRow(ctx, queryCheck).Scan(&count)
	s.Require().NoError(err)
	s.Require().Zero(count)
}

func (s *PostgresRepoSuite) TestCreateBatch_ContextCanceled() {
	s.cleanDB()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repo := s.newRepo()

	shortenedURLs := []model.ShortenedURL{
		{
			UUID:        uuid.New(),
			ShortCode:   "Ppr22Zp1",
			OriginalURL: "https://github.com",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "zBA12Hp1",
			OriginalURL: "https://yandex.ru",
		},
		{
			UUID:        uuid.New(),
			ShortCode:   "Far14Pp1",
			OriginalURL: "https://google.com",
		},
	}

	err := repo.CreateBatch(ctx, shortenedURLs)
	s.Require().ErrorIs(err, context.Canceled)
}

func (s *PostgresRepoSuite) TestGet_Success() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	expectedShortCode := "FaE9R129"
	expectedURL := "https://google.com"

	_, err := s.pool.Exec(
		ctx,
		`INSERT INTO shortened_urls (uuid, short_code, original_url)
		VALUES ($1, $2, $3)`,
		uuid.New(),
		expectedShortCode,
		expectedURL,
	)
	s.Require().NoError(err)

	gotURL, err := repo.Get(ctx, expectedShortCode)
	s.Require().NoError(err)

	s.Require().Equal(expectedURL, gotURL)
}

func (s *PostgresRepoSuite) TestGet_NotFound() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	gotURL, err := repo.Get(ctx, "not exists")
	s.Require().ErrorIs(err, ErrNotExists)
	s.Require().Empty(gotURL)
}

func (s *PostgresRepoSuite) TestGet_ContextCanceled() {
	s.cleanDB()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repo := s.newRepo()

	_, err := repo.Get(ctx, "anything")
	s.Require().ErrorIs(err, context.Canceled)
}

func (s *PostgresRepoSuite) TestCreate_Success() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	expectedUUID := uuid.New()
	expectedShortCode := "HaE9R121"
	expectedURL := "https://github.com"

	shortenedURL := model.ShortenedURL{
		UUID:        expectedUUID,
		ShortCode:   expectedShortCode,
		OriginalURL: expectedURL,
	}

	err := repo.Create(ctx, shortenedURL)
	s.Require().NoError(err)

	query := `SELECT uuid, short_code, original_url FROM shortened_urls WHERE short_code = $1`

	var (
		gotUUID      uuid.UUID
		gotShortCode string
		gotURL       string
	)

	err = s.pool.QueryRow(ctx, query, expectedShortCode).Scan(&gotUUID, &gotShortCode, &gotURL)
	s.Require().NoError(err)

	s.Assert().Equal(expectedUUID, gotUUID)
	s.Assert().Equal(expectedShortCode, gotShortCode)
	s.Assert().Equal(expectedURL, gotURL)
}

func (s *PostgresRepoSuite) TestCreate_DuplicateOriginalURL() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	id := uuid.New()
	shortCode := "HaE9R121"
	rawURL := "https://github.com"

	shortenedURL := model.ShortenedURL{
		UUID:        id,
		ShortCode:   shortCode,
		OriginalURL: rawURL,
	}

	err := repo.Create(ctx, shortenedURL)
	s.Require().NoError(err)

	err = repo.Create(ctx, shortenedURL)

	var conflictOrigURL *OriginalURLConflictError
	s.Require().ErrorAs(err, &conflictOrigURL)
	s.Require().Equal(shortCode, conflictOrigURL.ShortCode)
}

func (s *PostgresRepoSuite) TestCreate_ConflictShortCode() {
	s.cleanDB()
	ctx := context.Background()
	repo := s.newRepo()

	conflictedShortCode := "HaE9R121"

	shortenedURL := model.ShortenedURL{
		UUID:        uuid.New(),
		ShortCode:   conflictedShortCode,
		OriginalURL: "https://github.com",
	}

	err := repo.Create(ctx, shortenedURL)
	s.Require().NoError(err)

	shortenedURL1 := model.ShortenedURL{
		UUID:        uuid.New(),
		ShortCode:   conflictedShortCode,
		OriginalURL: "https://google.com",
	}

	err = repo.Create(ctx, shortenedURL1)
	s.Require().ErrorIs(err, ErrConflictShortCode)
}

func (s *PostgresRepoSuite) TestCreate_ContextCanceled() {
	s.cleanDB()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repo := s.newRepo()

	shortenedURL := model.ShortenedURL{
		UUID:        uuid.New(),
		ShortCode:   "HaE9R121",
		OriginalURL: "https://google.com",
	}

	err := repo.Create(ctx, shortenedURL)
	s.Require().ErrorIs(err, context.Canceled)
}

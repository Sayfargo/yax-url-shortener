package url

import (
	"context"
	"errors"
	"fmt"

	"github.com/Sayfargo/yax-url-shortener/internal/model"
	"github.com/google/uuid"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository предоставляет методы для выполнения CRUD-операций
// над сокращенными URL-адресами с использованием пула соединений PostgreSQL.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPgRepo создает и возвращает новый экземпляр [PostgresRepository].
func NewPgRepo(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{
		pool: pool,
	}
}

// GetStats возвращает общее количество сокращенных URL в сервисе и количество пользователей сервиса.
func (pr *PostgresRepository) GetStats(ctx context.Context) (model.Stats, error) {
	var userCount, urlCount int
	query := `
		SELECT 
    	COUNT(DISTINCT user_id) AS user_count,
    	COUNT(*) FILTER (WHERE is_deleted = false) AS code_count
		FROM shortened_urls;;
	`

	err := pr.pool.QueryRow(ctx, query).Scan(&userCount, &urlCount)
	if err != nil {
		return model.Stats{}, fmt.Errorf("pgx pool query row scan: %w", err)
	}

	return model.Stats{
		URLCount:  urlCount,
		UserCount: userCount,
	}, nil
}

// SoftDeleteURLs выполняет мягкое (логическое) удаление пачки коротких кодов,
// принадлежащих конкретному пользователю, переключая флаг is_deleted в true.
//
// Метод предварительно проверяет состояние контекста [context.Context].
// Возвращает ошибку при сбое выполнения SQL-запроса.
func (pr *PostgresRepository) SoftDeleteURLs(ctx context.Context, uid uuid.UUID, shortCodes ...string) error {
	query := `
        UPDATE shortened_urls
        SET is_deleted = true
        WHERE user_id = $1
          AND short_code = ANY($2)
    `

	_, err := pr.pool.Exec(ctx, query, uid, shortCodes)
	if err != nil {
		return fmt.Errorf("pgx pool exec: %w", err)
	}

	return nil
}

// GetURLs возвращает список всех активных (не удаленных логически) записей [model.ShortenedURL],
// созданных указанным пользователем [uid].
//
// Метод предварительно проверяет состояние контекста [context.Context].
// Если записей не найдено, возвращает специальную ошибку [ErrNoRows].
func (pr *PostgresRepository) GetURLs(ctx context.Context, uid uuid.UUID) ([]model.ShortenedURL, error) {
	query := `SELECT uuid, short_code, original_url, user_id FROM shortened_urls WHERE user_id = $1 AND is_deleted = false`

	urls := make([]model.ShortenedURL, 0, 32)

	rows, err := pr.pool.Query(ctx, query, uid)
	if err != nil {
		return nil, fmt.Errorf("pgx query: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var u model.ShortenedURL

		if err := rows.Scan(&u.UUID, &u.ShortCode, &u.OriginalURL, &u.UserID); err != nil {
			return nil, fmt.Errorf("pgx rows scan: %w", err)
		}

		urls = append(urls, u)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pgx rows err: %w", err)
	}

	if len(urls) == 0 {
		return nil, ErrNoRows
	}

	return urls, nil
}

// Get возвращает оригинальный длинный URL по его короткому буквенно-цифровому коду.
//
// Метод предварительно проверяет состояние контекста [context.Context].
// Возвращаемые ошибки:
//   - [ErrNotExists]: если переданный короткий код отсутствует в базе данных.
//   - [ErrRowGone]: если запись найдена, но ссылка была мягко удалена пользователем.
func (pr *PostgresRepository) Get(ctx context.Context, shortCode string) (string, error) {
	query := `SELECT original_url, is_deleted FROM shortened_urls WHERE short_code = $1`

	var (
		origURL   string
		isDeleted bool
	)

	err := pr.pool.QueryRow(ctx, query, shortCode).Scan(&origURL, &isDeleted)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotExists
		}
		return "", fmt.Errorf("query row: %w", err)
	}

	if isDeleted {
		return "", ErrRowGone
	}

	return origURL, nil

}

// CreateBatch атомарно сохраняет массив сокращенных ссылок в рамках единой транзакции
// с использованием конвейерных пакетных запросов PostgreSQL ([pgx.Batch]).
//
// Метод предварительно проверяет состояние контекста [context.Context].
// В случае коллизии дубликата короткого кода, транзакция откатывается, а метод возвращает
// типизированную ошибку [BatchConflictError], содержащую индекс проблемного элемента.
func (pr *PostgresRepository) CreateBatch(ctx context.Context, shortenedURLs []model.ShortenedURL) error {
	tx, err := pr.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pool begin tx: %w", err)
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	batch := new(pgx.Batch)
	query := `
		INSERT INTO shortened_urls (uuid, short_code, original_url, user_id, is_deleted)
		VALUES ($1, $2, $3, $4, $5)
	`
	for _, u := range shortenedURLs {
		batch.Queue(query, u.UUID, u.ShortCode, u.OriginalURL, u.UserID, u.IsDeleted)
	}

	br := tx.SendBatch(ctx, batch)
	defer func() {
		_ = br.Close()
	}()

	for i := range len(shortenedURLs) {
		_, err := br.Exec()
		if err != nil {

			var pgErr *pgconn.PgError

			if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
				if pgErr.ConstraintName == "shortened_urls_short_code_key" {
					return &BatchConflictError{
						Index: i,
						Err:   ErrConflictShortCode,
					}
				}
			}
			return fmt.Errorf("batch exec item: %d: %w", i, err)
		}
	}

	if err := br.Close(); err != nil {
		return fmt.Errorf("close batch: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("tx commit: %w", err)
	}

	return nil
}

// Create сохраняет новую сокращенную ссылку в базу данных.
//
// Метод предварительно проверяет состояние контекста [context.Context].
// Логика обработки конфликтов уникальности:
//  1. В случае совпадения генерируемого ShortCode с существующим в БД, метод
//     перехватывает ошибку нарушения уникальности констраинта и возвращает [ErrConflictShortCode].
//  2. При попытке повторного сохранения одной и той же ссылки (конфликт original_url) запрос
//     выполняет ON CONFLICT DO UPDATE. При этом скрытый системный атрибут xmax позволяет определить,
//     была ли запись добавлена (xmax = 0) или обновлена (xmax > 0). Если произошел апдейт дубликата,
//     метод возвращает ошибку [OriginalURLConflictError], содержащую ранее сгенерированный код.
func (pr *PostgresRepository) Create(ctx context.Context, shortenedURL model.ShortenedURL) error {
	query := `
		INSERT INTO shortened_urls (uuid, short_code, original_url, user_id, is_deleted)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (original_url) DO UPDATE 
		SET original_url = EXCLUDED.original_url
		RETURNING short_code, xmax = 0;
	`

	var (
		shortCode string
		inserted  bool
	)

	err := pr.pool.QueryRow(
		ctx,
		query,
		shortenedURL.UUID,
		shortenedURL.ShortCode,
		shortenedURL.OriginalURL,
		shortenedURL.UserID,
		shortenedURL.IsDeleted,
	).Scan(&shortCode, &inserted)

	if err != nil {
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) &&
			pgErr.Code == pgerrcode.UniqueViolation &&
			pgErr.ConstraintName == "shortened_urls_short_code_key" {

			return ErrConflictShortCode
		}

		return err
	}

	if !inserted {
		return &OriginalURLConflictError{
			ShortCode: shortCode,
		}
	}

	return nil
}

package url

import (
	"context"
	"database/sql"
	"testing"

	"github.com/Sayfargo/yax-url-shortener/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/suite"
	pg "github.com/testcontainers/testcontainers-go/modules/postgres"
)

type PostgresRepoSuite struct {
	suite.Suite
	container *pg.PostgresContainer
	pool      *pgxpool.Pool
	repo      *PostgresRepository
}

func (s *PostgresRepoSuite) SetupSuite() {
	ctx := context.Background()

	pgContainer, err := pg.Run(
		ctx,
		"postgres:18.6-alpine",
		pg.WithDatabase("db"),
		pg.WithUsername("postgres"),
		pg.WithPassword("postgres"),
		pg.BasicWaitStrategies(),
	)
	s.Require().NoError(err, "container run")
	s.container = pgContainer

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	s.Require().NoError(err, "pg container connection string")

	pool, err := pgxpool.New(ctx, connStr)
	s.Require().NoError(err, "pgxpool new")
	s.pool = pool

	s.Require().NoError(pool.Ping(ctx), "pool ping")

	db, err := sql.Open("pgx", connStr)
	s.Require().NoError(err, "sql open")
	defer db.Close()

	goose.SetBaseFS(migrations.EmbedMigrations)
	s.Require().NoError(goose.SetDialect("postgres"), "goose set dialect")
	s.Require().NoError(goose.Up(db, "."), "goose up")

	s.repo = NewPgRepo(pool)
}

func (s *PostgresRepoSuite) TearDownSuite() {
	if s.pool != nil {
		s.pool.Close()
	}
	if s.container != nil {
		s.Require().NoError(s.container.Terminate(context.Background()), "terminate container")
	}
}

func TestPostgresRepoSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping postgres integration tests in short mode")
	}
	suite.Run(t, new(PostgresRepoSuite))
}

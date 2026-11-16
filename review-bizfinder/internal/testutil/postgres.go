//go:build integration || e2e

package testutil

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/claudemirbezera/review-bizfinder/internal/common"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	postgrescontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Credentials exist only inside the disposable test container.
const (
	pgUser     = "test"
	pgPassword = "test"
	pgDatabase = "review_test"

	// TruncateTablesSQL removes rows the review tests write and restarts identities.
	TruncateTablesSQL = `TRUNCATE review.reviews, business.businesses RESTART IDENTITY CASCADE`
)

// Postgres is a disposable database with migrations 000001–000005 applied.
type Postgres struct {
	container *postgrescontainer.PostgresContainer
	DB        *sql.DB
}

// StartPostgres boots Postgres 16, applies migrations including seed, and points
// the process config at the container. The caller still opens the application
// pools with postgres.Setup after this returns.
func StartPostgres(ctx context.Context) (*Postgres, error) {
	container, err := postgrescontainer.Run(ctx, "postgres:16.3",
		postgrescontainer.WithDatabase(pgDatabase),
		postgrescontainer.WithUsername(pgUser),
		postgrescontainer.WithPassword(pgPassword),
		postgrescontainer.BasicWaitStrategies(),
	)
	pg := &Postgres{container: container}
	if err != nil {
		return pg, fmt.Errorf("start postgres: %w", err)
	}

	connString, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return pg, fmt.Errorf("connection string: %w", err)
	}
	if err := applyMigrations(ctx, connString); err != nil {
		return pg, err
	}

	host, err := container.Host(ctx)
	if err != nil {
		return pg, fmt.Errorf("container host: %w", err)
	}
	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		return pg, fmt.Errorf("container port: %w", err)
	}

	common.SetEnv("DATABASE_URL", connString)
	common.SetEnv("DB_HOST_POSTGRES_WRITE", host)
	common.SetEnv("DB_HOST_POSTGRES_READ", host)
	common.SetEnv("DB_PORT_POSTGRES", port.Port())
	common.SetEnv("POSTGRES_USER", pgUser)
	common.SetEnv("POSTGRES_PASSWORD", pgPassword)
	common.SetEnv("POSTGRES_DB", pgDatabase)
	common.SetEnv("ENABLE_DD_DATABASE_TRACE", "false")

	db, err := sql.Open("pgx", connString)
	if err != nil {
		return pg, fmt.Errorf("open cleanup db: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return pg, fmt.Errorf("ping cleanup db: %w", err)
	}
	pg.DB = db
	return pg, nil
}

// Terminate closes the cleanup connection and stops the container.
func (p *Postgres) Terminate(ctx context.Context) error {
	if p == nil {
		return nil
	}
	var err error
	if p.DB != nil {
		err = p.DB.Close()
	}
	if p.container != nil {
		if termErr := p.container.Terminate(ctx); termErr != nil && err == nil {
			err = termErr
		}
	}
	return err
}

// Truncate removes rows written by a test so the next case starts from an empty database.
func (p *Postgres) Truncate(ctx context.Context) error {
	if p == nil || p.DB == nil {
		return fmt.Errorf("postgres is not started")
	}
	_, err := p.DB.ExecContext(ctx, TruncateTablesSQL)
	return err
}

func applyMigrations(ctx context.Context, connString string) error {
	conn, err := pgx.Connect(ctx, connString)
	if err != nil {
		return fmt.Errorf("connect for migrations: %w", err)
	}
	defer conn.Close(ctx)

	for _, name := range []string{
		"000001_create_users.up.sql",
		"000002_create_businesses.up.sql",
		"000003_create_reviews.up.sql",
		"000004_seed.up.sql",
		"000005_businesses_ranking_score_idx.up.sql",
		"000006_review_author_uuid.up.sql",
	} {
		body, err := migrationSQL(name)
		if err != nil {
			return err
		}
		if _, err := conn.PgConn().Exec(ctx, body).ReadAll(); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
	}
	return nil
}

func migrationSQL(name string) (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("locate migration %s", name)
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "infra", "migrate", "migrations", name)
	body, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

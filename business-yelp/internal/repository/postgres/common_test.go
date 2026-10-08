//go:build integration

package postgres

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/claudemirbezera/business-yelp/internal/common"
	"github.com/claudemirbezera/business-yelp/internal/repository"
	"github.com/jackc/pgx/v5"
	postgrescontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Integration tests use a disposable Postgres 16 container and the SQL migrations
// in infra/migrate. They are behind the integration build tag so `go test ./...`
// stays a unit-test run and does not need Docker.
//
//	go test -tags=integration ./internal/repository/postgres/ -count=1

// Credentials exist only inside the disposable test container.
const (
	pgUser     = "test"
	pgPassword = "test"
	pgDatabase = "business_test"

	insertBusinessNameSQL = `INSERT INTO business.businesses (name, category, city, state, country) VALUES ($1, 'cafe', 'Sao Paulo', 'SP', 'BR')`
)

func TestMain(m *testing.M) {
	code := 1
	defer func() { os.Exit(code) }()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	container, err := startPostgres(ctx)
	if container != nil {
		defer func() {
			termCtx, termCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer termCancel()
			if termErr := container.Terminate(termCtx); termErr != nil {
				fmt.Fprintf(os.Stderr, "terminate postgres: %v\n", termErr)
			}
		}()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres integration setup: %v\n", err)
		return
	}

	code = m.Run()
}

func TestSetup(t *testing.T) {
	if err := Setup(); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := dbInstanceWrite.PingContext(t.Context()); err != nil {
		t.Fatalf("write pool ping: %v", err)
	}
	if err := dbInstanceRead.PingContext(t.Context()); err != nil {
		t.Fatalf("read pool ping: %v", err)
	}
}

func TestQuery(t *testing.T) {
	resetTables(t)

	if _, err := dbInstanceWrite.Exec(insertBusinessNameSQL, "Query Cafe"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	rows, err := Query(`SELECT name FROM business.businesses WHERE name = $1`, "Query Cafe")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()

	if !rows.Next() {
		t.Fatal("expected a row")
	}
	var name string
	if err := rows.Scan(&name); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if name != "Query Cafe" {
		t.Fatalf("name = %q, want Query Cafe", name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
}

func TestDatabaseTransactions(t *testing.T) {
	commons := &DatabaseCommonsImpl{}

	tests := []struct {
		about      string
		name       string
		begin      func(ctx context.Context) (repository.Transaction, error)
		exec       func(ctx context.Context, tx repository.Transaction, businessName string) error
		finish     func(tx repository.Transaction) error
		wantStored bool
	}{
		{
			about: "BeginTransaction commit is visible on the read pool",
			name:  "BeginTransaction commit",
			begin: func(context.Context) (repository.Transaction, error) {
				return commons.BeginTransaction()
			},
			exec: func(_ context.Context, tx repository.Transaction, businessName string) error {
				_, err := tx.Exec(insertBusinessNameSQL, businessName)
				return err
			},
			finish:     func(tx repository.Transaction) error { return tx.Commit() },
			wantStored: true,
		},
		{
			about: "BeginTransaction rollback discards the insert",
			name:  "BeginTransaction rollback",
			begin: func(context.Context) (repository.Transaction, error) {
				return commons.BeginTransaction()
			},
			exec: func(_ context.Context, tx repository.Transaction, businessName string) error {
				_, err := tx.Exec(insertBusinessNameSQL, businessName)
				return err
			},
			finish:     func(tx repository.Transaction) error { return tx.Rollback() },
			wantStored: false,
		},
		{
			about: "BeginTransactionContext commit is visible on the read pool",
			name:  "BeginTransactionContext commit",
			begin: commons.BeginTransactionContext,
			exec: func(ctx context.Context, tx repository.Transaction, businessName string) error {
				_, err := tx.ExecContext(ctx, insertBusinessNameSQL, businessName)
				return err
			},
			finish:     func(tx repository.Transaction) error { return tx.Commit() },
			wantStored: true,
		},
		{
			about: "BeginTransactionContext rollback discards the insert",
			name:  "BeginTransactionContext rollback",
			begin: commons.BeginTransactionContext,
			exec: func(ctx context.Context, tx repository.Transaction, businessName string) error {
				_, err := tx.ExecContext(ctx, insertBusinessNameSQL, businessName)
				return err
			},
			finish:     func(tx repository.Transaction) error { return tx.Rollback() },
			wantStored: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.about)
			resetTables(t)

			tx, err := test.begin(t.Context())
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			t.Cleanup(func() { _ = tx.Rollback() })

			businessName := "Tx " + test.name
			if err := test.exec(t.Context(), tx, businessName); err != nil {
				t.Fatalf("exec: %v", err)
			}
			if err := test.finish(tx); err != nil {
				t.Fatalf("finish: %v", err)
			}

			got := countBusinessesByName(t, businessName)
			want := 0
			if test.wantStored {
				want = 1
			}
			if got != want {
				t.Fatalf("stored rows = %d, want %d", got, want)
			}
		})
	}
}

func startPostgres(ctx context.Context) (*postgrescontainer.PostgresContainer, error) {
	container, err := postgrescontainer.Run(ctx, "postgres:16.3",
		postgrescontainer.WithDatabase(pgDatabase),
		postgrescontainer.WithUsername(pgUser),
		postgrescontainer.WithPassword(pgPassword),
		postgrescontainer.BasicWaitStrategies(),
	)
	if err != nil {
		return container, err
	}

	connString, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return container, err
	}
	if err := applyMigrations(ctx, connString); err != nil {
		return container, err
	}

	host, err := container.Host(ctx)
	if err != nil {
		return container, err
	}
	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		return container, err
	}

	common.SetEnv("DB_HOST_POSTGRES_WRITE", host)
	common.SetEnv("DB_HOST_POSTGRES_READ", host)
	common.SetEnv("DB_PORT_POSTGRES", port.Port())
	common.SetEnv("POSTGRES_USER", pgUser)
	common.SetEnv("POSTGRES_PASSWORD", pgPassword)
	common.SetEnv("POSTGRES_DB", pgDatabase)
	common.SetEnv("ENABLE_DD_DATABASE_TRACE", "false")

	if err := Setup(); err != nil {
		return container, err
	}
	return container, nil
}

func applyMigrations(ctx context.Context, connString string) error {
	conn, err := pgx.Connect(ctx, connString)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	for _, name := range []string{
		"000001_create_users.up.sql",
		"000002_create_businesses.up.sql",
		"000003_create_reviews.up.sql",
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
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "infra", "migrate", "migrations", name)
	body, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func resetTables(t *testing.T) {
	t.Helper()
	_, err := dbInstanceWrite.Exec(`TRUNCATE review.reviews, business.businesses, auth.users RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("reset tables: %v", err)
	}
}

func countBusinessesByName(t *testing.T, name string) int {
	t.Helper()
	var n int
	err := dbInstanceRead.QueryRow(`SELECT COUNT(*) FROM business.businesses WHERE name = $1`, name).Scan(&n)
	if err != nil {
		t.Fatalf("count businesses named %q: %v", name, err)
	}
	return n
}

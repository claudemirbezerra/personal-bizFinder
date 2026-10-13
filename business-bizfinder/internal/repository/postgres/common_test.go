//go:build integration

package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/repository"
	"github.com/claudemirbezera/business-bizfinder/internal/testutil"
)

// Integration tests use a disposable Postgres 16 container and the SQL migrations
// in infra/migrate. They are behind the integration build tag so `go test ./...`
// stays a unit-test run and does not need Docker. The container bootstrap is
// shared with the business end-to-end tests through internal/testutil.
//
//	go test -tags=integration ./internal/repository/postgres/ -count=1

const insertBusinessNameSQL = `INSERT INTO business.businesses (name, category, city, state, country) VALUES ($1, 'cafe', 'Sao Paulo', 'SP', 'BR')`

func TestMain(m *testing.M) {
	code := 1
	defer func() { os.Exit(code) }()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	pg, err := testutil.StartPostgres(ctx)
	if pg != nil {
		defer func() {
			termCtx, termCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer termCancel()
			if termErr := pg.Terminate(termCtx); termErr != nil {
				fmt.Fprintf(os.Stderr, "terminate postgres: %v\n", termErr)
			}
		}()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres integration setup: %v\n", err)
		return
	}
	if err := Setup(); err != nil {
		fmt.Fprintf(os.Stderr, "postgres setup: %v\n", err)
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

func resetTables(t *testing.T) {
	t.Helper()
	_, err := dbInstanceWrite.Exec(testutil.TruncateTablesSQL)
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

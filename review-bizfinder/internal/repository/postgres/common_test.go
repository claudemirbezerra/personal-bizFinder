//go:build integration

package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/claudemirbezera/review-bizfinder/internal/testutil"
)

// Integration tests use a disposable Postgres 16 container and the SQL migrations
// in infra/migrate. They are behind the integration build tag so `go test ./...`
// stays a unit-test run and does not need Docker.
//
//	go test -tags=integration ./internal/repository/postgres/ -count=1

var pg *testutil.Postgres

func TestMain(m *testing.M) {
	code := 1
	defer func() { os.Exit(code) }()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	var err error
	pg, err = testutil.StartPostgres(ctx)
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

func resetTables(t *testing.T) {
	t.Helper()
	if err := pg.Truncate(t.Context()); err != nil {
		t.Fatalf("reset tables: %v", err)
	}
}

func seedUserAndBusiness(t *testing.T) (userID, businessID int64) {
	t.Helper()

	err := dbInstanceWrite.QueryRowContext(t.Context(), `
		INSERT INTO auth.users (email, password_hash)
		VALUES ('reviewer@example.com', 'hash')
		RETURNING id`).Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	err = dbInstanceWrite.QueryRowContext(t.Context(), `
		INSERT INTO business.businesses (name, category, city, state, country)
		VALUES ('Cafe do Porto', 'cafe', 'Sao Paulo', 'SP', 'BR')
		RETURNING id`).Scan(&businessID)
	if err != nil {
		t.Fatalf("insert business: %v", err)
	}
	return userID, businessID
}

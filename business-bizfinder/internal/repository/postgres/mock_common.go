package postgres

import (
	"context"
	"database/sql"

	"github.com/claudemirbezera/business-bizfinder/internal/repository"
)

type MockDatabaseCommons struct {
	BeginTransactionFunc        func() (repository.Transaction, error)
	BeginTransactionContextFunc func(ctx context.Context) (repository.Transaction, error)
}

func (m MockDatabaseCommons) BeginTransaction() (repository.Transaction, error) {
	if m.BeginTransactionFunc == nil {
		return &MockTransaction{}, nil
	}
	return m.BeginTransactionFunc()
}

func (m MockDatabaseCommons) BeginTransactionContext(ctx context.Context) (repository.Transaction, error) {
	if m.BeginTransactionContextFunc == nil {
		return &MockTransaction{}, nil
	}
	return m.BeginTransactionContextFunc(ctx)
}

type MockSetupPostgresDB struct {
	SetupFunc func() error
}

func (m MockSetupPostgresDB) Setup() (err error) {
	if m.SetupFunc == nil {
		return nil
	}

	return m.SetupFunc()
}

type MockTransaction struct {
	QueryFunc           func(query string, args ...interface{}) (*sql.Rows, error)
	QueryRowFunc        func(query string, args ...interface{}) *sql.Row
	ExecFunc            func(query string, args ...interface{}) (sql.Result, error)
	QueryContextFunc    func(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContextFunc func(ctx context.Context, query string, args ...interface{}) *sql.Row
	ExecContextFunc     func(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	CommitFunc          func() error
	RollbackFunc        func() error
	CommitErr           error
	RollbackErr         error
	CommitCount         int
	RollbackCount       int
}

func (m MockTransaction) Query(query string, args ...interface{}) (*sql.Rows, error) {
	return m.QueryFunc(query, args)
}

func (m MockTransaction) QueryRow(query string, args ...interface{}) *sql.Row {
	return m.QueryRowFunc(query, args)
}

func (m MockTransaction) Exec(query string, args ...interface{}) (sql.Result, error) {
	return m.ExecFunc(query, args)
}

func (m MockTransaction) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	return m.QueryContextFunc(ctx, query, args)
}

func (m MockTransaction) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	return m.QueryRowContextFunc(ctx, query, args)
}

func (m MockTransaction) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	return m.ExecContextFunc(ctx, query, args)
}

func (m *MockTransaction) Commit() error {
	m.CommitCount++
	if m.CommitFunc != nil {
		return m.CommitFunc()
	}
	return m.CommitErr
}

func (m *MockTransaction) Rollback() error {
	m.RollbackCount++
	if m.RollbackFunc != nil {
		return m.RollbackFunc()
	}
	return m.RollbackErr
}

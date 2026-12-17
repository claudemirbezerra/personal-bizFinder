package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	sq "github.com/Masterminds/squirrel"
	"github.com/claudemirbezera/review-bizfinder/internal/common"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
	pgx "github.com/jackc/pgx/v5/stdlib"
	"github.com/XSAM/otelsql"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	sqltrace "gopkg.in/DataDog/dd-trace-go.v1/contrib/database/sql"
)

const (
	TotalPerPageDefault = 200
	TotalPerPageMax     = 25000
	PerPageNoLimit      = -9999

	reviewSearchPath = "review"
)

type ErrUnchanged struct {
	detail string
}

func (e *ErrUnchanged) Error() string {
	return e.detail
}

var (
	setupMu         sync.Mutex
	dbInstanceWrite *sql.DB
	dbInstanceRead  *sql.DB

	psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

	errPostgresUnavailable = fmt.Errorf("postgres unavailable")
)

// Setup opens the write/read pools without blocking on connectivity.
// Safe to call again after a failed attempt so /ready and handlers can recover (FR-013b).
func Setup() error {
	setupMu.Lock()
	defer setupMu.Unlock()
	if dbInstanceWrite != nil && dbInstanceRead != nil {
		return nil
	}
	closePoolsLocked()

	write, err := openDbInstance(getWriteConnectionString())
	if err != nil {
		return err
	}
	read, err := openDbInstance(getReadConnectionString())
	if err != nil {
		_ = write.Close()
		return err
	}
	dbInstanceWrite = write
	dbInstanceRead = read
	return nil
}

// Ready reports whether shared Postgres is usable for traffic.
// Connectivity checks use ctx so the readiness probe deadline is respected.
func Ready(ctx context.Context) error {
	if err := Setup(); err != nil {
		return err
	}
	write, err := writeDB()
	if err != nil {
		return err
	}
	read, err := readDB()
	if err != nil {
		return err
	}
	if err := write.PingContext(ctx); err != nil {
		return err
	}
	return read.PingContext(ctx)
}

func Query(query string, args ...any) (rows *sql.Rows, err error) {
	db, err := writeDB()
	if err != nil {
		return nil, err
	}
	return db.Query(query, args...)
}

func writeDB() (*sql.DB, error) {
	if err := Setup(); err != nil {
		return nil, err
	}
	setupMu.Lock()
	defer setupMu.Unlock()
	if dbInstanceWrite == nil {
		return nil, errPostgresUnavailable
	}
	return dbInstanceWrite, nil
}

func readDB() (*sql.DB, error) {
	if err := Setup(); err != nil {
		return nil, err
	}
	setupMu.Lock()
	defer setupMu.Unlock()
	if dbInstanceRead == nil {
		return nil, errPostgresUnavailable
	}
	return dbInstanceRead, nil
}

func closePoolsLocked() {
	if dbInstanceWrite != nil {
		_ = dbInstanceWrite.Close()
		dbInstanceWrite = nil
	}
	if dbInstanceRead != nil {
		_ = dbInstanceRead.Close()
		dbInstanceRead = nil
	}
}

func openDbInstance(connectionString string) (db *sql.DB, err error) {
	if common.GetEnvBool("ENABLE_DD_DATABASE_TRACE") {
		sqltrace.Register("pgx", &pgx.Driver{},
			sqltrace.WithServiceName("review-bizfinder-db"))
		db, err = sqltrace.Open("pgx", connectionString)
	} else {
		// otelsql wraps database/sql so DB work shows as child spans under the HTTP span.
		db, err = otelsql.Open("pgx", connectionString,
			otelsql.WithAttributes(semconv.DBSystemPostgreSQL),
			otelsql.WithSpanOptions(otelsql.SpanOptions{Ping: true}),
		)
	}
	if err != nil {
		return nil, err
	}

	db.SetMaxIdleConns(common.GetEnvInt("DB_MAX_IDLE_CONNS_POSTGRES"))
	db.SetMaxOpenConns(common.GetEnvInt("DB_MAX_OPEN_CONNS_POSTGRES"))
	db.SetConnMaxLifetime(common.GetEnvDurationSeconds("DB_CONN_MAX_LIFETIME_POSTGRES"))
	return db, nil
}

func getWriteConnectionString() string {
	if url := databaseURL(); url != "" {
		return withReviewSearchPath(url)
	}
	return withReviewSearchPath(getConnectionString(common.GetEnv("DB_HOST_POSTGRES_WRITE"), common.GetEnv("DB_PORT_POSTGRES")))
}

func getReadConnectionString() string {
	if url := databaseURL(); url != "" {
		return withReviewSearchPath(url)
	}
	return withReviewSearchPath(getConnectionString(common.GetEnv("DB_HOST_POSTGRES_READ"), common.GetEnv("DB_PORT_POSTGRES")))
}

func databaseURL() string {
	return strings.TrimSpace(common.GetEnv("DATABASE_URL"))
}

func getConnectionString(host, port string) string {
	return fmt.Sprintf(
		"host=%v port=%v user=%v password=%v dbname=%v sslmode=disable connect_timeout=%d statement_timeout=%ds lock_timeout=%d",
		host, port, common.GetEnv("POSTGRES_USER"), common.GetEnv("POSTGRES_PASSWORD"), common.GetEnv("POSTGRES_DB"),
		common.GetEnvInt("DB_TIMEOUT_SECONDS_POSTGRES"), common.GetEnvInt("DB_TIMEOUT_SECONDS_POSTGRES"),
		common.GetEnvInt("DB_LOCK_TIMEOUT_MILLIS_POSTGRES"),
	)
}

// withReviewSearchPath keeps pool sessions on the review schema.
// Schema-qualified names (business.businesses) still resolve.
func withReviewSearchPath(conn string) string {
	if strings.Contains(strings.ToLower(conn), "search_path") {
		return conn
	}
	if strings.Contains(conn, "://") {
		sep := "?"
		if strings.Contains(conn, "?") {
			sep = "&"
		}
		return conn + sep + "search_path=" + reviewSearchPath
	}
	return strings.TrimSpace(conn) + " search_path=" + reviewSearchPath
}

type DatabaseCommonsImpl struct{}

func (d *DatabaseCommonsImpl) BeginTransaction() (repository.Transaction, error) {
	db, err := writeDB()
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}

	return &repository.TransactionImpl{Tx: tx}, err
}

func (d *DatabaseCommonsImpl) BeginTransactionContext(ctx context.Context) (repository.Transaction, error) {
	db, err := writeDB()
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}

	return &repository.TransactionImpl{Tx: tx}, err
}

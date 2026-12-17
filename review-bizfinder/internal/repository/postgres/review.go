package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/claudemirbezera/review-bizfinder/internal/common"
	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
	"github.com/jackc/pgx/v5/pgconn"
)

// reviewResponseColumns matches scanReview. Bigints are cast to text for JSON parity.
const reviewResponseColumns = "id::text, user_id::text, business_id::text, rating, comment, created_at, updated_at"

type ReviewRepository interface {
	CreateReview(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error)
	ListByBusinessID(ctx context.Context, businessID int64, limit, offset int, tx repository.Transaction) ([]domain.ReviewResponse, error)
	GetByID(ctx context.Context, id string, tx repository.Transaction) (domain.ReviewResponse, error)
}

var (
	setupReviewRepository    sync.Once
	reviewRepositoryInstance ReviewRepository
)

type reviewRepositoryImpl struct{}

func NewReviewRepository() ReviewRepository {
	setupReviewRepository.Do(func() {
		reviewRepositoryInstance = &reviewRepositoryImpl{}
	})
	return reviewRepositoryInstance
}

func (r reviewRepositoryImpl) CreateReview(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	insertQuery := `INSERT INTO review.reviews (user_id, business_id, rating, comment)
	VALUES ($1, $2, $3, $4)
	RETURNING ` + reviewResponseColumns

	args := []any{userID, businessID, rating, comment}

	var row *sql.Row
	if tx != nil {
		row = tx.QueryRowContext(ctx, insertQuery, args...)
	} else {
		db, dbErr := writeDB()
		if dbErr != nil {
			return domain.ReviewResponse{}, dbErr
		}
		row = db.QueryRowContext(ctx, insertQuery, args...)
	}

	review, err := scanReview(row)
	if err != nil {
		return domain.ReviewResponse{}, mapCreateError(err)
	}
	return review, nil
}

func (r reviewRepositoryImpl) ListByBusinessID(ctx context.Context, businessID int64, limit, offset int, tx repository.Transaction) ([]domain.ReviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	query, args, err := psql.Select(reviewResponseColumns).
		From("review.reviews").
		Where(sq.Eq{"business_id": businessID}).
		OrderBy("created_at DESC", "id DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("list reviews: build query: %w", err)
	}

	var rows *sql.Rows
	if tx != nil {
		rows, err = tx.QueryContext(ctx, query, args...)
	} else {
		var db *sql.DB
		db, err = readDB()
		if err != nil {
			return nil, err
		}
		rows, err = db.QueryContext(ctx, query, args...)
	}
	if err != nil {
		return nil, fmt.Errorf("list reviews: %w", err)
	}
	defer rows.Close()

	items := make([]domain.ReviewResponse, 0)
	for rows.Next() {
		item, scanErr := scanReview(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("list reviews: scan: %w", scanErr)
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("list reviews: rows: %w", err)
	}
	return items, nil
}

func (r reviewRepositoryImpl) GetByID(ctx context.Context, id string, tx repository.Transaction) (domain.ReviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	query := "SELECT " + reviewResponseColumns + " FROM review.reviews WHERE id = $1::bigint"

	var row *sql.Row
	if tx != nil {
		row = tx.QueryRowContext(ctx, query, id)
	} else {
		db, dbErr := readDB()
		if dbErr != nil {
			return domain.ReviewResponse{}, dbErr
		}
		row = db.QueryRowContext(ctx, query, id)
	}

	review, err := scanReview(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ReviewResponse{}, ErrReviewNotFound
		}
		return domain.ReviewResponse{}, fmt.Errorf("get review by id: %w", err)
	}
	return review, nil
}

func mapCreateError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrConflict
		case "23503":
			constraint := strings.ToLower(pgErr.ConstraintName)
			if strings.Contains(constraint, "business_id") {
				return ErrBusinessNotFound
			}
			return fmt.Errorf("create review: %w", err)
		}
	}
	return fmt.Errorf("create review: %w", err)
}

type scanner interface {
	Scan(dest ...any) error
}

func scanReview(s scanner) (domain.ReviewResponse, error) {
	var review domain.ReviewResponse
	var comment sql.NullString
	var createdAt time.Time
	var updatedAt time.Time

	err := s.Scan(
		&review.ID,
		&review.UserID,
		&review.BusinessID,
		&review.Rating,
		&comment,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return review, err
	}

	if comment.Valid {
		value := comment.String
		review.Comment = &value
	}
	review.CreatedAt = createdAt
	review.UpdatedAt = updatedAt
	return review, nil
}

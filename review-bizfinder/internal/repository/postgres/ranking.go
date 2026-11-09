package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	"github.com/claudemirbezera/review-bizfinder/internal/common"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
)

// RankingRepository loads review aggregates and updates business.businesses
// ranking columns on a shared transaction.
type RankingRepository interface {
	// ListBusinessIDs returns every business id (including zero-review rows).
	ListBusinessIDs(ctx context.Context, tx repository.Transaction) ([]int64, error)
	// BusinessReviewStats returns SUM(rating) and COUNT(*) for a business.
	// When the business has no reviews, sum is 0 and count is 0.
	BusinessReviewStats(ctx context.Context, businessID int64, tx repository.Transaction) (sumRatings float64, reviewCount int, err error)
	// GlobalMeanRating returns AVG(rating) across all reviews.
	// hasReviews is false when the catalog is empty.
	GlobalMeanRating(ctx context.Context, tx repository.Transaction) (mean float64, hasReviews bool, err error)
	// UpdateBusinessAggregates writes avg_rating, review_count, and ranking_score
	// for the given business id on the shared tx.
	UpdateBusinessAggregates(ctx context.Context, businessID int64, avgRating float64, reviewCount int, rankingScore float64, tx repository.Transaction) error
}

var (
	setupRankingRepository    sync.Once
	rankingRepositoryInstance RankingRepository
)

type rankingRepositoryImpl struct{}

func NewRankingRepository() RankingRepository {
	setupRankingRepository.Do(func() {
		rankingRepositoryInstance = &rankingRepositoryImpl{}
	})
	return rankingRepositoryInstance
}

func (r rankingRepositoryImpl) ListBusinessIDs(ctx context.Context, tx repository.Transaction) ([]int64, error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	const query = `SELECT id FROM business.businesses ORDER BY id ASC`

	rows, err := queryRows(ctx, tx, query)
	if err != nil {
		return nil, fmt.Errorf("list business ids: %w", err)
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list business ids: scan: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list business ids: rows: %w", err)
	}
	return ids, nil
}

func (r rankingRepositoryImpl) BusinessReviewStats(ctx context.Context, businessID int64, tx repository.Transaction) (float64, int, error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	const query = `
SELECT COALESCE(SUM(rating), 0)::float8, COUNT(*)::int
FROM review.reviews
WHERE business_id = $1`

	row, err := queryRow(ctx, tx, query, businessID)
	if err != nil {
		return 0, 0, fmt.Errorf("business review stats: %w", err)
	}

	var sum float64
	var count int
	if err := row.Scan(&sum, &count); err != nil {
		return 0, 0, fmt.Errorf("business review stats: scan: %w", err)
	}
	return sum, count, nil
}

func (r rankingRepositoryImpl) GlobalMeanRating(ctx context.Context, tx repository.Transaction) (float64, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	const query = `
SELECT AVG(rating)::float8, COUNT(*)::int
FROM review.reviews`

	row, err := queryRow(ctx, tx, query)
	if err != nil {
		return 0, false, fmt.Errorf("global mean rating: %w", err)
	}

	var mean sql.NullFloat64
	var count int
	if err := row.Scan(&mean, &count); err != nil {
		return 0, false, fmt.Errorf("global mean rating: scan: %w", err)
	}
	if count == 0 || !mean.Valid {
		return 0, false, nil
	}
	return mean.Float64, true, nil
}

func (r rankingRepositoryImpl) UpdateBusinessAggregates(
	ctx context.Context,
	businessID int64,
	avgRating float64,
	reviewCount int,
	rankingScore float64,
	tx repository.Transaction,
) error {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	const query = `
UPDATE business.businesses
SET avg_rating = $2,
    review_count = $3,
    ranking_score = $4
WHERE id = $1`

	result, err := exec(ctx, tx, query, businessID, avgRating, reviewCount, rankingScore)
	if err != nil {
		return fmt.Errorf("update business aggregates: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update business aggregates: rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("update business aggregates: business %d not found", businessID)
	}
	return nil
}

func queryRow(ctx context.Context, tx repository.Transaction, query string, args ...any) (*sql.Row, error) {
	if tx != nil {
		return tx.QueryRowContext(ctx, query, args...), nil
	}
	if dbInstanceWrite == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	return dbInstanceWrite.QueryRowContext(ctx, query, args...), nil
}

func queryRows(ctx context.Context, tx repository.Transaction, query string, args ...any) (*sql.Rows, error) {
	if tx != nil {
		return tx.QueryContext(ctx, query, args...)
	}
	if dbInstanceWrite == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	return dbInstanceWrite.QueryContext(ctx, query, args...)
}

func exec(ctx context.Context, tx repository.Transaction, query string, args ...any) (sql.Result, error) {
	if tx != nil {
		return tx.ExecContext(ctx, query, args...)
	}
	if dbInstanceWrite == nil {
		return nil, fmt.Errorf("database is not initialized")
	}
	return dbInstanceWrite.ExecContext(ctx, query, args...)
}

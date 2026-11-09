package ranking

import (
	"context"
	"fmt"

	"github.com/claudemirbezera/review-bizfinder/internal/repository"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
)

// Service refreshes business ranking aggregates from review.reviews.
type Service struct {
	repo postgres.RankingRepository
	db   repository.DatabaseCommons
}

// NewService builds a ranking service. nil repo uses the default postgres impl.
func NewService(repo postgres.RankingRepository) *Service {
	if repo == nil {
		repo = postgres.NewRankingRepository()
	}
	return &Service{
		repo: repo,
		db:   &postgres.DatabaseCommonsImpl{},
	}
}

// RefreshBusiness recomputes avg_rating, review_count, and ranking_score for
// businessID from review.reviews and writes them on the shared transaction.
func (s *Service) RefreshBusiness(ctx context.Context, businessID int64, tx repository.Transaction) error {
	if s == nil {
		return fmt.Errorf("ranking service is nil")
	}

	sum, count, err := s.repo.BusinessReviewStats(ctx, businessID, tx)
	if err != nil {
		return err
	}

	mean, hasReviews, err := s.repo.GlobalMeanRating(ctx, tx)
	if err != nil {
		return err
	}
	m := ResolvePriorMean(mean, hasReviews)
	avg := AvgRating(sum, count)
	score := RankingScore(sum, count, m)

	if err := s.repo.UpdateBusinessAggregates(ctx, businessID, avg, count, score, tx); err != nil {
		return err
	}
	return nil
}

// ReconcileAll recomputes aggregates for every business (including zero-review
// rows, which get ranking_score = m). Each business is refreshed in its own
// transaction. Returns the number of businesses processed.
func (s *Service) ReconcileAll(ctx context.Context) (int, error) {
	if s == nil {
		return 0, fmt.Errorf("ranking service is nil")
	}

	ids, err := s.repo.ListBusinessIDs(ctx, nil)
	if err != nil {
		return 0, err
	}

	for i, businessID := range ids {
		tx, err := s.db.BeginTransactionContext(ctx)
		if err != nil {
			return i, fmt.Errorf("reconcile business %d: begin: %w", businessID, err)
		}
		if err := s.RefreshBusiness(ctx, businessID, tx); err != nil {
			_ = tx.Rollback()
			return i, fmt.Errorf("reconcile business %d: %w", businessID, err)
		}
		if err := tx.Commit(); err != nil {
			return i, fmt.Errorf("reconcile business %d: commit: %w", businessID, err)
		}
	}
	return len(ids), nil
}

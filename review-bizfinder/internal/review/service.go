package review

import (
	"context"

	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
)

type ReviewService interface {
	Create(ctx context.Context, userID, businessID int64, req domain.CreateReviewRequest) (domain.ReviewResponse, error)
}

type ReviewServiceImpl struct {
	postgresDatabaseCommons repository.DatabaseCommons
	reviewRepository        postgres.ReviewRepository
	onReviewChanged         ReviewChangedHook
}

func NewService() *ReviewServiceImpl {
	return &ReviewServiceImpl{
		postgresDatabaseCommons: &postgres.DatabaseCommonsImpl{},
		reviewRepository:        postgres.NewReviewRepository(),
		onReviewChanged:         NopReviewChanged{},
	}
}

func (s *ReviewServiceImpl) Create(ctx context.Context, userID, businessID int64, req domain.CreateReviewRequest) (result domain.ReviewResponse, err error) {
	if err = req.Validate(); err != nil {
		return result, err
	}

	var tx repository.Transaction
	tx, err = s.postgresDatabaseCommons.BeginTransactionContext(ctx)
	if err != nil {
		return
	}

	result, err = s.reviewRepository.CreateReview(ctx, userID, businessID, req.Rating, req.Comment, tx)
	if err != nil {
		errrb := tx.Rollback()
		if errrb != nil {
			return result, errrb
		}
		return
	}

	if err = tx.Commit(); err != nil {
		return
	}

	hook := s.onReviewChanged
	if hook == nil {
		hook = NopReviewChanged{}
	}
	if err = hook.OnReviewChanged(ctx, businessID); err != nil {
		return result, err
	}
	return
}

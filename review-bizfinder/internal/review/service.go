package review

import (
	"context"

	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
)

type ReviewService interface {
	Create(ctx context.Context, userID string, businessID int64, req domain.CreateReviewRequest) (domain.ReviewResponse, error)
	ListByBusiness(ctx context.Context, req domain.ListReviewsRequest) (domain.ReviewListResponse, error)
	GetByID(ctx context.Context, id string) (domain.ReviewResponse, error)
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

// SetOnReviewChanged replaces the post-write hook. nil resets to NopReviewChanged.
func (s *ReviewServiceImpl) SetOnReviewChanged(hook ReviewChangedHook) {
	if s == nil {
		return
	}
	if hook == nil {
		s.onReviewChanged = NopReviewChanged{}
		return
	}
	s.onReviewChanged = hook
}

func (s *ReviewServiceImpl) Create(ctx context.Context, userID string, businessID int64, req domain.CreateReviewRequest) (result domain.ReviewResponse, err error) {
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

	hook := s.onReviewChanged
	if hook == nil {
		hook = NopReviewChanged{}
	}
	if err = hook.OnReviewChanged(ctx, businessID, tx); err != nil {
		errrb := tx.Rollback()
		if errrb != nil {
			return result, errrb
		}
		return result, err
	}

	if err = tx.Commit(); err != nil {
		return
	}
	return
}

func (s *ReviewServiceImpl) ListByBusiness(ctx context.Context, req domain.ListReviewsRequest) (domain.ReviewListResponse, error) {
	limit, offset := domain.NormalizeListQuery(req.Limit, req.Offset)

	items, err := s.reviewRepository.ListByBusinessID(ctx, req.BusinessID, limit, offset, nil)
	if err != nil {
		return domain.ReviewListResponse{}, err
	}
	if items == nil {
		items = []domain.ReviewResponse{}
	}

	return domain.ReviewListResponse{
		Items:  items,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (s *ReviewServiceImpl) GetByID(ctx context.Context, id string) (domain.ReviewResponse, error) {
	return s.reviewRepository.GetByID(ctx, id, nil)
}

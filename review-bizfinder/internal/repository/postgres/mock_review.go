package postgres

import (
	"context"

	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
)

type MockReview struct {
	CreateReviewFunc     func(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error)
	ListByBusinessIDFunc func(ctx context.Context, businessID int64, limit, offset int, tx repository.Transaction) ([]domain.ReviewResponse, error)
	GetByIDFunc          func(ctx context.Context, id string, tx repository.Transaction) (domain.ReviewResponse, error)
}

func (m MockReview) CreateReview(ctx context.Context, userID string, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
	if m.CreateReviewFunc == nil {
		return domain.ReviewResponse{}, nil
	}
	return m.CreateReviewFunc(ctx, userID, businessID, rating, comment, tx)
}

func (m MockReview) ListByBusinessID(ctx context.Context, businessID int64, limit, offset int, tx repository.Transaction) ([]domain.ReviewResponse, error) {
	if m.ListByBusinessIDFunc == nil {
		return nil, nil
	}
	return m.ListByBusinessIDFunc(ctx, businessID, limit, offset, tx)
}

func (m MockReview) GetByID(ctx context.Context, id string, tx repository.Transaction) (domain.ReviewResponse, error) {
	if m.GetByIDFunc == nil {
		return domain.ReviewResponse{}, nil
	}
	return m.GetByIDFunc(ctx, id, tx)
}

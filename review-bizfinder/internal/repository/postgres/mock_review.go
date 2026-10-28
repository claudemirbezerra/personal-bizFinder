package postgres

import (
	"context"

	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
)

type MockReview struct {
	CreateReviewFunc func(ctx context.Context, userID, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error)
}

func (m MockReview) CreateReview(ctx context.Context, userID, businessID int64, rating int, comment *string, tx repository.Transaction) (domain.ReviewResponse, error) {
	if m.CreateReviewFunc == nil {
		return domain.ReviewResponse{}, nil
	}
	return m.CreateReviewFunc(ctx, userID, businessID, rating, comment, tx)
}

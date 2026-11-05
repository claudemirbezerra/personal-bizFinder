package ranking

import (
	"context"

	"github.com/claudemirbezera/review-bizfinder/internal/repository"
)

// Hook adapts Service to review.ReviewChangedHook (implicit interface match).
type Hook struct {
	service *Service
}

// NewHook returns a ReviewChangedHook that refreshes ranking on the create tx.
func NewHook(service *Service) *Hook {
	return &Hook{service: service}
}

// OnReviewChanged refreshes aggregates for businessID inside the shared tx.
func (h *Hook) OnReviewChanged(ctx context.Context, businessID int64, tx repository.Transaction) error {
	if h == nil || h.service == nil {
		return nil
	}
	return h.service.RefreshBusiness(ctx, businessID, tx)
}

package review

import (
	"context"

	"github.com/claudemirbezera/review-bizfinder/internal/repository"
)

// ReviewChangedHook runs inside the review write transaction before Commit
// so ranking aggregates and the new review succeed or fail together.
type ReviewChangedHook interface {
	OnReviewChanged(ctx context.Context, businessID int64, tx repository.Transaction) error
}

// NopReviewChanged is the default hook until a ranking implementation is wired.
type NopReviewChanged struct{}

func (NopReviewChanged) OnReviewChanged(context.Context, int64, repository.Transaction) error {
	return nil
}

// OnReviewChanged is the package-level no-op used until a hook is injected.
func OnReviewChanged(ctx context.Context, businessID int64, tx repository.Transaction) error {
	return NopReviewChanged{}.OnReviewChanged(ctx, businessID, tx)
}

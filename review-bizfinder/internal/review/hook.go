package review

import "context"

// ReviewChangedHook runs after a review write commits.
// Story 05 replaces the default no-op with ranking updates.
type ReviewChangedHook interface {
	OnReviewChanged(ctx context.Context, businessID int64) error
}

// NopReviewChanged is the default hook (FR-010).
type NopReviewChanged struct{}

func (NopReviewChanged) OnReviewChanged(context.Context, int64) error {
	return nil
}

// OnReviewChanged is the package-level no-op used until a hook is injected.
func OnReviewChanged(ctx context.Context, businessID int64) error {
	return NopReviewChanged{}.OnReviewChanged(ctx, businessID)
}

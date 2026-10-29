package review

import (
	"context"
	"errors"
	"testing"

	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
	"github.com/google/go-cmp/cmp"
)

func TestNormalizeListQuery(t *testing.T) {
	tests := []struct {
		name       string
		limit      int
		offset     int
		wantLimit  int
		wantOffset int
	}{
		{name: "defaults when zero", limit: 0, offset: 0, wantLimit: domain.DefaultListLimit, wantOffset: 0},
		{name: "keeps valid limit", limit: 50, offset: 10, wantLimit: 50, wantOffset: 10},
		{name: "clamps limit above max", limit: 250, offset: 0, wantLimit: domain.MaxListLimit, wantOffset: 0},
		{name: "default when limit negative", limit: -1, offset: 5, wantLimit: domain.DefaultListLimit, wantOffset: 5},
		{name: "clamps negative offset", limit: 20, offset: -3, wantLimit: 20, wantOffset: 0},
		{name: "min limit one", limit: 1, offset: 0, wantLimit: 1, wantOffset: 0},
		{name: "max limit one hundred", limit: 100, offset: 0, wantLimit: 100, wantOffset: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotLimit, gotOffset := domain.NormalizeListQuery(test.limit, test.offset)
			if gotLimit != test.wantLimit || gotOffset != test.wantOffset {
				t.Fatalf("NormalizeListQuery(%d,%d)=(%d,%d), want (%d,%d)",
					test.limit, test.offset, gotLimit, gotOffset, test.wantLimit, test.wantOffset)
			}
		})
	}
}

func TestListByBusinessAppliesDefaults(t *testing.T) {
	var gotBusinessID int64
	var gotLimit, gotOffset int

	svc := ReviewServiceImpl{
		reviewRepository: postgres.MockReview{
			ListByBusinessIDFunc: func(ctx context.Context, businessID int64, limit, offset int, tx repository.Transaction) ([]domain.ReviewResponse, error) {
				if tx != nil {
					return nil, errors.New("expected nil transaction")
				}
				gotBusinessID = businessID
				gotLimit = limit
				gotOffset = offset
				return []domain.ReviewResponse{sampleReview}, nil
			},
		},
	}

	got, err := svc.ListByBusiness(t.Context(), domain.ListReviewsRequest{BusinessID: 7})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if gotBusinessID != 7 || gotLimit != domain.DefaultListLimit || gotOffset != 0 {
		t.Fatalf("repo args = (%d,%d,%d), want (7,%d,0)", gotBusinessID, gotLimit, gotOffset, domain.DefaultListLimit)
	}
	want := domain.ReviewListResponse{
		Items:  []domain.ReviewResponse{sampleReview},
		Limit:  domain.DefaultListLimit,
		Offset: 0,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("result mismatch (-want +got):\n%s", diff)
	}
}

func TestListByBusinessClampsAndEmptyItems(t *testing.T) {
	svc := ReviewServiceImpl{
		reviewRepository: postgres.MockReview{
			ListByBusinessIDFunc: func(ctx context.Context, businessID int64, limit, offset int, tx repository.Transaction) ([]domain.ReviewResponse, error) {
				if limit != domain.MaxListLimit || offset != 0 {
					return nil, errors.New("unexpected clamp")
				}
				return nil, nil
			},
		},
	}

	got, err := svc.ListByBusiness(t.Context(), domain.ListReviewsRequest{
		BusinessID: 1,
		Limit:      500,
		Offset:     -2,
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	want := domain.ReviewListResponse{
		Items:  []domain.ReviewResponse{},
		Limit:  domain.MaxListLimit,
		Offset: 0,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("result mismatch (-want +got):\n%s", diff)
	}
}

func TestListByBusinessRepositoryError(t *testing.T) {
	wantErr := errors.New("list failed")
	svc := ReviewServiceImpl{
		reviewRepository: postgres.MockReview{
			ListByBusinessIDFunc: func(ctx context.Context, businessID int64, limit, offset int, tx repository.Transaction) ([]domain.ReviewResponse, error) {
				return nil, wantErr
			},
		},
	}

	_, err := svc.ListByBusiness(t.Context(), domain.ListReviewsRequest{BusinessID: 1, Limit: 10})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
}

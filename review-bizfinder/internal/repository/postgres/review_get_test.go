//go:build integration

package postgres

import (
	"errors"
	"testing"
)

func TestGetByID(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	userID, businessID := seedUserAndBusiness(t)
	comment := "get by id"

	created, err := repo.CreateReview(t.Context(), userID, businessID, 4, &comment, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.GetByID(t.Context(), created.ID, nil)
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	if got.ID != created.ID || got.UserID != created.UserID || got.BusinessID != created.BusinessID {
		t.Fatalf("got = %+v, want ids from %+v", got, created)
	}
	if got.Rating != 4 || got.Comment == nil || *got.Comment != comment {
		t.Fatalf("payload = %+v", got)
	}
}

func TestGetByIDNotFound(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()

	_, err := repo.GetByID(t.Context(), "999999", nil)
	if !errors.Is(err, ErrReviewNotFound) {
		t.Fatalf("error = %v, want ErrReviewNotFound", err)
	}
}

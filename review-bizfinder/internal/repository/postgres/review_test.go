//go:build integration

package postgres

import (
	"errors"
	"strconv"
	"testing"

	"github.com/google/uuid"
)

func TestCreateReviewInsert(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	userID, businessID := seedUserAndBusiness(t)
	comment := "Bom atendimento"

	got, err := repo.CreateReview(t.Context(), userID, businessID, 4, &comment, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.ID == "" {
		t.Fatal("created review has an empty id")
	}
	if got.UserID != userID || got.BusinessID != strconv.FormatInt(businessID, 10) {
		t.Fatalf("ids = user %s business %s, want %s/%d", got.UserID, got.BusinessID, userID, businessID)
	}
	if got.Rating != 4 || got.Comment == nil || *got.Comment != comment {
		t.Fatalf("payload = %+v", got)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatalf("timestamps missing: %+v", got)
	}
}

func TestCreateReviewUniqueConflict(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	userID, businessID := seedUserAndBusiness(t)

	if _, err := repo.CreateReview(t.Context(), userID, businessID, 5, nil, nil); err != nil {
		t.Fatalf("first create: %v", err)
	}

	_, err := repo.CreateReview(t.Context(), userID, businessID, 3, nil, nil)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
}

func TestCreateReviewMissingBusiness(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	userID, _ := seedUserAndBusiness(t)

	_, err := repo.CreateReview(t.Context(), userID, 999999, 4, nil, nil)
	if !errors.Is(err, ErrBusinessNotFound) {
		t.Fatalf("error = %v, want ErrBusinessNotFound", err)
	}
}

func TestCreateReviewStoresUUIDAuthorWithoutLoginRow(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	_, businessID := seedUserAndBusiness(t)
	userID := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1").String()

	got, err := repo.CreateReview(t.Context(), userID, businessID, 4, nil, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.UserID != userID {
		t.Fatalf("user_id = %s, want %s", got.UserID, userID)
	}
}

func TestCreateReviewNilCommentStoredNull(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	userID, businessID := seedUserAndBusiness(t)

	got, err := repo.CreateReview(t.Context(), userID, businessID, 2, nil, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if got.Comment != nil {
		t.Fatalf("comment = %v, want nil", got.Comment)
	}

	var raw *string
	err = dbInstanceRead.QueryRowContext(t.Context(),
		`SELECT comment FROM review.reviews WHERE id = $1::bigint`, got.ID,
	).Scan(&raw)
	if err != nil {
		t.Fatalf("read comment: %v", err)
	}
	if raw != nil {
		t.Fatalf("db comment = %v, want NULL", raw)
	}
}

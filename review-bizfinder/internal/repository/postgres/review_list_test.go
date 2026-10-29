//go:build integration

package postgres

import (
	"fmt"
	"testing"
	"time"
)

func TestListByBusinessIDEmpty(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	_, businessID := seedUserAndBusiness(t)

	got, err := repo.ListByBusinessID(t.Context(), businessID, 20, 0, nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("len = %d, want 0", len(got))
	}
}

func TestListByBusinessIDUnknownBusiness(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	_ = seedUsers(t, 1)

	got, err := repo.ListByBusinessID(t.Context(), 999999, 20, 0, nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("len = %d, want 0", len(got))
	}
}

func TestListByBusinessIDNewestFirstAndPagination(t *testing.T) {
	resetTables(t)
	repo := NewReviewRepository()
	users := seedUsers(t, 3)
	businessID := seedBusiness(t)

	base := time.Now().UTC().Truncate(time.Second)
	ids := make([]string, 0, 3)
	for i, userID := range users {
		createdAt := base.Add(time.Duration(i) * time.Minute)
		id := insertReviewAt(t, userID, businessID, 3+i%3, createdAt)
		ids = append(ids, id)
	}
	// ids[0] oldest, ids[2] newest

	firstPage, err := repo.ListByBusinessID(t.Context(), businessID, 2, 0, nil)
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(firstPage) != 2 {
		t.Fatalf("first page len = %d, want 2", len(firstPage))
	}
	if firstPage[0].ID != ids[2] || firstPage[1].ID != ids[1] {
		t.Fatalf("first page ids = [%s %s], want [%s %s]", firstPage[0].ID, firstPage[1].ID, ids[2], ids[1])
	}

	secondPage, err := repo.ListByBusinessID(t.Context(), businessID, 2, 2, nil)
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(secondPage) != 1 || secondPage[0].ID != ids[0] {
		t.Fatalf("second page = %+v, want id %s", secondPage, ids[0])
	}

	seen := map[string]bool{}
	for _, item := range append(firstPage, secondPage...) {
		if seen[item.ID] {
			t.Fatalf("duplicate id %s across pages", item.ID)
		}
		seen[item.ID] = true
	}
}

func seedUsers(t *testing.T, n int) []int64 {
	t.Helper()
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		var id int64
		err := dbInstanceWrite.QueryRowContext(t.Context(), `
			INSERT INTO auth.users (email, password_hash)
			VALUES ($1, 'hash')
			RETURNING id`, fmt.Sprintf("reviewer%d@example.com", i)).Scan(&id)
		if err != nil {
			t.Fatalf("insert user %d: %v", i, err)
		}
		ids = append(ids, id)
	}
	return ids
}

func seedBusiness(t *testing.T) int64 {
	t.Helper()
	var id int64
	err := dbInstanceWrite.QueryRowContext(t.Context(), `
		INSERT INTO business.businesses (name, category, city, state, country)
		VALUES ('Cafe do Porto', 'cafe', 'Sao Paulo', 'SP', 'BR')
		RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatalf("insert business: %v", err)
	}
	return id
}

func insertReviewAt(t *testing.T, userID, businessID int64, rating int, createdAt time.Time) string {
	t.Helper()
	var id string
	err := dbInstanceWrite.QueryRowContext(t.Context(), `
		INSERT INTO review.reviews (user_id, business_id, rating, comment, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		RETURNING id::text`,
		userID, businessID, rating, fmt.Sprintf("comment-%d", rating), createdAt,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert review: %v", err)
	}
	return id
}

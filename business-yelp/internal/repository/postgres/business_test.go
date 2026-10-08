//go:build integration

package postgres

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/claudemirbezera/business-yelp/internal/domain"
	"github.com/google/go-cmp/cmp"
)

func TestInsertAndGetBusinessByID(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	dto := sampleBusinessDTO("Padaria Estrela")
	inserted, err := repo.InsertBusiness(t.Context(), dto, nil)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if inserted.ID == "" {
		t.Fatal("insert returned an empty id")
	}

	got, err := repo.GetBusinessById(t.Context(), inserted.ID, nil)
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	assertBusiness(t, responseFromDTO(inserted.ID, dto), got)

	var lat, lng float64
	err = dbInstanceRead.QueryRowContext(t.Context(),
		`SELECT lat, lng FROM business.businesses WHERE id = $1::bigint`, inserted.ID,
	).Scan(&lat, &lng)
	if err != nil {
		t.Fatalf("read coordinates: %v", err)
	}
	if lat != dto.Lat || lng != dto.Lng {
		t.Fatalf("coordinates = (%v, %v), want (%v, %v)", lat, lng, dto.Lat, dto.Lng)
	}
}

func TestGetBusinessByIDNotFound(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	_, err := repo.GetBusinessById(t.Context(), "999999", nil)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error = %v, want a not found error", err)
	}
}

func TestGetBusinessByIDRejectsNonNumericID(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	_, err := repo.GetBusinessById(t.Context(), "not-a-number", nil)
	if err == nil {
		t.Fatal("expected an error for a non-numeric id")
	}
}

func TestGetBusinessByIDNullDescription(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	var id string
	err := dbInstanceWrite.QueryRowContext(t.Context(), `
		INSERT INTO business.businesses (name, description, category, city, state, country)
		VALUES ('No Description', NULL, 'cafe', 'Sao Paulo', 'SP', 'BR')
		RETURNING id::text`).Scan(&id)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	got, err := repo.GetBusinessById(t.Context(), id, nil)
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	if got.Description != "" {
		t.Fatalf("description = %q, want empty", got.Description)
	}
	if got.Name != "No Description" {
		t.Fatalf("name = %q", got.Name)
	}
}

func TestGetBusinessesFiltersByExactName(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	padaria := sampleBusinessDTO("Padaria Estrela")
	cafe := sampleBusinessDTO("Cafe do Porto")
	cafe.Category = "cafe"

	if _, err := repo.InsertBusiness(t.Context(), padaria, nil); err != nil {
		t.Fatalf("insert padaria: %v", err)
	}
	if _, err := repo.InsertBusiness(t.Context(), cafe, nil); err != nil {
		t.Fatalf("insert cafe: %v", err)
	}

	got, err := repo.GetBusinesses(t.Context(), BusinessQuery{Term: padaria.Name}, nil)
	if err != nil {
		t.Fatalf("get businesses: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	assertBusiness(t, responseFromDTO(got[0].ID, padaria), got[0])
}

func TestGetBusinessesEmptyTermReturnsAll(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	first := sampleBusinessDTO("Cafe do Porto")
	second := sampleBusinessDTO("Padaria Estrela")
	if _, err := repo.InsertBusiness(t.Context(), first, nil); err != nil {
		t.Fatalf("insert first: %v", err)
	}
	if _, err := repo.InsertBusiness(t.Context(), second, nil); err != nil {
		t.Fatalf("insert second: %v", err)
	}

	got, err := repo.GetBusinesses(t.Context(), BusinessQuery{}, nil)
	if err != nil {
		t.Fatalf("get businesses: %v", err)
	}

	got = sortedByName(got)
	want := []domain.BusinessResponse{
		responseFromDTO(idByName(t, got, first.Name), first),
		responseFromDTO(idByName(t, got, second.Name), second),
	}
	assertBusiness(t, want, got)
}

func TestGetBusinessesUnknownName(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	if _, err := repo.InsertBusiness(t.Context(), sampleBusinessDTO("Padaria Estrela"), nil); err != nil {
		t.Fatalf("insert: %v", err)
	}

	got, err := repo.GetBusinesses(t.Context(), BusinessQuery{Term: "missing"}, nil)
	if err != nil {
		t.Fatalf("get businesses: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("len = %d, want 0", len(got))
	}
}

func TestGetBusinessesCanceledContext(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := repo.GetBusinesses(ctx, BusinessQuery{Term: "Padaria Estrela"}, nil)
	if err == nil || !strings.Contains(err.Error(), "get businesses") {
		t.Fatalf("error = %v, want a get businesses error", err)
	}
}

func TestInsertBusinessTransactionVisibility(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()
	commons := &DatabaseCommonsImpl{}
	dto := sampleBusinessDTO("Hamburgueria Norte")

	tx, err := commons.BeginTransactionContext(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })

	inserted, err := repo.InsertBusiness(t.Context(), dto, tx)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	inside, err := repo.GetBusinessById(t.Context(), inserted.ID, tx)
	if err != nil {
		t.Fatalf("get inside transaction: %v", err)
	}
	assertBusiness(t, responseFromDTO(inserted.ID, dto), inside)

	listed, err := repo.GetBusinesses(t.Context(), BusinessQuery{Term: dto.Name}, tx)
	if err != nil {
		t.Fatalf("list inside transaction: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != inserted.ID {
		t.Fatalf("list inside transaction = %+v, want id %s", listed, inserted.ID)
	}

	_, err = repo.GetBusinessById(t.Context(), inserted.ID, nil)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("read outside transaction error = %v, want not found", err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	outside, err := repo.GetBusinessById(t.Context(), inserted.ID, nil)
	if err != nil {
		t.Fatalf("get after commit: %v", err)
	}
	assertBusiness(t, responseFromDTO(inserted.ID, dto), outside)
}

func sampleBusinessDTO(name string) domain.BusinessDTO {
	return domain.BusinessDTO{
		Name:         name,
		Description:  "Pão e café da manhã",
		Category:     "bakery",
		City:         "Sao Paulo",
		State:        "SP",
		Country:      "BR",
		Lat:          -23.5505,
		Lng:          -46.6333,
		AvgRating:    4.5,
		ReviewCount:  3,
		RankingScore: 12.25,
	}
}

func responseFromDTO(id string, dto domain.BusinessDTO) domain.BusinessResponse {
	return domain.BusinessResponse{
		ID:           id,
		Name:         dto.Name,
		Description:  dto.Description,
		Category:     dto.Category,
		City:         dto.City,
		AvgRating:    dto.AvgRating,
		ReviewCount:  dto.ReviewCount,
		RankingScore: dto.RankingScore,
	}
}

func assertBusiness[T any](t *testing.T, want, got T) {
	t.Helper()
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("business mismatch (-want +got):\n%s", diff)
	}
}

func sortedByName(businesses []domain.BusinessResponse) []domain.BusinessResponse {
	out := append([]domain.BusinessResponse(nil), businesses...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func idByName(t *testing.T, businesses []domain.BusinessResponse, name string) string {
	t.Helper()
	for _, business := range businesses {
		if business.Name == name {
			return business.ID
		}
	}
	t.Fatalf("business %q not found", name)
	return ""
}

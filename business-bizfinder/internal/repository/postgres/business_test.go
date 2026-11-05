//go:build integration

package postgres

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/domain"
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

func TestGetBusinessesNameContains(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	padaria := sampleBusinessDTO("Padaria Estrela")
	cafe := sampleBusinessDTO("Cafe do Porto")
	cafe.Category = "cafe"
	cafe.City = "Porto"

	if _, err := repo.InsertBusiness(t.Context(), padaria, nil); err != nil {
		t.Fatalf("insert padaria: %v", err)
	}
	if _, err := repo.InsertBusiness(t.Context(), cafe, nil); err != nil {
		t.Fatalf("insert cafe: %v", err)
	}

	got, err := repo.GetBusinesses(t.Context(), BusinessQuery{Term: "estrela"}, nil)
	if err != nil {
		t.Fatalf("get businesses: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	assertBusiness(t, responseFromDTO(got[0].ID, padaria), got[0])
}

func TestGetBusinessesFiltersByCategoryAndCity(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	padaria := sampleBusinessDTO("Padaria Estrela")
	cafe := sampleBusinessDTO("Cafe do Porto")
	cafe.Category = "cafe"
	cafe.City = "Porto"
	cafe.State = "PT"

	if _, err := repo.InsertBusiness(t.Context(), padaria, nil); err != nil {
		t.Fatalf("insert padaria: %v", err)
	}
	insertedCafe, err := repo.InsertBusiness(t.Context(), cafe, nil)
	if err != nil {
		t.Fatalf("insert cafe: %v", err)
	}

	byCategory, err := repo.GetBusinesses(t.Context(), BusinessQuery{Category: "cafe"}, nil)
	if err != nil {
		t.Fatalf("filter by category: %v", err)
	}
	if len(byCategory) != 1 || byCategory[0].ID != insertedCafe.ID {
		t.Fatalf("category filter = %+v, want id %s", byCategory, insertedCafe.ID)
	}

	partialCategory, err := repo.GetBusinesses(t.Context(), BusinessQuery{Category: "caf"}, nil)
	if err != nil {
		t.Fatalf("partial category: %v", err)
	}
	if len(partialCategory) != 0 {
		t.Fatalf("partial category len = %d, want 0", len(partialCategory))
	}

	byCity, err := repo.GetBusinesses(t.Context(), BusinessQuery{City: "Sao Paulo"}, nil)
	if err != nil {
		t.Fatalf("filter by city: %v", err)
	}
	if len(byCity) != 1 || byCity[0].Name != padaria.Name {
		t.Fatalf("city filter = %+v, want %s", byCity, padaria.Name)
	}

	partialCity, err := repo.GetBusinesses(t.Context(), BusinessQuery{City: "paulo"}, nil)
	if err != nil {
		t.Fatalf("partial city: %v", err)
	}
	if len(partialCity) != 0 {
		t.Fatalf("partial city len = %d, want 0", len(partialCity))
	}

	byState, err := repo.GetBusinesses(t.Context(), BusinessQuery{City: "SP"}, nil)
	if err != nil {
		t.Fatalf("filter by state: %v", err)
	}
	if len(byState) != 1 || byState[0].Name != padaria.Name {
		t.Fatalf("state filter = %+v, want %s", byState, padaria.Name)
	}

	combined, err := repo.GetBusinesses(t.Context(), BusinessQuery{Term: "cafe", Category: "cafe", City: "Porto"}, nil)
	if err != nil {
		t.Fatalf("combined filter: %v", err)
	}
	if len(combined) != 1 || combined[0].ID != insertedCafe.ID {
		t.Fatalf("combined filter = %+v, want id %s", combined, insertedCafe.ID)
	}
}

func TestGetBusinessesDefaultsSizeToTen(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	const total = 12
	for i := 1; i <= total; i++ {
		dto := sampleBusinessDTO(fmt.Sprintf("Business %02d", i))
		if _, err := repo.InsertBusiness(t.Context(), dto, nil); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}

	firstPage, err := repo.GetBusinesses(t.Context(), BusinessQuery{}, nil)
	if err != nil {
		t.Fatalf("default page: %v", err)
	}
	if len(firstPage) != DefaultBusinessPageSize {
		t.Fatalf("len = %d, want %d", len(firstPage), DefaultBusinessPageSize)
	}
	if firstPage[0].Name != "Business 01" || firstPage[len(firstPage)-1].Name != "Business 10" {
		t.Fatalf("default page names = %s .. %s", firstPage[0].Name, firstPage[len(firstPage)-1].Name)
	}

	secondPage, err := repo.GetBusinesses(t.Context(), BusinessQuery{Page: 2, Size: DefaultBusinessPageSize}, nil)
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(secondPage) != total-DefaultBusinessPageSize {
		t.Fatalf("second page len = %d, want %d", len(secondPage), total-DefaultBusinessPageSize)
	}
	if secondPage[0].Name != "Business 11" {
		t.Fatalf("second page starts at %s", secondPage[0].Name)
	}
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

func TestGetBusinessesOrdersByRankingScoreDesc(t *testing.T) {
	resetTables(t)
	repo := NewBusinessRepository()

	scores := []float64{1.1, 9.9, 5.5, 7.7, 3.3}
	for i, score := range scores {
		dto := sampleBusinessDTO(fmt.Sprintf("Biz %d", i))
		dto.RankingScore = score
		if _, err := repo.InsertBusiness(t.Context(), dto, nil); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}

	got, err := repo.GetBusinesses(t.Context(), BusinessQuery{Size: 10}, nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != len(scores) {
		t.Fatalf("len = %d, want %d", len(got), len(scores))
	}
	for i := 0; i+1 < len(got); i++ {
		if got[i].RankingScore < got[i+1].RankingScore {
			t.Fatalf("adjacent pair out of order at %d: %v then %v", i, got[i].RankingScore, got[i+1].RankingScore)
		}
		if got[i].RankingScore == got[i+1].RankingScore && got[i].ID > got[i+1].ID {
			t.Fatalf("tie-break failed at %d: id %s before %s", i, got[i].ID, got[i+1].ID)
		}
	}

	byName, err := repo.GetBusinesses(t.Context(), BusinessQuery{Sort: domain.SortByName, Size: 10}, nil)
	if err != nil {
		t.Fatalf("list by name: %v", err)
	}
	for i := 0; i+1 < len(byName); i++ {
		if byName[i].Name > byName[i+1].Name {
			t.Fatalf("name order broken at %d: %q then %q", i, byName[i].Name, byName[i+1].Name)
		}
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
		State:        dto.State,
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

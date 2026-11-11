//go:build e2e

package business

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
	"github.com/claudemirbezera/business-bizfinder/internal/testutil"
	"github.com/google/go-cmp/cmp"
)

var (
	esOnce sync.Once
	es     *testutil.Elasticsearch
	esErr  error
)

func ensureSearchIndex(t *testing.T) *testutil.Elasticsearch {
	t.Helper()
	esOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		es, esErr = testutil.StartElasticsearch(ctx)
		if esErr == nil {
			businessService = NewService()
		}
	})
	if esErr != nil {
		t.Fatalf("elasticsearch e2e setup: %v", esErr)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := es.ResetIndex(ctx); err != nil {
		t.Fatalf("reset index: %v", err)
	}
	return es
}

func TestE2ESearchBusinessesDescriptionWordMatch(t *testing.T) {
	t.Log("A word only in the description matches on the index path")
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("1", "Padaria Estrela", "Special espresso blend", "bakery", "Sao Paulo", "SP", 4.0, 2, 10),
		searchDoc("2", "Cafeteria Norte", "Breakfast plates", "cafe", "Campinas", "SP", 4.2, 3, 11),
	)

	got := searchBusinesses(t, url.Values{"q": {"espresso"}})
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("got %#v, want only id 1", got)
	}
}

func TestE2ESearchBusinessesCafeDoesNotMatchCafeteria(t *testing.T) {
	t.Log("Word query cafe does not substring-match Cafeteria")
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("1", "Cafeteria Norte", "Breakfast plates", "cafe", "Campinas", "SP", 4.2, 3, 11),
	)

	got := searchBusinesses(t, url.Values{"q": {"cafe"}})
	if len(got) != 0 {
		t.Fatalf("got %#v, want empty (cafe is not a token of Cafeteria)", got)
	}
}

func TestE2ESearchBusinessesExactCategory(t *testing.T) {
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("1", "Padaria Estrela", "Bread", "bakery", "Sao Paulo", "SP", 4.0, 2, 10),
		searchDoc("2", "Cafe Central", "Coffee", "cafe", "Sao Paulo", "SP", 4.5, 5, 20),
	)

	got := searchBusinesses(t, url.Values{"category": {"cafe"}})
	if len(got) != 1 || got[0].ID != "2" {
		t.Fatalf("got %#v, want only cafe", got)
	}
}

func TestE2ESearchBusinessesExactCityOrState(t *testing.T) {
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("1", "Padaria Estrela", "Bread", "bakery", "Sao Paulo", "SP", 4.0, 2, 10),
		searchDoc("2", "Cafe Central", "Coffee", "cafe", "Campinas", "SP", 4.5, 5, 20),
		searchDoc("3", "Mercado Sul", "Grocery", "market", "Curitiba", "PR", 4.1, 1, 8),
	)

	byCity := searchBusinesses(t, url.Values{"location": {"Sao Paulo"}})
	if len(byCity) != 1 || byCity[0].ID != "1" {
		t.Fatalf("city got %#v, want id 1", byCity)
	}

	byState := searchBusinesses(t, url.Values{"location": {"SP"}})
	if len(byState) != 2 {
		t.Fatalf("state got %#v, want 2 rows", byState)
	}

	partial := searchBusinesses(t, url.Values{"location": {"paulo"}})
	if len(partial) != 0 {
		t.Fatalf("paulo got %#v, want empty (keyword exact)", partial)
	}
}

func TestE2ESearchBusinessesCombinedCriteria(t *testing.T) {
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("1", "Cafe Central", "Espresso and pastries", "cafe", "Sao Paulo", "SP", 4.5, 5, 20),
		searchDoc("2", "Cafe Norte", "Espresso shots", "cafe", "Campinas", "SP", 4.0, 2, 12),
		searchDoc("3", "Padaria Estrela", "Espresso blend", "bakery", "Sao Paulo", "SP", 4.2, 3, 15),
	)

	got := searchBusinesses(t, url.Values{
		"q":        {"espresso"},
		"category": {"cafe"},
		"location": {"Sao Paulo"},
	})
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("got %#v, want only id 1", got)
	}
}

func TestE2ESearchBusinessesRankingOrderAndTieBreak(t *testing.T) {
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("3", "High A", "Ranked", "cafe", "Sao Paulo", "SP", 5.0, 10, 50),
		searchDoc("1", "Tied Low", "Ranked", "cafe", "Sao Paulo", "SP", 4.0, 2, 20),
		searchDoc("2", "Tied High", "Ranked", "cafe", "Sao Paulo", "SP", 4.0, 3, 20),
		searchDoc("4", "Low", "Ranked", "cafe", "Sao Paulo", "SP", 3.0, 1, 5),
	)

	got := searchBusinesses(t, url.Values{"q": {"ranked"}})
	wantIDs := []string{"3", "1", "2", "4"}
	if len(got) != len(wantIDs) {
		t.Fatalf("len = %d, want %d (%#v)", len(got), len(wantIDs), got)
	}
	for i, id := range wantIDs {
		if got[i].ID != id {
			t.Fatalf("order[%d] = %s, want %s (full=%#v)", i, got[i].ID, id, got)
		}
	}
}

func TestE2ESearchBusinessesDefaultPageSize(t *testing.T) {
	ensureSearchIndex(t)
	docs := make([]map[string]any, 0, 12)
	for i := 1; i <= 12; i++ {
		docs = append(docs, searchDoc(
			fmt.Sprintf("%d", i),
			fmt.Sprintf("Business %02d", i),
			"Shared word token",
			"cafe",
			"Sao Paulo",
			"SP",
			4.0,
			1,
			float64(100-i),
		))
	}
	seedSearchDocs(t, docs...)

	got := searchBusinesses(t, url.Values{"q": {"shared"}})
	if len(got) != 10 {
		t.Fatalf("len = %d, want 10", len(got))
	}
	if got[0].Name != "Business 01" || got[9].Name != "Business 10" {
		t.Fatalf("page = %s .. %s", got[0].Name, got[9].Name)
	}
}

func TestE2ESearchBusinessesEmptyIsOK(t *testing.T) {
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("1", "Padaria Estrela", "Bread", "bakery", "Sao Paulo", "SP", 4.0, 2, 10),
	)

	status, header, body := request(t, http.MethodGet, SearchBusinessesHandlerPath+"?q=zzzz-no-match", "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", status, body)
	}
	assertJSONContentType(t, header)
	var got []domain.BusinessResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v body=%s", err, body)
	}
	if len(got) != 0 {
		t.Fatalf("got %#v, want []", got)
	}
	if string(body) != "[]" && string(body) != "null" {
		// Prefer a JSON array; reject object/error shapes.
		var arr []any
		if err := json.Unmarshal(body, &arr); err != nil {
			t.Fatalf("body = %s, want JSON array", body)
		}
	}
}

func TestE2ESearchBusinessesInvalidPage(t *testing.T) {
	ensureSearchIndex(t)
	status, header, body := request(t, http.MethodGet, SearchBusinessesHandlerPath+"?page=abc", "")
	assertError(t, status, header, body, http.StatusBadRequest, "abc is not a valid integer for page")
}

func TestE2ESearchBusinessesIgnoresSortAndTerm(t *testing.T) {
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("1", "Alpha Cafe", "espresso beans", "cafe", "Sao Paulo", "SP", 4.0, 1, 10),
		searchDoc("2", "Beta Spot", "espresso cups", "cafe", "Sao Paulo", "SP", 4.5, 2, 30),
	)

	base := searchBusinesses(t, url.Values{"q": {"espresso"}})
	withNoise := searchBusinesses(t, url.Values{
		"q":    {"espresso"},
		"sort": {"name"},
		"term": {"Alpha"},
	})
	if diff := cmp.Diff(base, withNoise); diff != "" {
		t.Fatalf("sort/term must be ignored (-base +noisy):\n%s", diff)
	}
	if len(base) != 2 || base[0].ID != "2" {
		t.Fatalf("expected ranking order with id 2 first, got %#v", base)
	}
}

func TestE2ESearchBusinessesNotTreatedAsID(t *testing.T) {
	ensureSearchIndex(t)
	status, header, body := request(t, http.MethodGet, SearchBusinessesHandlerPath, "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (not :id), body=%s", status, body)
	}
	assertJSONContentType(t, header)
	var got []domain.BusinessResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode list: %v body=%s", err, body)
	}
}

func TestE2ESearchBusinessesResponseFields(t *testing.T) {
	ensureSearchIndex(t)
	seedSearchDocs(t,
		searchDoc("9", "Cafe Central", "Espresso", "cafe", "Sao Paulo", "SP", 4.5, 12, 4.25),
	)

	status, header, body := request(t, http.MethodGet, SearchBusinessesHandlerPath+"?q=espresso", "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body=%s", status, body)
	}
	assertJSONContentType(t, header)

	var raw []map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(raw) != 1 {
		t.Fatalf("len = %d, want 1", len(raw))
	}
	assertBusinessKeys(t, raw[0], "search hit")
}

func TestE2ESearchBusinessesCatalogFallback(t *testing.T) {
	t.Log("Unreachable index falls back to Postgres; a live index is used again without a restart")
	ensureSearchIndex(t)
	resetTables(t)

	svc, ok := businessService.(*BusinessServiceImpl)
	if !ok {
		t.Fatalf("businessService type = %T", businessService)
	}
	originalClient := svc.searchClient
	prevURL := common.GetEnv("ELASTICSEARCH_URL")
	prevIndex := common.GetEnv("ELASTICSEARCH_INDEX")
	prevLog := slog.Default()
	var logs bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	svc.breaker = search.NewBreaker()

	var renamed bool
	t.Cleanup(func() {
		slog.SetDefault(prevLog)
		svc.searchClient = originalClient
		svc.breaker = search.NewBreaker()
		common.SetEnv("ELASTICSEARCH_URL", prevURL)
		common.SetEnv("ELASTICSEARCH_INDEX", prevIndex)
		if !renamed {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := pg.DB.ExecContext(ctx, `ALTER TABLE business.businesses_down RENAME TO businesses`); err != nil {
			t.Errorf("restore businesses table: %v", err)
		}
	})

	cafeteria := sampleBusinessDTO("Cafeteria Norte")
	cafeteria.Description = "Breakfast plates"
	cafeteria.Category = "cafe"
	cafeteria.City = "Campinas"
	cafeteria.State = "SP"
	createdCafe := postBusiness(t, cafeteria)

	padaria := sampleBusinessDTO("Padaria Estrela")
	padaria.Description = "lavender blend"
	padaria.Category = "cafe"
	padaria.City = "Campinas"
	padaria.State = "SP"
	createdPadaria := postBusiness(t, padaria)

	seedSearchDocs(t,
		searchDoc(createdCafe.ID, cafeteria.Name, cafeteria.Description, cafeteria.Category, cafeteria.City, cafeteria.State, cafeteria.AvgRating, cafeteria.ReviewCount, cafeteria.RankingScore),
		searchDoc(createdPadaria.ID, padaria.Name, padaria.Description, padaria.Category, padaria.City, padaria.State, padaria.AvgRating, padaria.ReviewCount, padaria.RankingScore),
	)

	common.SetEnv("ELASTICSEARCH_URL", "http://127.0.0.1:1")
	unreachable, err := search.NewClient()
	if err != nil || unreachable == nil {
		t.Fatalf("unreachable client: %v", err)
	}
	svc.searchClient = unreachable

	logs.Reset()
	started := time.Now()
	fallback := searchBusinesses(t, url.Values{
		"q":        {"cafe"},
		"category": {"cafe"},
		"location": {"Campinas"},
	})
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("fallback took %s, want under 5s", elapsed)
	}
	if !strings.Contains(logs.String(), "search_backend=catalog") {
		t.Fatalf("log = %s, want search_backend=catalog", logs.String())
	}
	if len(fallback) != 1 || fallback[0].ID != createdCafe.ID {
		t.Fatalf("cafe fallback = %#v, want only Cafeteria %s", fallback, createdCafe.ID)
	}

	logs.Reset()
	descriptionOnly := searchBusinesses(t, url.Values{
		"q":        {"lavender"},
		"category": {"cafe"},
		"location": {"Campinas"},
	})
	if len(descriptionOnly) != 0 {
		t.Fatalf("description-only fallback = %#v, want empty", descriptionOnly)
	}
	if !strings.Contains(logs.String(), "search_backend=catalog") {
		t.Fatalf("log = %s, want search_backend=catalog", logs.String())
	}

	svc.searchClient = originalClient
	logs.Reset()
	fromIndex := searchBusinesses(t, url.Values{"q": {"lavender"}})
	if len(fromIndex) != 1 || fromIndex[0].ID != createdPadaria.ID {
		t.Fatalf("index recovery = %#v, want padaria %s", fromIndex, createdPadaria.ID)
	}
	if !strings.Contains(logs.String(), "search_backend=elasticsearch") {
		t.Fatalf("log = %s, want search_backend=elasticsearch", logs.String())
	}

	logs.Reset()
	word := searchBusinesses(t, url.Values{"q": {"cafe"}})
	if len(word) != 0 {
		t.Fatalf("index cafe = %#v, want empty (Cafeteria is not a word hit)", word)
	}
	if !strings.Contains(logs.String(), "search_backend=elasticsearch") {
		t.Fatalf("log = %s, want search_backend=elasticsearch", logs.String())
	}

	svc.searchClient = unreachable
	if _, err := pg.DB.ExecContext(t.Context(), `ALTER TABLE business.businesses RENAME TO businesses_down`); err != nil {
		t.Fatalf("rename businesses: %v", err)
	}
	renamed = true

	status, header, body := request(t, http.MethodGet, SearchBusinessesHandlerPath+"?q=cafe", "")
	if status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500, body = %s", status, body)
	}
	assertJSONContentType(t, header)
	var asArray []any
	if err := json.Unmarshal(body, &asArray); err == nil {
		t.Fatalf("body is an array: %s", body)
	}
	var got common.DefaultResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode error: %v body=%s", err, body)
	}
	if got.Message == "" {
		t.Fatalf("message is empty: %s", body)
	}
}

func searchBusinesses(t *testing.T, query url.Values) []domain.BusinessResponse {
	t.Helper()
	path := SearchBusinessesHandlerPath
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	status, header, body := request(t, http.MethodGet, path, "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", status, body)
	}
	assertJSONContentType(t, header)

	var raw []map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("decode search list: %v\nbody = %s", err, body)
	}
	for i, item := range raw {
		assertBusinessKeys(t, item, fmt.Sprintf("search item %d", i))
	}

	var got []domain.BusinessResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode search businesses: %v\nbody = %s", err, body)
	}
	return got
}

func seedSearchDocs(t *testing.T, docs ...map[string]any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for _, doc := range docs {
		id := fmt.Sprint(doc["id"])
		if err := es.IndexDocument(ctx, id, doc); err != nil {
			t.Fatalf("index doc %s: %v", id, err)
		}
	}
}

func searchDoc(id, name, description, category, city, state string, avg float64, reviews int, ranking float64) map[string]any {
	return map[string]any{
		"id":            mustInt(id),
		"name":          name,
		"description":   description,
		"category":      category,
		"city":          city,
		"state":         state,
		"country":       "BR",
		"lat":           -23.55,
		"lng":           -46.63,
		"avg_rating":    avg,
		"review_count":  reviews,
		"ranking_score": ranking,
		"created_at":    "2026-01-01T00:00:00Z",
		"updated_at":    "2026-01-01T00:00:00Z",
	}
}

func mustInt(id string) int {
	var n int
	fmt.Sscanf(id, "%d", &n)
	return n
}

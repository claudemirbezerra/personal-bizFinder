//go:build integration

package search_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/business"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
	"github.com/claudemirbezera/business-bizfinder/internal/testutil"
	"github.com/gofiber/fiber/v2"
)

// Integration coverage for reindex-search. Kafka and Connect stay out of this test.
//
//	go test -tags=integration ./internal/search/ -run TestReindex -count=1

var (
	pg *testutil.Postgres
	es *testutil.Elasticsearch
)

func TestMain(m *testing.M) {
	code := 1
	defer func() { os.Exit(code) }()

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()

	var err error
	pg, err = testutil.StartPostgres(ctx)
	if pg != nil {
		defer func() {
			termCtx, termCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer termCancel()
			if termErr := pg.Terminate(termCtx); termErr != nil {
				fmt.Fprintf(os.Stderr, "terminate postgres: %v\n", termErr)
			}
		}()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres integration setup: %v\n", err)
		return
	}
	if err := postgres.Setup(); err != nil {
		fmt.Fprintf(os.Stderr, "postgres setup: %v\n", err)
		return
	}

	es, err = testutil.StartElasticsearch(ctx)
	if es != nil {
		defer func() {
			termCtx, termCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer termCancel()
			if termErr := es.Terminate(termCtx); termErr != nil {
				fmt.Fprintf(os.Stderr, "terminate elasticsearch: %v\n", termErr)
			}
		}()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "elasticsearch integration setup: %v\n", err)
		return
	}

	code = m.Run()
}

func TestReindexRebuildsCatalogAndServesSearchWhileMissing(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	if err := pg.Truncate(ctx); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if err := es.ResetIndex(ctx); err != nil {
		t.Fatalf("reset index: %v", err)
	}

	ids := insertCatalog(t, ctx)
	if err := es.IndexDocument(ctx, "999", map[string]any{
		"id":            999,
		"name":          "Stale",
		"description":   "should disappear",
		"category":      "cafe",
		"city":          "Sao Paulo",
		"state":         "SP",
		"country":       "BR",
		"avg_rating":    1,
		"review_count":  0,
		"ranking_score": 0,
		"created_at":    "2026-01-01T00:00:00Z",
		"updated_at":    "2026-01-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("seed stale doc: %v", err)
	}

	source := &pagingSource{inner: postgres.NewBusinessRepository()}
	written, err := search.Reindex(ctx, source, search.WithPageSize(1), search.WithAfterDelete(func(ctx context.Context) error {
		status := indexStatus(t, ctx)
		if status != http.StatusNotFound {
			t.Fatalf("index status during rebuild = %d, want 404", status)
		}

		business.SetBusinessService(business.NewService())
		app := fiber.New(fiber.Config{DisableStartupMessage: true})
		app.Get(business.SearchBusinessesHandlerPath, business.SearchBusinesses)

		descStatus, descBody := searchHTTP(t, app, "q=lavender")
		if descStatus != http.StatusOK {
			t.Fatalf("description word during gap: status %d body %s", descStatus, descBody)
		}
		var descHits []domain.BusinessResponse
		if err := json.Unmarshal(descBody, &descHits); err != nil {
			t.Fatalf("decode description search: %v body %s", err, descBody)
		}
		if len(descHits) != 0 {
			t.Fatalf("description-only word on catalog = %#v, want empty", descHits)
		}

		nameStatus, nameBody := searchHTTP(t, app, "q=cafe")
		if nameStatus != http.StatusOK {
			t.Fatalf("name search during gap: status %d body %s", nameStatus, nameBody)
		}
		var nameHits []domain.BusinessResponse
		if err := json.Unmarshal(nameBody, &nameHits); err != nil {
			t.Fatalf("decode name search: %v body %s", err, nameBody)
		}
		got := map[string]bool{}
		for _, hit := range nameHits {
			got[hit.ID] = true
		}
		if !got[ids.cafeteria] || !got[ids.cafe] || got[ids.padaria] {
			t.Fatalf("catalog hits = %#v, want cafeteria %s and cafe %s only", nameHits, ids.cafeteria, ids.cafe)
		}
		return nil
	}))
	if err != nil {
		t.Fatalf("reindex: %v", err)
	}

	var catalogCount int
	if err := pg.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM business.businesses`).Scan(&catalogCount); err != nil {
		t.Fatalf("catalog count: %v", err)
	}
	if written != catalogCount {
		t.Fatalf("written = %d, catalog = %d", written, catalogCount)
	}
	if got := indexCount(t, ctx); got != catalogCount {
		t.Fatalf("index count = %d, catalog = %d", got, catalogCount)
	}
	if source.calls != catalogCount+1 {
		t.Fatalf("export calls = %d, want %d (one page per row plus the empty page)", source.calls, catalogCount+1)
	}

	for _, id := range []string{ids.cafeteria, ids.padaria, ids.cafe} {
		if docID := indexedID(t, ctx, id); docID != id {
			t.Fatalf("_id for %s = %q", id, docID)
		}
	}
	if status := docStatus(t, ctx, "999"); status != http.StatusNotFound {
		t.Fatalf("stale _id 999 status = %d, want 404", status)
	}

	client, err := search.NewClient()
	if err != nil || client == nil {
		t.Fatalf("search client: %v", err)
	}
	hits, err := client.Search(ctx, domain.SearchBusinessesRequest{Term: "lavender", Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("word query: %v", err)
	}
	if len(hits) != 1 || hits[0].ID != ids.padaria {
		t.Fatalf("lavender hits = %#v, want padaria %s", hits, ids.padaria)
	}
}

type catalogIDs struct {
	cafeteria string
	padaria   string
	cafe      string
}

func insertCatalog(t *testing.T, ctx context.Context) catalogIDs {
	t.Helper()
	const stmt = `INSERT INTO business.businesses
		(name, description, category, city, state, country, lat, lng, avg_rating, review_count, ranking_score)
		VALUES ($1, $2, $3, $4, $5, 'BR', -23.5, -46.6, $6, $7, $8)
		RETURNING id::text`
	var ids catalogIDs
	rows := []struct {
		dest        *string
		name        string
		description string
		category    string
		city        string
		state       string
		avg         float64
		reviews     int
		ranking     float64
	}{
		{&ids.cafeteria, "Cafeteria Norte", "Breakfast plates", "cafe", "Campinas", "SP", 4.2, 3, 11},
		{&ids.padaria, "Padaria Estrela", "lavender blend", "bakery", "Sao Paulo", "SP", 4.0, 2, 10},
		{&ids.cafe, "Cafe Central", "Espresso", "cafe", "Sao Paulo", "SP", 4.5, 5, 20},
	}
	for _, row := range rows {
		if err := pg.DB.QueryRowContext(ctx, stmt, row.name, row.description, row.category, row.city, row.state, row.avg, row.reviews, row.ranking).Scan(row.dest); err != nil {
			t.Fatalf("insert %s: %v", row.name, err)
		}
	}
	return ids
}

type pagingSource struct {
	inner search.CatalogSource
	calls int
}

func (p *pagingSource) ExportBusinesses(ctx context.Context, page, size int) ([]domain.BusinessCatalogRow, error) {
	p.calls++
	return p.inner.ExportBusinesses(ctx, page, size)
}

func searchHTTP(t *testing.T, app *fiber.App, rawQuery string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, business.SearchBusinessesHandlerPath+"?"+rawQuery, nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("search request: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read search body: %v", err)
	}
	return resp.StatusCode, body
}

func indexStatus(t *testing.T, ctx context.Context) int {
	t.Helper()
	return httpStatus(t, ctx, es.URL+"/businesses")
}

func indexCount(t *testing.T, ctx context.Context) int {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, es.URL+"/businesses/_count", nil)
	if err != nil {
		t.Fatalf("count request: %v", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	defer res.Body.Close()
	var payload struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode count: %v", err)
	}
	return payload.Count
}

func indexedID(t *testing.T, ctx context.Context, id string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, es.URL+"/businesses/_doc/"+id, nil)
	if err != nil {
		t.Fatalf("get doc: %v", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get doc %s: %v", id, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("get doc %s: %s %s", id, res.Status, body)
	}
	var payload struct {
		ID string `json:"_id"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode doc %s: %v", id, err)
	}
	return payload.ID
}

func docStatus(t *testing.T, ctx context.Context, id string) int {
	t.Helper()
	return httpStatus(t, ctx, es.URL+"/businesses/_doc/"+id)
}

func httpStatus(t *testing.T, ctx context.Context, url string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

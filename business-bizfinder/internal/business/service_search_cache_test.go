package business

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
	"github.com/google/go-cmp/cmp"
	"github.com/prometheus/client_golang/prometheus"
)

func TestSearchCacheHitSkipsIndex(t *testing.T) {
	indexRows := []domain.BusinessResponse{{ID: "1", Name: "Cafe Central"}}
	index := &fakeIndex{hits: indexRows}
	repoCalls := 0
	svc := newCachedSearch(t, index, countingRepo(t, &repoCalls, []domain.BusinessResponse{{ID: "catalog"}}))
	logs := captureSearchLogs(t)

	req := domain.SearchBusinessesRequest{Term: "cafe", Category: "bakery", Location: "São Paulo", Page: 1, Size: 10}
	before := counterValue(t, search.BackendElasticsearch)
	beforeMiss := cacheCounterValue(t, "business_cache_miss_total")
	beforeHit := cacheCounterValue(t, "business_cache_hit_total")
	first, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("first search: %v", err)
	}
	if diff := cmp.Diff(indexRows, first); diff != "" {
		t.Fatalf("first rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 1 {
		t.Fatalf("index calls = %d, want 1", index.calls)
	}
	if delta := counterValue(t, search.BackendElasticsearch) - before; delta != 1 {
		t.Fatalf("elasticsearch counter delta = %v, want 1", delta)
	}
	if delta := cacheCounterValue(t, "business_cache_miss_total") - beforeMiss; delta != 1 {
		t.Fatalf("business_cache_miss_total delta = %v, want 1", delta)
	}
	if delta := cacheCounterValue(t, "business_cache_hit_total") - beforeHit; delta != 0 {
		t.Fatalf("business_cache_hit_total delta on miss = %v, want 0", delta)
	}
	miss := lastSearchLog(t, logs)
	if !strings.Contains(miss, "cache_result=miss") || !strings.Contains(miss, "search_backend=elasticsearch") {
		t.Fatalf("miss log = %s", miss)
	}

	before = counterValue(t, search.BackendElasticsearch)
	beforeCatalog := counterValue(t, search.BackendCatalog)
	beforeMiss = cacheCounterValue(t, "business_cache_miss_total")
	beforeHit = cacheCounterValue(t, "business_cache_hit_total")
	second, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("second search: %v", err)
	}
	if diff := cmp.Diff(indexRows, second); diff != "" {
		t.Fatalf("hit rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 1 {
		t.Fatalf("index calls on hit = %d, want 1", index.calls)
	}
	if repoCalls != 0 {
		t.Fatalf("catalog calls on hit = %d, want 0", repoCalls)
	}
	if delta := counterValue(t, search.BackendElasticsearch) - before; delta != 0 {
		t.Fatalf("elasticsearch counter delta on hit = %v, want 0", delta)
	}
	if delta := counterValue(t, search.BackendCatalog) - beforeCatalog; delta != 0 {
		t.Fatalf("catalog counter delta on hit = %v, want 0", delta)
	}
	if delta := cacheCounterValue(t, "business_cache_hit_total") - beforeHit; delta != 1 {
		t.Fatalf("business_cache_hit_total delta = %v, want 1", delta)
	}
	if delta := cacheCounterValue(t, "business_cache_miss_total") - beforeMiss; delta != 0 {
		t.Fatalf("business_cache_miss_total delta on hit = %v, want 0", delta)
	}
	hit := lastSearchLog(t, logs)
	if !strings.Contains(hit, "cache_result=hit") || strings.Contains(hit, "search_backend") {
		t.Fatalf("hit log = %s", hit)
	}
}

func cacheCounterValue(t *testing.T, name string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather metrics: %v", err)
	}
	for _, fam := range families {
		if fam.GetName() != name {
			continue
		}
		for _, metric := range fam.GetMetric() {
			if metric.GetCounter() != nil {
				return metric.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func TestSearchCacheEmptyListHit(t *testing.T) {
	index := &fakeIndex{hits: []domain.BusinessResponse{}}
	repoCalls := 0
	svc := newCachedSearch(t, index, countingRepo(t, &repoCalls, []domain.BusinessResponse{{ID: "catalog"}}))
	logs := captureSearchLogs(t)
	req := domain.SearchBusinessesRequest{Term: "missing", Page: 1, Size: 10}

	before := counterValue(t, search.BackendElasticsearch)
	if _, err := svc.SearchBusinesses(t.Context(), req); err != nil {
		t.Fatalf("first search: %v", err)
	}
	if delta := counterValue(t, search.BackendElasticsearch) - before; delta != 1 {
		t.Fatalf("elasticsearch counter delta = %v, want 1", delta)
	}

	before = counterValue(t, search.BackendElasticsearch)
	got, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("second search: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("rows = %#v, want empty slice", got)
	}
	if index.calls != 1 || repoCalls != 0 {
		t.Fatalf("index calls = %d repo calls = %d, want 1 and 0", index.calls, repoCalls)
	}
	if delta := counterValue(t, search.BackendElasticsearch) - before; delta != 0 {
		t.Fatalf("elasticsearch counter delta on empty hit = %v, want 0", delta)
	}
	hit := lastSearchLog(t, logs)
	if !strings.Contains(hit, "cache_result=hit") || strings.Contains(hit, "search_backend") {
		t.Fatalf("hit log = %s", hit)
	}
}

func TestSearchCacheDifferentIdentityCallsIndex(t *testing.T) {
	index := &fakeIndex{hits: []domain.BusinessResponse{{ID: "1", Name: "Cafe"}}}
	svc := newCachedSearch(t, index, postgres.MockBusiness{})
	base := domain.SearchBusinessesRequest{Term: "cafe", Category: "bakery", Location: "São Paulo", Page: 1, Size: 10}
	if _, err := svc.SearchBusinesses(t.Context(), base); err != nil {
		t.Fatalf("prime: %v", err)
	}

	same := base
	same.Term = "Cafe"
	if _, err := svc.SearchBusinesses(t.Context(), same); err != nil {
		t.Fatalf("case repeat: %v", err)
	}
	if index.calls != 1 {
		t.Fatalf("Cafe called the index again: calls = %d", index.calls)
	}

	normalized := domain.SearchBusinessesRequest{Term: "cafe", Category: "bakery", Location: "São Paulo", Page: 0, Size: 0}
	if _, err := svc.SearchBusinesses(t.Context(), normalized); err != nil {
		t.Fatalf("defaulted page: %v", err)
	}
	if index.calls != 1 {
		t.Fatalf("defaulted page and size called the index: calls = %d", index.calls)
	}

	variants := []domain.SearchBusinessesRequest{
		{Term: "tea", Category: "bakery", Location: "São Paulo", Page: 1, Size: 10},
		{Term: "cafe", Category: "bar", Location: "São Paulo", Page: 1, Size: 10},
		{Term: "cafe", Category: "bakery", Location: "Sao Paulo", Page: 1, Size: 10},
		{Term: "cafe", Category: "bakery", Location: "São Paulo", Page: 2, Size: 10},
		{Term: "cafe", Category: "bakery", Location: "São Paulo", Page: 1, Size: 5},
	}
	for _, req := range variants {
		if _, err := svc.SearchBusinesses(t.Context(), req); err != nil {
			t.Fatalf("variant %+v: %v", req, err)
		}
	}
	if index.calls != 1+len(variants) {
		t.Fatalf("index calls = %d, want %d", index.calls, 1+len(variants))
	}
}

func TestSearchCacheSkipsCatalogFallback(t *testing.T) {
	index := &fakeIndex{err: search.ErrUnavailable}
	repoCalls := 0
	catalog := []domain.BusinessResponse{{ID: "catalog", Name: "From Catalog"}}
	svc := newCachedSearch(t, index, countingRepo(t, &repoCalls, catalog))
	logs := captureSearchLogs(t)
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}

	first, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("first search: %v", err)
	}
	if diff := cmp.Diff(catalog, first); diff != "" {
		t.Fatalf("catalog rows mismatch (-want +got):\n%s", diff)
	}
	miss := lastSearchLog(t, logs)
	if !strings.Contains(miss, "cache_result=miss") || !strings.Contains(miss, "search_backend=catalog") {
		t.Fatalf("fallback log = %s", miss)
	}

	if _, err := svc.SearchBusinesses(t.Context(), req); err != nil {
		t.Fatalf("second search: %v", err)
	}
	if index.calls != 2 || repoCalls != 2 {
		t.Fatalf("index calls = %d repo calls = %d, want 2 and 2", index.calls, repoCalls)
	}
	if strings.Contains(logs.String(), "cache_result=hit") {
		t.Fatalf("catalog fallback was served as a hit:\n%s", logs.String())
	}
}

func TestGetBusinessesIgnoresSearchCache(t *testing.T) {
	index := &fakeIndex{hits: []domain.BusinessResponse{{ID: "cached", Name: "From Index"}}}
	repoCalls := 0
	catalog := []domain.BusinessResponse{{ID: "catalog", Name: "From Catalog"}}
	svc := newCachedSearch(t, index, countingRepo(t, &repoCalls, catalog))
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}
	if _, err := svc.SearchBusinesses(t.Context(), req); err != nil {
		t.Fatalf("prime search: %v", err)
	}

	list := domain.GetBusinessesRequest{Term: "cafe", Page: 1, Size: 10}
	for i := 0; i < 2; i++ {
		got, err := svc.GetBusinesses(t.Context(), list)
		if err != nil {
			t.Fatalf("GetBusinesses %d: %v", i+1, err)
		}
		if diff := cmp.Diff(catalog, got); diff != "" {
			t.Fatalf("list rows mismatch (-want +got):\n%s", diff)
		}
	}
	if repoCalls != 2 {
		t.Fatalf("catalog calls = %d, want 2", repoCalls)
	}
	if index.calls != 1 {
		t.Fatalf("index calls = %d, want 1", index.calls)
	}
}

func newCachedSearch(t *testing.T, index searchIndex, repo postgres.BusinessRepository) *BusinessServiceImpl {
	t.Helper()
	svc, _ := newSearchWithRedis(t, index, repo)
	return svc
}

func countingRepo(t *testing.T, calls *int, rows []domain.BusinessResponse) postgres.MockBusiness {
	t.Helper()
	return postgres.MockBusiness{
		GetBusinessesFunc: func(ctx context.Context, query postgres.BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error) {
			*calls++
			return rows, nil
		},
	}
}

func captureSearchLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func lastSearchLog(t *testing.T, buf *bytes.Buffer) string {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], `msg="business search"`) {
			return lines[i]
		}
	}
	t.Fatalf("no business search log in %q", buf.String())
	return ""
}

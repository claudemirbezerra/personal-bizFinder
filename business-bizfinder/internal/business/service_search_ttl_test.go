package business

import (
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/claudemirbezera/business-bizfinder/internal/cache"
	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
	"github.com/google/go-cmp/cmp"
)

func TestSearchStaysStaleUntil120Seconds(t *testing.T) {
	stored := []domain.BusinessResponse{{ID: "1", Name: "First"}}
	fresh := []domain.BusinessResponse{{ID: "2", Name: "Second"}}
	later := []domain.BusinessResponse{{ID: "3", Name: "Third"}}
	index := &fakeIndex{hits: stored}
	svc, mini := newSearchWithRedis(t, index, postgres.MockBusiness{})
	logs := captureSearchLogs(t)
	req := domain.SearchBusinessesRequest{Term: "cafe", Category: "bakery", Location: "São Paulo", Page: 1, Size: 10}

	got, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	if diff := cmp.Diff(stored, got); diff != "" {
		t.Fatalf("stored rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 1 {
		t.Fatalf("index calls = %d, want 1", index.calls)
	}

	index.hits = fresh
	mini.FastForward(119 * time.Second)
	got, err = svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("inside TTL: %v", err)
	}
	if diff := cmp.Diff(stored, got); diff != "" {
		t.Fatalf("stale rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 1 {
		t.Fatalf("index calls inside TTL = %d, want 1", index.calls)
	}
	if line := lastSearchLog(t, logs); !strings.Contains(line, "cache_result=hit") || strings.Contains(line, "search_backend") {
		t.Fatalf("inside TTL log = %s", line)
	}

	mini.FastForward(2 * time.Second)
	got, err = svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("after TTL: %v", err)
	}
	if diff := cmp.Diff(fresh, got); diff != "" {
		t.Fatalf("fresh rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 2 {
		t.Fatalf("index calls after TTL = %d, want 2", index.calls)
	}
	if line := lastSearchLog(t, logs); !strings.Contains(line, "cache_result=miss") || !strings.Contains(line, "search_backend=elasticsearch") {
		t.Fatalf("expired log = %s", line)
	}

	index.hits = later
	got, err = svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("repeat after refresh: %v", err)
	}
	if diff := cmp.Diff(fresh, got); diff != "" {
		t.Fatalf("refreshed rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 2 {
		t.Fatalf("index calls on refreshed hit = %d, want 2", index.calls)
	}
	if line := lastSearchLog(t, logs); !strings.Contains(line, "cache_result=hit") || strings.Contains(line, "search_backend") {
		t.Fatalf("refreshed hit log = %s", line)
	}
}

func TestCatalogFallbackIsNotReplayed(t *testing.T) {
	index := &fakeIndex{err: search.ErrUnavailable}
	repoCalls := 0
	catalog := []domain.BusinessResponse{{ID: "catalog", Name: "From Catalog"}}
	svc, _ := newSearchWithRedis(t, index, countingRepo(t, &repoCalls, catalog))
	logs := captureSearchLogs(t)
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}

	got, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("fallback: %v", err)
	}
	if diff := cmp.Diff(catalog, got); diff != "" {
		t.Fatalf("catalog rows mismatch (-want +got):\n%s", diff)
	}

	got, err = svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("repeat: %v", err)
	}
	if diff := cmp.Diff(catalog, got); diff != "" {
		t.Fatalf("repeat rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 2 || repoCalls != 2 {
		t.Fatalf("index calls = %d repo calls = %d, want 2 and 2", index.calls, repoCalls)
	}
	if strings.Contains(logs.String(), "cache_result=hit") {
		t.Fatalf("catalog fallback was a hit:\n%s", logs.String())
	}
	if line := lastSearchLog(t, logs); !strings.Contains(line, "cache_result=miss") || !strings.Contains(line, "search_backend=catalog") {
		t.Fatalf("repeat log = %s", line)
	}
}

func TestInsertLeavesStoredSearch(t *testing.T) {
	stored := []domain.BusinessResponse{{ID: "1", Name: "Cached"}}
	index := &fakeIndex{hits: stored}
	svc, mini := newSearchWithRedis(t, index, postgres.MockBusiness{})
	svc.postgresDatabaseCommons = postgres.MockDatabaseCommons{}
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}

	if _, err := svc.SearchBusinesses(t.Context(), req); err != nil {
		t.Fatalf("store: %v", err)
	}
	if keys := mini.Keys(); len(keys) != 1 {
		t.Fatalf("keys after store = %v", keys)
	}

	index.hits = []domain.BusinessResponse{{ID: "2", Name: "Changed"}}
	if _, err := svc.InsertBusiness(t.Context(), domain.BusinessDTO{Name: "New Cafe"}); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if keys := mini.Keys(); len(keys) != 1 {
		t.Fatalf("keys after insert = %v, search key was deleted", keys)
	}

	got, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("repeat: %v", err)
	}
	if diff := cmp.Diff(stored, got); diff != "" {
		t.Fatalf("rows after insert mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 1 {
		t.Fatalf("index calls after insert = %d, want 1", index.calls)
	}
}

func newSearchWithRedis(t *testing.T, index searchIndex, repo postgres.BusinessRepository) (*BusinessServiceImpl, *miniredis.Miniredis) {
	t.Helper()
	mini := miniredis.RunT(t)
	prev := common.GetEnv("REDIS_URL")
	common.SetEnv("REDIS_URL", "redis://"+mini.Addr()+"/0")
	t.Cleanup(func() { common.SetEnv("REDIS_URL", prev) })
	client, err := cache.NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client == nil {
		t.Fatal("cache client is nil")
	}
	t.Cleanup(func() { _ = client.Close() })
	svc := &BusinessServiceImpl{
		searchClient:       index,
		breaker:            search.NewBreaker(),
		businessRepository: repo,
		cache:              client,
	}
	return svc, mini
}

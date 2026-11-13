package business

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
	"github.com/google/go-cmp/cmp"
)

func TestEmptyRedisURLBypassesCache(t *testing.T) {
	prevRedis := common.GetEnv("REDIS_URL")
	prevSearch := common.GetEnv("ELASTICSEARCH_URL")
	common.SetEnv("REDIS_URL", "")
	common.SetEnv("ELASTICSEARCH_URL", "")
	t.Cleanup(func() {
		common.SetEnv("REDIS_URL", prevRedis)
		common.SetEnv("ELASTICSEARCH_URL", prevSearch)
	})

	indexRows := []domain.BusinessResponse{{ID: "index", Name: "From Index"}}
	index := &fakeIndex{hits: indexRows}
	svc := NewService()
	if svc.cache != nil {
		t.Fatal("empty REDIS_URL left a cache client")
	}
	svc.searchClient = index
	svc.breaker = search.NewBreaker()
	logs := captureSearchLogs(t)

	got, err := svc.SearchBusinesses(t.Context(), domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("SearchBusinesses: %v", err)
	}
	if diff := cmp.Diff(indexRows, got); diff != "" {
		t.Fatalf("rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 1 {
		t.Fatalf("index calls = %d, want 1", index.calls)
	}
	line := lastSearchLog(t, logs)
	if !strings.Contains(line, "cache_result=bypass") || !strings.Contains(line, "reason=disabled") {
		t.Fatalf("log = %s", line)
	}
}

func TestCacheReadErrorDoesNotOpenBreaker(t *testing.T) {
	indexRows := []domain.BusinessResponse{{ID: "index", Name: "From Index"}}
	catalog := []domain.BusinessResponse{{ID: "catalog", Name: "From Catalog"}}
	index := &parentContextIndex{fakeIndex: fakeIndex{hits: indexRows}}
	repoCalls := 0
	gate := &gateCache{failGet: true, failSet: true}
	svc, mini := newSearchWithRedis(t, index, countingRepo(t, &repoCalls, catalog))
	gate.inner = svc.cache
	svc.cache = gate
	logs := captureSearchLogs(t)
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}
	parent := t.Context()

	for i := 0; i < 3; i++ {
		got, err := svc.SearchBusinesses(parent, req)
		if err != nil {
			t.Fatalf("search %d: %v", i+1, err)
		}
		if diff := cmp.Diff(indexRows, got); diff != "" {
			t.Fatalf("search %d rows mismatch (-want +got):\n%s", i+1, diff)
		}
		if !index.sawLiveParent {
			t.Fatal("index ran with a canceled context")
		}
	}
	if index.calls != 3 {
		t.Fatalf("index calls = %d, want 3", index.calls)
	}
	if repoCalls != 0 {
		t.Fatalf("catalog calls = %d, want 0", repoCalls)
	}
	if svc.cache == nil {
		t.Fatal("cache field was cleared after a read error")
	}
	line := lastSearchLog(t, logs)
	if !strings.Contains(line, "cache_result=bypass") {
		t.Fatalf("log = %s", line)
	}
	if strings.Contains(line, "cache down") {
		t.Fatalf("breaker log includes the cache error: %s", line)
	}

	gate.failGet = false
	gate.failSet = false
	if _, err := svc.SearchBusinesses(parent, req); err != nil {
		t.Fatalf("recovered search: %v", err)
	}
	if index.calls != 4 {
		t.Fatalf("index calls after recovery = %d, want 4", index.calls)
	}
	if keys := mini.Keys(); len(keys) != 1 {
		t.Fatalf("keys after recovery = %v, want the stored page", keys)
	}

	got, err := svc.SearchBusinesses(parent, req)
	if err != nil {
		t.Fatalf("hit: %v", err)
	}
	if diff := cmp.Diff(indexRows, got); diff != "" {
		t.Fatalf("hit rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 4 {
		t.Fatalf("index calls on hit = %d, want 4", index.calls)
	}
	hit := lastSearchLog(t, logs)
	if !strings.Contains(hit, "cache_result=hit") || strings.Contains(hit, "search_backend") {
		t.Fatalf("hit log = %s", hit)
	}
}

func TestCacheSetErrorKeepsAnswer(t *testing.T) {
	indexRows := []domain.BusinessResponse{{ID: "index", Name: "From Index"}}
	index := &fakeIndex{hits: indexRows}
	gate := &gateCache{failSet: true}
	svc, _ := newSearchWithRedis(t, index, postgres.MockBusiness{})
	gate.inner = svc.cache
	svc.cache = gate
	logs := captureSearchLogs(t)
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}

	got, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("SearchBusinesses: %v", err)
	}
	if diff := cmp.Diff(indexRows, got); diff != "" {
		t.Fatalf("rows mismatch (-want +got):\n%s", diff)
	}
	if svc.cache == nil {
		t.Fatal("cache field was cleared after a store error")
	}
	line := lastSearchLog(t, logs)
	if !strings.Contains(line, "cache_result=miss") || strings.Contains(line, "cache_result=bypass") || strings.Contains(line, "cache_result=hit") {
		t.Fatalf("search log = %s", line)
	}
	if !strings.Contains(logs.String(), `msg="cache store failed"`) {
		t.Fatalf("logs = %s", logs.String())
	}

	gate.failSet = false
	if _, err := svc.SearchBusinesses(t.Context(), req); err != nil {
		t.Fatalf("store after recovery: %v", err)
	}
	if index.calls != 2 {
		t.Fatalf("index calls = %d, want 2", index.calls)
	}
	got, err = svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatalf("hit: %v", err)
	}
	if diff := cmp.Diff(indexRows, got); diff != "" {
		t.Fatalf("hit rows mismatch (-want +got):\n%s", diff)
	}
	if index.calls != 2 {
		t.Fatalf("index calls on hit = %d, want 2", index.calls)
	}
	if hit := lastSearchLog(t, logs); !strings.Contains(hit, "cache_result=hit") {
		t.Fatalf("hit log = %s", hit)
	}
}

type gateCache struct {
	inner   searchCache
	failGet bool
	failSet bool
}

func (g *gateCache) GetSearch(ctx context.Context, req domain.SearchBusinessesRequest) ([]domain.BusinessResponse, bool, error) {
	if g.failGet {
		child, cancel := context.WithCancel(ctx)
		cancel()
		if ctx.Err() != nil {
			return nil, false, errors.New("cache down")
		}
		_ = child
		return nil, false, errors.New("cache down")
	}
	return g.inner.GetSearch(ctx, req)
}

func (g *gateCache) SetSearch(ctx context.Context, req domain.SearchBusinessesRequest, rows []domain.BusinessResponse) error {
	if g.failSet {
		return errors.New("cache down")
	}
	return g.inner.SetSearch(ctx, req, rows)
}

func (g *gateCache) GetDetail(ctx context.Context, id string) (domain.BusinessResponse, bool, error) {
	return g.inner.GetDetail(ctx, id)
}

func (g *gateCache) SetDetail(ctx context.Context, id string, row domain.BusinessResponse) error {
	return g.inner.SetDetail(ctx, id, row)
}

func (g *gateCache) ForgetDetail(ctx context.Context, id string) error {
	return g.inner.ForgetDetail(ctx, id)
}

type parentContextIndex struct {
	fakeIndex
	sawLiveParent bool
}

func (p *parentContextIndex) Search(ctx context.Context, req domain.SearchBusinessesRequest) ([]domain.BusinessResponse, error) {
	if ctx.Err() == nil {
		p.sawLiveParent = true
	}
	return p.fakeIndex.Search(ctx, req)
}

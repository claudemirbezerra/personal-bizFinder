package business

import (
	"context"
	"errors"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
	"github.com/google/go-cmp/cmp"
	"github.com/prometheus/client_golang/prometheus"
)

func TestSearchBusinessesFallsBackToCatalog(t *testing.T) {
	var got postgres.BusinessQuery
	catalog := []domain.BusinessResponse{{ID: "4", Name: "Cafeteria Norte"}}
	svc := &BusinessServiceImpl{
		searchClient: &fakeIndex{err: search.ErrUnavailable},
		breaker:      search.NewBreaker(),
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, query postgres.BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error) {
				got = query
				return catalog, nil
			},
		},
	}

	before := counterValue(t, search.BackendCatalog)
	gotRows, err := svc.SearchBusinesses(t.Context(), domain.SearchBusinessesRequest{
		Term:     "cafe",
		Category: "cafe",
		Location: "Sao Paulo",
		Page:     2,
		Size:     5,
	})
	if err != nil {
		t.Fatalf("SearchBusinesses: %v", err)
	}
	if diff := cmp.Diff(catalog, gotRows); diff != "" {
		t.Fatalf("rows mismatch (-want +got):\n%s", diff)
	}
	want := postgres.BusinessQuery{
		Term:     "cafe",
		Category: "cafe",
		City:     "Sao Paulo",
		Page:     2,
		Size:     5,
		Sort:     domain.SortByRanking,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("catalog query mismatch (-want +got):\n%s", diff)
	}
	if delta := counterValue(t, search.BackendCatalog) - before; delta != 1 {
		t.Fatalf("catalog counter delta = %v, want 1", delta)
	}
}

func TestSearchBusinessesZeroHitsSkipCatalog(t *testing.T) {
	called := false
	svc := &BusinessServiceImpl{
		searchClient: &fakeIndex{hits: []domain.BusinessResponse{}},
		breaker:      search.NewBreaker(),
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, query postgres.BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error) {
				called = true
				return []domain.BusinessResponse{{ID: "1"}}, nil
			},
		},
	}

	beforeES := counterValue(t, search.BackendElasticsearch)
	beforeCatalog := counterValue(t, search.BackendCatalog)
	got, err := svc.SearchBusinesses(t.Context(), domain.SearchBusinessesRequest{Term: "missing", Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("SearchBusinesses: %v", err)
	}
	if called {
		t.Fatal("postgres was called for zero index hits")
	}
	if len(got) != 0 {
		t.Fatalf("len = %d, want 0", len(got))
	}
	if delta := counterValue(t, search.BackendElasticsearch) - beforeES; delta != 1 {
		t.Fatalf("elasticsearch counter delta = %v, want 1", delta)
	}
	if delta := counterValue(t, search.BackendCatalog) - beforeCatalog; delta != 0 {
		t.Fatalf("catalog counter delta = %v, want 0", delta)
	}
}

func TestSearchBusinessesEmptyURLUsesCatalog(t *testing.T) {
	prevURL := common.GetEnv("ELASTICSEARCH_URL")
	prevIndex := common.GetEnv("ELASTICSEARCH_INDEX")
	prevRedis := common.GetEnv("REDIS_URL")
	common.SetEnv("ELASTICSEARCH_URL", "")
	common.SetEnv("REDIS_URL", "")
	t.Cleanup(func() {
		common.SetEnv("ELASTICSEARCH_URL", prevURL)
		common.SetEnv("ELASTICSEARCH_INDEX", prevIndex)
		common.SetEnv("REDIS_URL", prevRedis)
	})

	var got postgres.BusinessQuery
	svc := NewService()
	if svc.searchClient != nil {
		t.Fatal("empty ELASTICSEARCH_URL should leave the index client unset")
	}
	if svc.cache != nil {
		t.Fatal("empty REDIS_URL should leave the cache nil")
	}
	svc.businessRepository = postgres.MockBusiness{
		GetBusinessesFunc: func(ctx context.Context, query postgres.BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error) {
			got = query
			return []domain.BusinessResponse{{ID: "2", Name: "Cafe Central"}}, nil
		},
	}

	rows, err := svc.SearchBusinesses(t.Context(), domain.SearchBusinessesRequest{
		Term:     "cafe",
		Category: "cafe",
		Location: "SP",
		Page:     1,
		Size:     10,
	})
	if err != nil {
		t.Fatalf("SearchBusinesses: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != "2" {
		t.Fatalf("rows = %#v", rows)
	}
	if got.City != "SP" || got.Sort != domain.SortByRanking || got.Term != "cafe" {
		t.Fatalf("query = %#v", got)
	}
}

func TestSearchBusinessesBothBackendsFail(t *testing.T) {
	catalogErr := errors.New("catalog down")
	svc := &BusinessServiceImpl{
		searchClient: &fakeIndex{err: search.ErrUnavailable},
		breaker:      search.NewBreaker(),
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, query postgres.BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error) {
				return []domain.BusinessResponse{{ID: "should-not-leak"}}, catalogErr
			},
		},
	}

	before := counterValue(t, search.BackendCatalog)
	rows, err := svc.SearchBusinesses(t.Context(), domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10})
	if !errors.Is(err, catalogErr) {
		t.Fatalf("err = %v, want catalog error", err)
	}
	if rows != nil {
		t.Fatalf("rows = %#v, want nil", rows)
	}
	if delta := counterValue(t, search.BackendCatalog) - before; delta != 0 {
		t.Fatalf("catalog counter delta = %v, want 0", delta)
	}
}

func TestSearchBusinessesOpenBreakerSkipsIndex(t *testing.T) {
	index := &fakeIndex{err: search.ErrUnavailable}
	svc := &BusinessServiceImpl{
		searchClient: index,
		breaker:      search.NewBreaker(),
		businessRepository: postgres.MockBusiness{
			GetBusinessesFunc: func(ctx context.Context, query postgres.BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error) {
				return []domain.BusinessResponse{{ID: "9", Name: "Catalog"}}, nil
			},
		},
	}
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}
	for i := 0; i < 3; i++ {
		if _, err := svc.SearchBusinesses(t.Context(), req); err != nil {
			t.Fatalf("failure %d: %v", i+1, err)
		}
	}
	if index.calls != 3 {
		t.Fatalf("index calls = %d, want 3", index.calls)
	}

	got, err := svc.SearchBusinesses(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if index.calls != 3 {
		t.Fatalf("index called while breaker open: calls = %d", index.calls)
	}
	if len(got) != 1 || got[0].ID != "9" {
		t.Fatalf("got %#v", got)
	}
}

type fakeIndex struct {
	hits  []domain.BusinessResponse
	err   error
	calls int
}

func (f *fakeIndex) Search(context.Context, domain.SearchBusinessesRequest) ([]domain.BusinessResponse, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if f.hits == nil {
		return []domain.BusinessResponse{}, nil
	}
	return f.hits, nil
}

func counterValue(t *testing.T, backend string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather metrics: %v", err)
	}
	for _, fam := range families {
		if fam.GetName() != "business_search_requests_total" {
			continue
		}
		for _, metric := range fam.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "backend" && label.GetValue() == backend && metric.GetCounter() != nil {
					return metric.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

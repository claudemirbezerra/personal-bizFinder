package business

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
	"github.com/google/go-cmp/cmp"
)

func TestDetailCacheHitSkipsCatalog(t *testing.T) {
	row := domain.BusinessResponse{ID: "7", Name: "Cafe Central"}
	calls := 0
	svc, _ := newSearchWithRedis(t, &fakeIndex{}, detailRepo(&calls, row, nil))
	logs := captureSearchLogs(t)

	beforeMiss := cacheCounterValue(t, "business_cache_miss_total")
	beforeHit := cacheCounterValue(t, "business_cache_hit_total")
	for i := 0; i < 2; i++ {
		got, err := svc.GetBusinessById(t.Context(), "7")
		if err != nil {
			t.Fatalf("get %d: %v", i+1, err)
		}
		if diff := cmp.Diff(row, got); diff != "" {
			t.Fatalf("get %d mismatch (-want +got):\n%s", i+1, diff)
		}
	}
	if calls != 1 {
		t.Fatalf("catalog calls = %d, want 1", calls)
	}
	if delta := cacheCounterValue(t, "business_cache_miss_total") - beforeMiss; delta != 1 {
		t.Fatalf("business_cache_miss_total delta = %v, want 1", delta)
	}
	if delta := cacheCounterValue(t, "business_cache_hit_total") - beforeHit; delta != 1 {
		t.Fatalf("business_cache_hit_total delta = %v, want 1", delta)
	}
	line := lastDetailLog(t, logs)
	if !strings.Contains(line, `msg="business detail"`) || !strings.Contains(line, "cache_result=hit") || !strings.Contains(line, "business_id=7") {
		t.Fatalf("hit log = %s", line)
	}
}

func TestDetailErrorsAreNotStored(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "not found", err: fmt.Errorf("business with id 9 not found")},
		{name: "other", err: errors.New("db down")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			svc, mini := newSearchWithRedis(t, &fakeIndex{}, detailRepo(&calls, domain.BusinessResponse{}, test.err))
			for i := 0; i < 2; i++ {
				_, err := svc.GetBusinessById(t.Context(), "9")
				if !errors.Is(err, test.err) && (err == nil || err.Error() != test.err.Error()) {
					t.Fatalf("get %d err = %v, want %v", i+1, err, test.err)
				}
			}
			if calls != 2 {
				t.Fatalf("catalog calls = %d, want 2", calls)
			}
			if keys := mini.Keys(); len(keys) != 0 {
				t.Fatalf("keys = %v, want none", keys)
			}
		})
	}
}

func TestForgetCachedDetailReadsCatalogAgain(t *testing.T) {
	row := domain.BusinessResponse{ID: "7", Name: "Cafe Central"}
	calls := 0
	svc, mini := newSearchWithRedis(t, &fakeIndex{}, detailRepo(&calls, row, nil))
	if _, err := svc.GetBusinessById(t.Context(), "7"); err != nil {
		t.Fatalf("prime: %v", err)
	}
	if err := svc.ForgetCachedDetail(t.Context(), "7"); err != nil {
		t.Fatalf("ForgetCachedDetail: %v", err)
	}
	if _, err := mini.Get("business:7"); err == nil {
		t.Fatal("business:7 still exists")
	}
	if _, err := svc.GetBusinessById(t.Context(), "7"); err != nil {
		t.Fatalf("reread: %v", err)
	}
	if calls != 2 {
		t.Fatalf("catalog calls = %d, want 2", calls)
	}
}

func TestForgetCachedDetailFailureReturnsNil(t *testing.T) {
	row := domain.BusinessResponse{ID: "7", Name: "Cafe Central"}
	calls := 0
	svc, _ := newSearchWithRedis(t, &fakeIndex{}, detailRepo(&calls, row, nil))
	gate := &detailGate{inner: svc.cache, failForget: true}
	svc.cache = gate
	logs := captureSearchLogs(t)
	if _, err := svc.GetBusinessById(t.Context(), "7"); err != nil {
		t.Fatalf("prime: %v", err)
	}
	if err := svc.ForgetCachedDetail(t.Context(), "7"); err != nil {
		t.Fatalf("ForgetCachedDetail err = %v, want nil", err)
	}
	if !strings.Contains(logs.String(), `msg="cache forget failed"`) || !strings.Contains(logs.String(), "forget down") {
		t.Fatalf("logs = %s", logs.String())
	}
	if _, err := svc.GetBusinessById(t.Context(), "7"); err != nil {
		t.Fatalf("reread: %v", err)
	}
	if calls != 1 {
		t.Fatalf("catalog calls = %d, want 1", calls)
	}
}

func TestInsertDoesNotForgetDetail(t *testing.T) {
	row := domain.BusinessResponse{ID: "7", Name: "Cafe Central"}
	calls := 0
	svc, mini := newSearchWithRedis(t, &fakeIndex{}, detailRepo(&calls, row, nil))
	svc.postgresDatabaseCommons = postgres.MockDatabaseCommons{}
	if _, err := svc.GetBusinessById(t.Context(), "7"); err != nil {
		t.Fatalf("prime: %v", err)
	}
	if _, err := svc.InsertBusiness(t.Context(), domain.BusinessDTO{Name: "New"}); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := mini.Get("business:7"); err != nil {
		t.Fatalf("detail key after insert: %v", err)
	}
	if _, err := svc.GetBusinessById(t.Context(), "7"); err != nil {
		t.Fatalf("reread: %v", err)
	}
	if calls != 1 {
		t.Fatalf("catalog calls = %d, want 1", calls)
	}
}

func TestDetailReadErrorUsesCatalog(t *testing.T) {
	row := domain.BusinessResponse{ID: "7", Name: "From Catalog"}
	calls := 0
	svc, _ := newSearchWithRedis(t, &fakeIndex{}, detailRepo(&calls, row, nil))
	svc.cache = &detailGate{inner: svc.cache, failGet: true}
	logs := captureSearchLogs(t)

	got, err := svc.GetBusinessById(t.Context(), "7")
	if err != nil {
		t.Fatalf("GetBusinessById: %v", err)
	}
	if diff := cmp.Diff(row, got); diff != "" {
		t.Fatalf("rows mismatch (-want +got):\n%s", diff)
	}
	if calls != 1 {
		t.Fatalf("catalog calls = %d, want 1", calls)
	}
	if svc.cache == nil {
		t.Fatal("cache field was cleared")
	}
	line := lastDetailLog(t, logs)
	if !strings.Contains(line, "cache_result=bypass") || !strings.Contains(line, "business_id=7") {
		t.Fatalf("log = %s", line)
	}
}

func TestEmptyRedisURLBypassesDetail(t *testing.T) {
	prevRedis := common.GetEnv("REDIS_URL")
	prevSearch := common.GetEnv("ELASTICSEARCH_URL")
	common.SetEnv("REDIS_URL", "")
	common.SetEnv("ELASTICSEARCH_URL", "")
	t.Cleanup(func() {
		common.SetEnv("REDIS_URL", prevRedis)
		common.SetEnv("ELASTICSEARCH_URL", prevSearch)
	})
	row := domain.BusinessResponse{ID: "7", Name: "From Catalog"}
	calls := 0
	svc := NewService()
	svc.businessRepository = detailRepo(&calls, row, nil)
	svc.breaker = search.NewBreaker()
	logs := captureSearchLogs(t)

	got, err := svc.GetBusinessById(t.Context(), "7")
	if err != nil {
		t.Fatalf("GetBusinessById: %v", err)
	}
	if diff := cmp.Diff(row, got); diff != "" {
		t.Fatalf("rows mismatch (-want +got):\n%s", diff)
	}
	line := lastDetailLog(t, logs)
	if !strings.Contains(line, "cache_result=bypass") || !strings.Contains(line, "reason=disabled") || !strings.Contains(line, "business_id=7") {
		t.Fatalf("log = %s", line)
	}
}

func detailRepo(calls *int, row domain.BusinessResponse, err error) postgres.MockBusiness {
	return postgres.MockBusiness{
		GetBusinessByIdFunc: func(ctx context.Context, id string, tx repository.Transaction) (domain.BusinessResponse, error) {
			*calls++
			return row, err
		},
	}
}

func lastDetailLog(t *testing.T, buf interface{ String() string }) string {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], `msg="business detail"`) {
			return lines[i]
		}
	}
	t.Fatalf("no business detail log in %q", buf.String())
	return ""
}

type detailGate struct {
	inner      searchCache
	failGet    bool
	failForget bool
}

func (g *detailGate) GetSearch(ctx context.Context, req domain.SearchBusinessesRequest) ([]domain.BusinessResponse, bool, error) {
	return g.inner.GetSearch(ctx, req)
}

func (g *detailGate) SetSearch(ctx context.Context, req domain.SearchBusinessesRequest, rows []domain.BusinessResponse) error {
	return g.inner.SetSearch(ctx, req, rows)
}

func (g *detailGate) GetDetail(ctx context.Context, id string) (domain.BusinessResponse, bool, error) {
	if g.failGet {
		return domain.BusinessResponse{}, false, errors.New("detail down")
	}
	return g.inner.GetDetail(ctx, id)
}

func (g *detailGate) SetDetail(ctx context.Context, id string, row domain.BusinessResponse) error {
	return g.inner.SetDetail(ctx, id, row)
}

func (g *detailGate) ForgetDetail(ctx context.Context, id string) error {
	if g.failForget {
		return errors.New("forget down")
	}
	return g.inner.ForgetDetail(ctx, id)
}

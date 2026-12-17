package business

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/claudemirbezera/business-bizfinder/internal/cache"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
)

type BusinessService interface {
	GetBusinesses(ctx context.Context, request domain.GetBusinessesRequest) ([]domain.BusinessResponse, error)
	SearchBusinesses(ctx context.Context, request domain.SearchBusinessesRequest) ([]domain.BusinessResponse, error)
	GetBusinessById(ctx context.Context, id string) (domain.BusinessResponse, error)
	InsertBusiness(ctx context.Context, business domain.BusinessDTO) (domain.BusinessResponse, error)
}

// searchIndex is the Elasticsearch read path. A nil client means the catalog
// answers every search (empty ELASTICSEARCH_URL or a client that failed to build).
type searchIndex interface {
	Search(ctx context.Context, req domain.SearchBusinessesRequest) ([]domain.BusinessResponse, error)
}

// searchCache is the Redis cache for search pages and business details.
// A nil cache leaves those reads on the index and the catalog.
type searchCache interface {
	GetSearch(ctx context.Context, req domain.SearchBusinessesRequest) ([]domain.BusinessResponse, bool, error)
	SetSearch(ctx context.Context, req domain.SearchBusinessesRequest, rows []domain.BusinessResponse) error
	GetDetail(ctx context.Context, id string) (domain.BusinessResponse, bool, error)
	SetDetail(ctx context.Context, id string, row domain.BusinessResponse) error
	ForgetDetail(ctx context.Context, id string) error
}

type BusinessServiceImpl struct {
	postgresDatabaseCommons repository.DatabaseCommons
	businessRepository      postgres.BusinessRepository
	searchClient            searchIndex
	breaker                 *search.Breaker
	cache                   searchCache
}

func NewService() *BusinessServiceImpl {
	client, err := search.NewClient()
	if err != nil {
		slog.Error("elasticsearch client setup failed", "err", err)
	}
	var index searchIndex
	if client != nil {
		index = client
	}
	var searchPage searchCache
	cacheClient, cacheErr := cache.NewClient()
	if cacheErr != nil {
		slog.Error("redis cache setup failed", "err", cacheErr)
	} else if cacheClient != nil {
		searchPage = cacheClient
	}
	return &BusinessServiceImpl{
		postgresDatabaseCommons: &postgres.DatabaseCommonsImpl{},
		businessRepository:      postgres.NewBusinessRepository(),
		searchClient:            index,
		breaker:                 search.NewBreaker(),
		cache:                   searchPage,
	}
}

func (b *BusinessServiceImpl) GetBusinesses(ctx context.Context, request domain.GetBusinessesRequest) ([]domain.BusinessResponse, error) {
	page := request.Page
	if page < 1 {
		page = 1
	}

	size := request.Size
	if size < 1 {
		size = postgres.DefaultBusinessPageSize
	}

	sort := request.Sort
	if sort == "" {
		sort = domain.SortByRanking
	}

	defaultQuery := postgres.BusinessQuery{
		Term:     request.Term,
		Category: request.Category,
		City:     request.Location,
		Page:     page,
		Size:     size,
		Sort:     sort,
	}

	businesses, err := b.businessRepository.GetBusinesses(ctx, defaultQuery, nil)
	return businesses, err
}

func (b *BusinessServiceImpl) SearchBusinesses(ctx context.Context, request domain.SearchBusinessesRequest) ([]domain.BusinessResponse, error) {
	page := request.Page
	if page < 1 {
		page = 1
	}
	size := request.Size
	if size < 1 {
		size = postgres.DefaultBusinessPageSize
	}
	request.Page = page
	request.Size = size

	cacheResult := ""
	cacheReason := ""
	if b.cache == nil {
		cacheResult = "bypass"
		cacheReason = "disabled"
	} else {
		cached, hit, err := b.cache.GetSearch(ctx, request)
		if err != nil {
			cacheResult = "bypass"
			cacheReason = "error"
		} else if hit {
			if cached == nil {
				cached = []domain.BusinessResponse{}
			}
			slog.Info("business search", "cache_result", "hit")
			cache.RecordHit()
			return cached, nil
		} else {
			cacheResult = "miss"
			cache.RecordMiss()
		}
	}

	if b.searchClient == nil {
		return b.finishCatalog(ctx, request, "elasticsearch url is empty", cacheResult, cacheReason)
	}

	breaker := b.breaker
	if breaker == nil {
		breaker = search.NewBreaker()
		b.breaker = breaker
	}

	var hits []domain.BusinessResponse
	err := breaker.Do(func() error {
		var searchErr error
		hits, searchErr = b.searchClient.Search(ctx, request)
		return searchErr
	})
	if err != nil {
		return b.finishCatalog(ctx, request, err.Error(), cacheResult, cacheReason)
	}
	if hits == nil {
		hits = []domain.BusinessResponse{}
	}
	if b.cache != nil {
		if setErr := b.cache.SetSearch(ctx, request, hits); setErr != nil {
			slog.Warn("cache store failed", "err", setErr)
		}
	}
	logSearch(search.BackendElasticsearch, searchLogReason("ok", cacheResult, cacheReason), cacheResult)
	search.RecordBackend(search.BackendElasticsearch)
	return hits, nil
}

func (b *BusinessServiceImpl) finishCatalog(ctx context.Context, request domain.SearchBusinessesRequest, reason, cacheResult, cacheReason string) ([]domain.BusinessResponse, error) {
	rows, err := b.searchCatalog(ctx, request)
	if err != nil {
		slog.Error("business search failed", "reason", reason, "err", err)
		return nil, err
	}
	logSearch(search.BackendCatalog, searchLogReason(reason, cacheResult, cacheReason), cacheResult)
	return rows, nil
}

// searchLogReason keeps the search-path reason, except a bypass replaces it
// with why the cache was skipped. A store failure does not change cacheResult.
func searchLogReason(searchReason, cacheResult, cacheReason string) string {
	if cacheResult == "bypass" {
		return cacheReason
	}
	return searchReason
}

func logSearch(backend, reason, cacheResult string) {
	if cacheResult == "" {
		slog.Info("business search", "search_backend", backend, "reason", reason)
		return
	}
	slog.Info("business search", "cache_result", cacheResult, "search_backend", backend, "reason", reason)
}

func (b *BusinessServiceImpl) searchCatalog(ctx context.Context, request domain.SearchBusinessesRequest) ([]domain.BusinessResponse, error) {
	rows, err := b.GetBusinesses(ctx, domain.GetBusinessesRequest{
		Term:     request.Term,
		Category: request.Category,
		Location: request.Location,
		Page:     request.Page,
		Size:     request.Size,
		Sort:     domain.SortByRanking,
	})
	if err != nil {
		return nil, fmt.Errorf("search index and catalog failed: %w", err)
	}
	if rows == nil {
		rows = []domain.BusinessResponse{}
	}
	search.RecordBackend(search.BackendCatalog)
	return rows, nil
}

func (b *BusinessServiceImpl) GetBusinessById(ctx context.Context, id string) (domain.BusinessResponse, error) {
	cacheResult := ""
	cacheReason := ""
	if b.cache == nil {
		cacheResult = "bypass"
		cacheReason = "disabled"
	} else {
		cached, hit, err := b.cache.GetDetail(ctx, id)
		if err != nil {
			cacheResult = "bypass"
			cacheReason = "error"
		} else if hit {
			slog.Info("business detail", "cache_result", "hit", "business_id", id)
			cache.RecordHit()
			return cached, nil
		} else {
			cacheResult = "miss"
			cache.RecordMiss()
		}
	}

	business, err := b.businessRepository.GetBusinessById(ctx, id, nil)
	if err != nil {
		logDetail(id, cacheResult, cacheReason)
		return business, err
	}
	if b.cache != nil {
		if setErr := b.cache.SetDetail(ctx, id, business); setErr != nil {
			slog.Warn("cache store failed", "err", setErr)
		}
	}
	logDetail(id, cacheResult, cacheReason)
	return business, nil
}

// ForgetCachedDetail deletes business:{id}. A Redis failure is logged and
// returned as nil so the catalog write that called it can still succeed.
// It is not part of BusinessService and has no HTTP route.
func (b *BusinessServiceImpl) ForgetCachedDetail(ctx context.Context, id string) error {
	if b.cache == nil {
		return nil
	}
	if err := b.cache.ForgetDetail(ctx, id); err != nil {
		slog.Warn("cache forget failed", "err", err, "business_id", id)
	}
	return nil
}

func logDetail(id, cacheResult, cacheReason string) {
	if cacheReason == "" {
		slog.Info("business detail", "cache_result", cacheResult, "business_id", id)
		return
	}
	slog.Info("business detail", "cache_result", cacheResult, "reason", cacheReason, "business_id", id)
}

// InsertBusiness writes one catalog row. It does not delete a stored search page.
func (b *BusinessServiceImpl) InsertBusiness(ctx context.Context, business domain.BusinessDTO) (result domain.BusinessResponse, err error) {
	var tx repository.Transaction
	tx, err = b.postgresDatabaseCommons.BeginTransactionContext(ctx)
	if err != nil {
		return
	}

	result, err = b.businessRepository.InsertBusiness(ctx, business, tx)
	if err != nil {
		errrb := tx.Rollback()
		if errrb != nil {
			return result, errrb
		}
		return
	}
	err = tx.Commit()

	return
}

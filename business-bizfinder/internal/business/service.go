package business

import (
	"context"
	"fmt"
	"log/slog"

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

type BusinessServiceImpl struct {
	postgresDatabaseCommons repository.DatabaseCommons
	businessRepository      postgres.BusinessRepository
	searchClient            searchIndex
	breaker                 *search.Breaker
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
	return &BusinessServiceImpl{
		postgresDatabaseCommons: &postgres.DatabaseCommonsImpl{},
		businessRepository:      postgres.NewBusinessRepository(),
		searchClient:            index,
		breaker:                 search.NewBreaker(),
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

	if b.searchClient == nil {
		return b.finishCatalog(ctx, request, "elasticsearch url is empty")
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
		return b.finishCatalog(ctx, request, err.Error())
	}
	if hits == nil {
		hits = []domain.BusinessResponse{}
	}
	slog.Info("business search", "search_backend", search.BackendElasticsearch, "reason", "ok")
	search.RecordBackend(search.BackendElasticsearch)
	return hits, nil
}

func (b *BusinessServiceImpl) finishCatalog(ctx context.Context, request domain.SearchBusinessesRequest, reason string) ([]domain.BusinessResponse, error) {
	rows, err := b.searchCatalog(ctx, request)
	if err != nil {
		slog.Error("business search failed", "reason", reason, "err", err)
		return nil, err
	}
	slog.Info("business search", "search_backend", search.BackendCatalog, "reason", reason)
	return rows, nil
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
	business, err := b.businessRepository.GetBusinessById(ctx, id, nil)
	return business, err
}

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

package business

import (
	"context"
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

type BusinessServiceImpl struct {
	postgresDatabaseCommons repository.DatabaseCommons
	businessRepository      postgres.BusinessRepository
	searchClient            *search.Client
}

func NewService() *BusinessServiceImpl {
	searchClient, err := search.NewClient()
	if err != nil {
		slog.Error("elasticsearch client setup failed", "err", err)
	}
	return &BusinessServiceImpl{
		postgresDatabaseCommons: &postgres.DatabaseCommonsImpl{},
		businessRepository:      postgres.NewBusinessRepository(),
		searchClient:            searchClient,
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

	hits, err := b.searchClient.Search(ctx, request)
	if err != nil {
		return nil, err
	}
	if hits == nil {
		hits = []domain.BusinessResponse{}
	}
	return hits, nil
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

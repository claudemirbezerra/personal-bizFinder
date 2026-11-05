package business

import (
	"context"

	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
)

type BusinessService interface {
	GetBusinesses(ctx context.Context, request domain.GetBusinessesRequest) ([]domain.BusinessResponse, error)
	GetBusinessById(ctx context.Context, id string) (domain.BusinessResponse, error)
	InsertBusiness(ctx context.Context, business domain.BusinessDTO) (domain.BusinessResponse, error)
}

type BusinessServiceImpl struct {
	postgresDatabaseCommons repository.DatabaseCommons
	businessRepository      postgres.BusinessRepository
}

func NewService() *BusinessServiceImpl {
	return &BusinessServiceImpl{
		postgresDatabaseCommons: &postgres.DatabaseCommonsImpl{},
		businessRepository:      postgres.NewBusinessRepository(),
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

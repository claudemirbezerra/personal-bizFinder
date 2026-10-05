package business

import (
	"context"

	"github.com/claudemirbezera/business-yelp/internal/domain"
	"github.com/claudemirbezera/business-yelp/internal/repository/postgres"
)

type BusinessService interface {
	GetBusinesses(ctx context.Context, request domain.GetBusinessesRequest) ([]domain.Business, error)
	GetBusinessById(ctx context.Context, id string) (domain.Business, error)
}

type BusinessServiceImpl struct {
	businessRepository postgres.BusinessRepository
}

func NewService() *BusinessServiceImpl {
	return &BusinessServiceImpl{
		businessRepository: postgres.NewBusinessRepository(),
	}
}

func (b *BusinessServiceImpl) GetBusinesses(ctx context.Context, request domain.GetBusinessesRequest) ([]domain.Business, error) {
	page := request.Page
	if page < 0 {
		page = 1
	}

	defaultQuery := postgres.BusinessQuery{
		Term:     request.Term,
		Category: request.Category,
		City:     request.Location,
		Page:     page,
		Size:     request.Size,
	}

	businesses, err := b.businessRepository.GetBusinesses(ctx, defaultQuery, nil)
	return businesses, err
}

func (b *BusinessServiceImpl) GetBusinessById(ctx context.Context, id string) (domain.Business, error) {
	business, err := b.businessRepository.GetBusinessById(ctx, id, nil)
	return business, err
}

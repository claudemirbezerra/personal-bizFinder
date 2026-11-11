package postgres

import (
	"context"

	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository"
)

type MockBusiness struct {
	GetBusinessesFunc    func(ctx context.Context, queryParams BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error)
	GetBusinessByIdFunc  func(ctx context.Context, id string, tx repository.Transaction) (domain.BusinessResponse, error)
	InsertBusinessFunc   func(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (domain.BusinessResponse, error)
	ExportBusinessesFunc func(ctx context.Context, page, size int) ([]domain.BusinessCatalogRow, error)
}

func (m MockBusiness) GetBusinesses(ctx context.Context, queryParams BusinessQuery, tx repository.Transaction) (result []domain.BusinessResponse, err error) {
	if m.GetBusinessesFunc == nil {
		return result, nil
	}

	return m.GetBusinessesFunc(ctx, queryParams, tx)
}

func (m MockBusiness) GetBusinessById(ctx context.Context, id string, tx repository.Transaction) (result domain.BusinessResponse, err error) {
	if m.GetBusinessByIdFunc == nil {
		return result, nil
	}

	return m.GetBusinessByIdFunc(ctx, id, tx)
}

func (m MockBusiness) InsertBusiness(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (result domain.BusinessResponse, err error) {
	if m.InsertBusinessFunc == nil {
		return result, nil
	}

	return m.InsertBusinessFunc(ctx, business, tx)
}

func (m MockBusiness) ExportBusinesses(ctx context.Context, page, size int) (result []domain.BusinessCatalogRow, err error) {
	if m.ExportBusinessesFunc == nil {
		return nil, nil
	}
	return m.ExportBusinessesFunc(ctx, page, size)
}

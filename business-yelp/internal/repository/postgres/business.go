package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	"github.com/claudemirbezera/business-yelp/internal/common"
	"github.com/claudemirbezera/business-yelp/internal/domain"
	"github.com/claudemirbezera/business-yelp/internal/repository"
	validation "github.com/go-ozzo/ozzo-validation/v4"

	sq "github.com/Masterminds/squirrel"
)

type BusinessQuery struct {
	Term     string
	Category string
	City     string
	Page     int
	Size     int
}

func (b *BusinessQuery) Validate() error {
	return validation.ValidateStruct(b,
		validation.Field(&b.Term, validation.Required))
}

type BusinessRepository interface {
	GetBusinesses(ctx context.Context, queryParams BusinessQuery, tx repository.Transaction) ([]domain.Business, error)
}

var (
	setupBusinessRepository    sync.Once
	businessRepositoryInstance BusinessRepository
)

type businessRepositoryImpl struct {
	// TODO add redis depois
}

func NewBusinessRepository() BusinessRepository {
	setupBusinessRepository.Do(func() {
		businessRepositoryInstance = &businessRepositoryImpl{}
	})
	return businessRepositoryInstance
}

func (r businessRepositoryImpl) GetBusinesses(ctx context.Context, queryParams BusinessQuery, tx repository.Transaction) (businesses []domain.Business, err error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMiliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	query, values, err := buildQueryGetBusinesses(queryParams)
	if err != nil {
		return nil, err
	}

	var rows *sql.Rows

	if tx != nil {
		rows, err = tx.QueryContext(ctx, query, values...)
	} else {
		rows, err = dbInstanceRead.QueryContext(ctx, query, values...)
	}
	defer rows.Close()

	if err != nil {
		err = fmt.Errorf("get businesses, error: %v", err)
		return
	}

	var avgRating sql.NullFloat64
	var reviewCount sql.NullInt32
	var rankingScore sql.NullFloat64

	for rows.Next() {
		var business domain.Business
		err = rows.Scan(
			&business.ID,
			&business.Name,
			&business.Description,
			&business.Category,
			&business.City,
			&avgRating,
			&reviewCount,
			&rankingScore,
		)
		if err != nil {
			return
		}

		if avgRating.Valid {
			business.AvgRating = avgRating.Float64
		}

		if reviewCount.Valid {
			business.ReviewCount = int(reviewCount.Int32)
		}

		if rankingScore.Valid {
			business.RankingScore = rankingScore.Float64
		}

		businesses = append(businesses, business)
	}
	return
}

func buildQueryGetBusinesses(queryParams BusinessQuery) (string, []interface{}, error) {
	fields := "id, name, description, category, city, avg_rating, review_count, ranking_score"

	queryBuilder := psql.Select(fields).
		From("business.businesses")

	operationDefault := []sq.Eq{}

	// TODO melhorar para contain depois
	if queryParams.Term != "" {
		operationDefault = append(operationDefault, sq.Eq{"name": queryParams.Term})
	}

	// TODO fazer outros filtros depois

	operationsDefault := sq.And{}
	for _, v := range operationDefault {
		operationsDefault = append(operationsDefault, v)
	}

	queryBuilder = queryBuilder.Where(operationsDefault)

	return queryBuilder.ToSql()
}

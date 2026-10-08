package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	sq "github.com/Masterminds/squirrel"
	"github.com/claudemirbezera/business-yelp/internal/common"
	"github.com/claudemirbezera/business-yelp/internal/domain"
	"github.com/claudemirbezera/business-yelp/internal/repository"
	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// businessResponseColumns matches scanBusiness. pgx returns bigint as int64 and
// numeric as text, so the casts keep values in the types database/sql expects.
const businessResponseColumns = "id::text, name, description, category, city, avg_rating::float8, review_count, ranking_score::float8"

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
	GetBusinesses(ctx context.Context, queryParams BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error)
	GetBusinessById(ctx context.Context, id string, tx repository.Transaction) (domain.BusinessResponse, error)
	InsertBusiness(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (domain.BusinessResponse, error)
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

func (r businessRepositoryImpl) GetBusinesses(ctx context.Context, queryParams BusinessQuery, tx repository.Transaction) (businesses []domain.BusinessResponse, err error) {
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
	if err != nil {
		return nil, fmt.Errorf("get businesses, error: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var business domain.BusinessResponse
		business, err = scanBusiness(rows)
		if err != nil {
			return
		}
		businesses = append(businesses, business)
	}
	if err = rows.Err(); err != nil {
		return businesses, fmt.Errorf("get businesses, error: %v", err)
	}
	return
}

func (r businessRepositoryImpl) GetBusinessById(ctx context.Context, id string, tx repository.Transaction) (business domain.BusinessResponse, err error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMiliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	query := "SELECT " + businessResponseColumns + " FROM business.businesses WHERE id = $1::bigint"

	var row *sql.Row
	if tx != nil {
		row = tx.QueryRowContext(ctx, query, id)
	} else {
		row = dbInstanceRead.QueryRowContext(ctx, query, id)
	}

	business, err = scanBusiness(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return business, fmt.Errorf("business with id %s not found", id)
		}
		return business, fmt.Errorf("error scanning business row: %v", err)
	}
	return business, nil
}

func (r businessRepositoryImpl) InsertBusiness(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (businessResponse domain.BusinessResponse, err error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMiliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()
	args := []interface{}{
		business.Name,
		business.Description,
		business.Category,
		business.City,
		business.State,
		business.Country,
		business.Lat,
		business.Lng,
		business.AvgRating,
		business.ReviewCount,
		business.RankingScore,
	}

	insertQuery := `INSERT INTO business.businesses (name, description, category, city, state, country, lat, lng, avg_rating, review_count, ranking_score)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	RETURNING ` + businessResponseColumns

	var row *sql.Row
	if tx != nil {
		row = tx.QueryRowContext(ctx, insertQuery, args...)
	} else {
		row = dbInstanceWrite.QueryRowContext(ctx, insertQuery, args...)
	}
	businessResponse, err = scanBusiness(row)
	if err != nil {
		return businessResponse, fmt.Errorf("error scanning inserted business row: %v", err)
	}
	return businessResponse, nil
}

func buildQueryGetBusinesses(queryParams BusinessQuery) (string, []interface{}, error) {
	fields := businessResponseColumns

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

type scanner interface {
	Scan(dest ...any) error
}

func scanBusiness(s scanner) (domain.BusinessResponse, error) {
	var business domain.BusinessResponse
	var description sql.NullString
	var avgRating sql.NullFloat64
	var reviewCount sql.NullInt32
	var rankingScore sql.NullFloat64

	err := s.Scan(
		&business.ID,
		&business.Name,
		&description,
		&business.Category,
		&business.City,
		&avgRating,
		&reviewCount,
		&rankingScore,
	)
	if err != nil {
		return business, err
	}

	if description.Valid {
		business.Description = description.String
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
	return business, nil
}

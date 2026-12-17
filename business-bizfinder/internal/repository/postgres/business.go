package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	sq "github.com/Masterminds/squirrel"
	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository"
	validation "github.com/go-ozzo/ozzo-validation/v4"
)

// businessResponseColumns matches scanBusiness. pgx returns bigint as int64 and
// numeric as text, so the casts keep values in the types database/sql expects.
const businessResponseColumns = "id::text, name, description, category, city, state, avg_rating::float8, review_count, ranking_score::float8"

// DefaultBusinessPageSize caps a search when the caller omits size, so a list
// request cannot scan the whole table.
const DefaultBusinessPageSize = 10

type BusinessQuery struct {
	Term     string
	Category string
	City     string
	Page     int
	Size     int
	// Sort is domain.SortByRanking or domain.SortByName. Empty means ranking.
	Sort string
}

func (b *BusinessQuery) Validate() error {
	return validation.ValidateStruct(b,
		validation.Field(&b.Term, validation.Required))
}

type BusinessRepository interface {
	GetBusinesses(ctx context.Context, queryParams BusinessQuery, tx repository.Transaction) ([]domain.BusinessResponse, error)
	GetBusinessById(ctx context.Context, id string, tx repository.Transaction) (domain.BusinessResponse, error)
	InsertBusiness(ctx context.Context, business domain.BusinessDTO, tx repository.Transaction) (domain.BusinessResponse, error)
	// ExportBusinesses pages business.businesses by id for the search index.
	// page is 1-based. The row includes country, lat, lng, and timestamps.
	ExportBusinesses(ctx context.Context, page, size int) ([]domain.BusinessCatalogRow, error)
}

var (
	setupBusinessRepository    sync.Once
	businessRepositoryInstance BusinessRepository
)

type businessRepositoryImpl struct{}

func NewBusinessRepository() BusinessRepository {
	setupBusinessRepository.Do(func() {
		businessRepositoryInstance = &businessRepositoryImpl{}
	})
	return businessRepositoryInstance
}

func (r businessRepositoryImpl) GetBusinesses(ctx context.Context, queryParams BusinessQuery, tx repository.Transaction) (businesses []domain.BusinessResponse, err error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	query, values, err := buildQueryGetBusinesses(queryParams)
	if err != nil {
		return nil, err
	}

	var rows *sql.Rows

	if tx != nil {
		rows, err = tx.QueryContext(ctx, query, values...)
	} else {
		var db *sql.DB
		db, err = readDB()
		if err != nil {
			return nil, err
		}
		rows, err = db.QueryContext(ctx, query, values...)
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
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	query := "SELECT " + businessResponseColumns + " FROM business.businesses WHERE id = $1::bigint"

	var row *sql.Row
	if tx != nil {
		row = tx.QueryRowContext(ctx, query, id)
	} else {
		db, dbErr := readDB()
		if dbErr != nil {
			return business, dbErr
		}
		row = db.QueryRowContext(ctx, query, id)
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
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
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
		db, dbErr := writeDB()
		if dbErr != nil {
			return businessResponse, dbErr
		}
		row = db.QueryRowContext(ctx, insertQuery, args...)
	}
	businessResponse, err = scanBusiness(row)
	if err != nil {
		return businessResponse, fmt.Errorf("error scanning inserted business row: %v", err)
	}
	return businessResponse, nil
}

const exportBusinessesSQL = `
SELECT id::text, name, description, category, city, state, country,
       lat::float8, lng::float8,
       avg_rating::float8, review_count, ranking_score::float8,
       created_at, updated_at
FROM business.businesses
ORDER BY id ASC
LIMIT $1 OFFSET $2`

func (r businessRepositoryImpl) ExportBusinesses(ctx context.Context, page, size int) ([]domain.BusinessCatalogRow, error) {
	ctx, cancel := context.WithTimeout(ctx, common.GetEnvDurationMilliseconds("DB_TIMEOUT_MILLIS_POSTGRES"))
	defer cancel()

	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = DefaultBusinessPageSize
	}

	db, err := readDB()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, exportBusinessesSQL, size, (page-1)*size)
	if err != nil {
		return nil, fmt.Errorf("export businesses: %v", err)
	}
	defer rows.Close()

	var out []domain.BusinessCatalogRow
	for rows.Next() {
		row, err := scanCatalogRow(rows)
		if err != nil {
			return nil, fmt.Errorf("export businesses: %v", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("export businesses: %v", err)
	}
	return out, nil
}

func scanCatalogRow(s scanner) (domain.BusinessCatalogRow, error) {
	var row domain.BusinessCatalogRow
	var description sql.NullString
	var lat, lng sql.NullFloat64
	var avgRating sql.NullFloat64
	var reviewCount sql.NullInt32
	var rankingScore sql.NullFloat64

	err := s.Scan(
		&row.ID,
		&row.Name,
		&description,
		&row.Category,
		&row.City,
		&row.State,
		&row.Country,
		&lat,
		&lng,
		&avgRating,
		&reviewCount,
		&rankingScore,
		&row.CreatedAt,
		&row.UpdatedAt,
	)
	if err != nil {
		return row, err
	}
	if description.Valid {
		row.Description = description.String
	}
	if lat.Valid {
		v := lat.Float64
		row.Lat = &v
	}
	if lng.Valid {
		v := lng.Float64
		row.Lng = &v
	}
	if avgRating.Valid {
		row.AvgRating = avgRating.Float64
	}
	if reviewCount.Valid {
		row.ReviewCount = int(reviewCount.Int32)
	}
	if rankingScore.Valid {
		row.RankingScore = rankingScore.Float64
	}
	return row, nil
}

func buildQueryGetBusinesses(queryParams BusinessQuery) (string, []interface{}, error) {
	page, size := normalizeBusinessPage(queryParams)

	queryBuilder := psql.Select(businessResponseColumns).
		From("business.businesses")

	if queryParams.Term != "" {
		queryBuilder = queryBuilder.Where(sq.ILike{"name": likeContains(queryParams.Term)})
	}
	if queryParams.Category != "" {
		queryBuilder = queryBuilder.Where(sq.Eq{"category": queryParams.Category})
	}
	if queryParams.City != "" {
		queryBuilder = queryBuilder.Where(sq.Or{
			sq.Eq{"city": queryParams.City},
			sq.Eq{"state": queryParams.City},
		})
	}

	return queryBuilder.
		OrderBy(businessOrderBy(queryParams.Sort)...).
		Limit(uint64(size)).
		Offset(uint64((page - 1) * size)).
		ToSql()
}

func businessOrderBy(sort string) []string {
	// Qualify columns so ORDER BY does not bind to SELECT id::text (text sort).
	if sort == domain.SortByName {
		return []string{"businesses.name ASC", "businesses.id ASC"}
	}
	return []string{"businesses.ranking_score DESC", "businesses.id ASC"}
}

func normalizeBusinessPage(queryParams BusinessQuery) (page, size int) {
	page = queryParams.Page
	if page < 1 {
		page = 1
	}
	size = queryParams.Size
	if size < 1 {
		size = DefaultBusinessPageSize
	}
	return page, size
}

func likeContains(value string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
	return "%" + escaped + "%"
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
		&business.State,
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

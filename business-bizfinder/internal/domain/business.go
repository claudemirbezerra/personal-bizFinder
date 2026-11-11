package domain

import (
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
)

const (
	// SortByRanking orders by ranking_score DESC, id ASC (API default).
	SortByRanking = "ranking"
	// SortByName orders by name ASC, id ASC.
	SortByName = "name"
)

type GetBusinessesRequest struct {
	Term     string
	Category string
	Location string
	Page     int
	Size     int
	// Sort is ranking | name. Empty means ranking.
	Sort string
}

// SearchBusinessesRequest is the visitor input for GET /businesses/search.
// Term is the trimmed q value (optional): words matched OR across name and
// description on the index; on catalog fallback, a substring of name only.
// Category is optional exact category. Location is optional exact city or
// exact state. Page is integer ≥ 1 (default 1; non-numeric rejected by the
// handler; below 1 becomes 1). Size is integer ≥ 1 (default 10; non-numeric
// rejected by the handler; below 1 becomes 10). sort and term query params
// are not part of this request.
type SearchBusinessesRequest struct {
	Term     string
	Category string
	Location string
	Page     int
	Size     int
}

type BusinessResponse struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Category     string  `json:"category"`
	City         string  `json:"city"`
	State        string  `json:"state"`
	AvgRating    float64 `json:"avg_rating"`
	ReviewCount  int     `json:"review_count"`
	RankingScore float64 `json:"ranking_score"`
}

type BusinessDTO struct {
	Name         string  `json:"name" validate:"required"`
	Description  string  `json:"description"`
	Category     string  `json:"category" validate:"required"`
	City         string  `json:"city" validate:"required"`
	State        string  `json:"state" validate:"required"`
	Country      string  `json:"country" validate:"required"`
	Lat          float64 `json:"lat"`
	Lng          float64 `json:"lng"`
	AvgRating    float64 `json:"avg_rating"`
	ReviewCount  int     `json:"review_count"`
	RankingScore float64 `json:"ranking_score"`
}

// BusinessCatalogRow is one business.businesses row for the search index.
// It includes the columns the strict template stores and the public summary omits.
type BusinessCatalogRow struct {
	ID           string
	Name         string
	Description  string
	Category     string
	City         string
	State        string
	Country      string
	Lat          *float64
	Lng          *float64
	AvgRating    float64
	ReviewCount  int
	RankingScore float64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (b *BusinessDTO) Validate(method string) error {
	return validation.ValidateStruct(b,
		validation.Field(&b.Name, validation.Required),
		validation.Field(&b.Category, validation.Required),
		validation.Field(&b.City, validation.Required),
		validation.Field(&b.State, validation.Required),
		validation.Field(&b.Country, validation.Required),
	)
}

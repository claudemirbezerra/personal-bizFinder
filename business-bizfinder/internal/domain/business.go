package domain

import validation "github.com/go-ozzo/ozzo-validation/v4"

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

func (b *BusinessDTO) Validate(method string) error {
	return validation.ValidateStruct(b,
		validation.Field(&b.Name, validation.Required),
		validation.Field(&b.Category, validation.Required),
		validation.Field(&b.City, validation.Required),
		validation.Field(&b.State, validation.Required),
		validation.Field(&b.Country, validation.Required),
	)
}

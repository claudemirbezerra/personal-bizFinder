package domain

type GetBusinessesRequest struct {
	Term     string
	Category string
	Location string
	Page     int
	Size     int
}

type Business struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Category     string  `json:"category"`
	City         string  `json:"city"`
	AvgRating    float64 `json:"avg_rating"`
	ReviewCount  int     `json:"review_count"`
	RankingScore float64 `json:"ranking_score"`
}

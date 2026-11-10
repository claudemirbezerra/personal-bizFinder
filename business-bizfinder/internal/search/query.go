package search

import (
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
)

// BuildSearchBody builds the Elasticsearch search JSON for the businesses index.
// Term uses multi_match (OR) on name and description. Category is a term filter.
// Location is a should filter on city or state with minimum_should_match 1.
// No criteria yields match_all. Sort is always ranking_score desc, then id asc.
func BuildSearchBody(req domain.SearchBusinessesRequest) map[string]any {
	page := req.Page
	if page < 1 {
		page = 1
	}
	size := req.Size
	if size < 1 {
		size = postgres.DefaultBusinessPageSize
	}
	from := (page - 1) * size

	return map[string]any{
		"query": buildQuery(req),
		"from":  from,
		"size":  size,
		"sort": []any{
			map[string]any{"ranking_score": map[string]any{"order": "desc"}},
			map[string]any{"id": map[string]any{"order": "asc"}},
		},
	}
}

func buildQuery(req domain.SearchBusinessesRequest) map[string]any {
	must := make([]any, 0, 1)
	filter := make([]any, 0, 2)

	if req.Term != "" {
		must = append(must, map[string]any{
			"multi_match": map[string]any{
				"query":  req.Term,
				"fields": []string{"name", "description"},
			},
		})
	}
	if req.Category != "" {
		filter = append(filter, map[string]any{
			"term": map[string]any{"category": req.Category},
		})
	}
	if req.Location != "" {
		filter = append(filter, map[string]any{
			"bool": map[string]any{
				"should": []any{
					map[string]any{"term": map[string]any{"city": req.Location}},
					map[string]any{"term": map[string]any{"state": req.Location}},
				},
				"minimum_should_match": 1,
			},
		})
	}

	if len(must) == 0 && len(filter) == 0 {
		return map[string]any{"match_all": map[string]any{}}
	}

	boolQuery := map[string]any{}
	if len(must) > 0 {
		boolQuery["must"] = must
	}
	if len(filter) > 0 {
		boolQuery["filter"] = filter
	}
	return map[string]any{"bool": boolQuery}
}

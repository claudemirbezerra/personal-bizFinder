// Package ranking computes Bayesian business ranking scores from review aggregates.
package ranking

import "math"

const (
	// PriorWeight (C) damps sparse ratings so one extreme review does not dominate.
	PriorWeight = 10.0
	// FallbackPriorMean is used for m when the catalog has no reviews yet.
	FallbackPriorMean = 3.5
)

// ResolvePriorMean returns the Bayesian prior m: global mean when the catalog
// has at least one review, otherwise FallbackPriorMean.
func ResolvePriorMean(globalMean float64, hasReviews bool) float64 {
	if !hasReviews {
		return FallbackPriorMean
	}
	return globalMean
}

// AvgRating is the raw mean for a business (0 when there are no reviews).
// Persisted scale matches business.businesses.avg_rating numeric(3,2).
func AvgRating(sumRatings float64, reviewCount int) float64 {
	if reviewCount <= 0 {
		return 0
	}
	return roundTo(sumRatings/float64(reviewCount), 2)
}

// RankingScore is the Bayesian score:
//
//	(C*m + sum_ratings) / (C + review_count)
//
// When review_count is 0 this equals m. Persisted scale matches
// business.businesses.ranking_score numeric(10,4).
func RankingScore(sumRatings float64, reviewCount int, m float64) float64 {
	score := (PriorWeight*m + sumRatings) / (PriorWeight + float64(reviewCount))
	return roundTo(score, 4)
}

func roundTo(value float64, places int) float64 {
	pow := math.Pow(10, float64(places))
	return math.Round(value*pow) / pow
}

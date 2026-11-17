//go:build e2e

package review

import (
	"math"
	"net/http"
	"testing"

	"github.com/claudemirbezera/review-bizfinder/internal/ranking"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
)

func TestE2ECreateReviewRefreshesBusinessAggregates(t *testing.T) {
	t.Log("POST 201 refreshes avg_rating, review_count, and ranking_score")
	resetTables(t)
	userID, businessID := seedUserAndBusiness(t)

	status, _, payload := request(t, http.MethodPost, reviewPath(businessID), `{"rating":5,"comment":"Excelente"}`, userIDHeaderValue(userID))
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusCreated, payload)
	}

	avg, count, score := loadBusinessAggregates(t, businessID)
	wantAvg := ranking.AvgRating(5, 1)
	wantScore := ranking.RankingScore(5, 1, 5)
	if count != 1 {
		t.Fatalf("review_count = %d, want 1", count)
	}
	assertFloatNear(t, "avg_rating", avg, wantAvg, 0.01)
	assertFloatNear(t, "ranking_score", score, wantScore, 0.0001)
}

func TestE2EFailedCreateLeavesAggregatesUnchanged(t *testing.T) {
	t.Log("401 / 409 create paths leave business aggregates unchanged")
	resetTables(t)
	userID, businessID := seedUserAndBusiness(t)

	status, _, payload := request(t, http.MethodPost, reviewPath(businessID), `{"rating":4}`, userIDHeaderValue(userID))
	if status != http.StatusCreated {
		t.Fatalf("seed create status = %d, want %d, body = %s", status, http.StatusCreated, payload)
	}
	beforeAvg, beforeCount, beforeScore := loadBusinessAggregates(t, businessID)

	status, header, body := request(t, http.MethodPost, reviewPath(businessID), `{"rating":3}`, "")
	assertError(t, status, header, body, http.StatusUnauthorized, "X-User-Id header is required")
	assertAggregatesUnchanged(t, businessID, beforeAvg, beforeCount, beforeScore)

	status, header, body = request(t, http.MethodPost, reviewPath(businessID), `{"rating":1}`, "1")
	assertError(t, status, header, body, http.StatusUnauthorized, "X-User-Id is invalid")
	assertAggregatesUnchanged(t, businessID, beforeAvg, beforeCount, beforeScore)

	status, header, body = request(t, http.MethodPost, reviewPath(businessID), `{"rating":2}`, userIDHeaderValue(userID))
	assertError(t, status, header, body, http.StatusConflict, postgres.ErrConflict.Error())
	assertAggregatesUnchanged(t, businessID, beforeAvg, beforeCount, beforeScore)
}

func loadBusinessAggregates(t *testing.T, businessID int64) (avg float64, count int, score float64) {
	t.Helper()
	err := pg.DB.QueryRowContext(t.Context(), `
		SELECT avg_rating::float8, review_count, ranking_score::float8
		FROM business.businesses
		WHERE id = $1`, businessID).Scan(&avg, &count, &score)
	if err != nil {
		t.Fatalf("load aggregates: %v", err)
	}
	return avg, count, score
}

func assertAggregatesUnchanged(t *testing.T, businessID int64, wantAvg float64, wantCount int, wantScore float64) {
	t.Helper()
	avg, count, score := loadBusinessAggregates(t, businessID)
	if count != wantCount {
		t.Fatalf("review_count = %d, want %d", count, wantCount)
	}
	assertFloatNear(t, "avg_rating", avg, wantAvg, 0.01)
	assertFloatNear(t, "ranking_score", score, wantScore, 0.0001)
}

func assertFloatNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %v, want %v (±%v)", label, got, want, tol)
	}
}

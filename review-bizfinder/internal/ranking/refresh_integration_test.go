//go:build integration

package ranking_test

import (
	"context"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/claudemirbezera/review-bizfinder/internal/ranking"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/review-bizfinder/internal/testutil"
)

var pg *testutil.Postgres

func TestMain(m *testing.M) {
	code := 1
	defer func() { os.Exit(code) }()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	var err error
	pg, err = testutil.StartPostgres(ctx)
	if pg != nil {
		defer func() {
			termCtx, termCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer termCancel()
			if termErr := pg.Terminate(termCtx); termErr != nil {
				fmt.Fprintf(os.Stderr, "terminate postgres: %v\n", termErr)
			}
		}()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres integration setup: %v\n", err)
		return
	}
	if err := postgres.Setup(); err != nil {
		fmt.Fprintf(os.Stderr, "postgres setup: %v\n", err)
		return
	}

	code = m.Run()
}

func TestRefreshBusinessUpdatesAggregatesInSameTx(t *testing.T) {
	resetTables(t)
	userID, businessID := seedUserAndBusiness(t)
	commons := &postgres.DatabaseCommonsImpl{}
	reviews := postgres.NewReviewRepository()
	svc := ranking.NewService(postgres.NewRankingRepository())

	tx, err := commons.BeginTransactionContext(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	if _, err := reviews.CreateReview(t.Context(), userID, businessID, 5, nil, tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create: %v", err)
	}
	if err := svc.RefreshBusiness(t.Context(), businessID, tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("refresh: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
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

func TestRefreshBusinessFailedPathLeavesAggregatesUnchanged(t *testing.T) {
	resetTables(t)
	userID, businessID := seedUserAndBusiness(t)
	commons := &postgres.DatabaseCommonsImpl{}
	reviews := postgres.NewReviewRepository()
	svc := ranking.NewService(postgres.NewRankingRepository())

	beforeAvg, beforeCount, beforeScore := loadBusinessAggregates(t, businessID)

	tx, err := commons.BeginTransactionContext(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	if _, err := reviews.CreateReview(t.Context(), userID, businessID, 4, nil, tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create: %v", err)
	}
	if err := svc.RefreshBusiness(t.Context(), businessID, tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("refresh: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	avg, count, score := loadBusinessAggregates(t, businessID)
	if count != beforeCount {
		t.Fatalf("review_count = %d, want %d", count, beforeCount)
	}
	assertFloatNear(t, "avg_rating", avg, beforeAvg, 0.01)
	assertFloatNear(t, "ranking_score", score, beforeScore, 0.0001)

	var reviewRows int
	if err := pg.DB.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM review.reviews`).Scan(&reviewRows); err != nil {
		t.Fatalf("count reviews: %v", err)
	}
	if reviewRows != 0 {
		t.Fatalf("reviews persisted after rollback: %d", reviewRows)
	}
}

func TestMultiReviewRefreshMatchesFormula(t *testing.T) {
	resetTables(t)
	users := seedUsers(t, 2)
	businessID := seedBusiness(t)
	commons := &postgres.DatabaseCommonsImpl{}
	reviews := postgres.NewReviewRepository()
	svc := ranking.NewService(postgres.NewRankingRepository())

	runCreateAndRefresh := func(userID, businessID int64, rating int) {
		t.Helper()
		tx, err := commons.BeginTransactionContext(t.Context())
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		if _, err := reviews.CreateReview(t.Context(), userID, businessID, rating, nil, tx); err != nil {
			_ = tx.Rollback()
			t.Fatalf("create: %v", err)
		}
		if err := svc.RefreshBusiness(t.Context(), businessID, tx); err != nil {
			_ = tx.Rollback()
			t.Fatalf("refresh: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}

	runCreateAndRefresh(users[0], businessID, 4)
	runCreateAndRefresh(users[1], businessID, 2)

	avg, count, score := loadBusinessAggregates(t, businessID)
	wantAvg := ranking.AvgRating(6, 2)
	wantScore := ranking.RankingScore(6, 2, 3)
	if count != 2 {
		t.Fatalf("review_count = %d, want 2", count)
	}
	assertFloatNear(t, "avg_rating", avg, wantAvg, 0.01)
	assertFloatNear(t, "ranking_score", score, wantScore, 0.0001)
}

func TestReconcileAllRepairsDrift(t *testing.T) {
	resetTables(t)
	users := seedUsers(t, 2)
	reviewedID := seedBusinessNamed(t, "Has Reviews")
	emptyID := seedBusinessNamed(t, "No Reviews")

	commons := &postgres.DatabaseCommonsImpl{}
	reviews := postgres.NewReviewRepository()
	svc := ranking.NewService(postgres.NewRankingRepository())

	tx, err := commons.BeginTransactionContext(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := reviews.CreateReview(t.Context(), users[0], reviewedID, 5, nil, tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create: %v", err)
	}
	if _, err := reviews.CreateReview(t.Context(), users[1], reviewedID, 3, nil, tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create second: %v", err)
	}
	if err := svc.RefreshBusiness(t.Context(), reviewedID, tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("refresh: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	_, err = pg.DB.ExecContext(t.Context(), `
		UPDATE business.businesses
		SET avg_rating = 0, review_count = 0, ranking_score = 0
		WHERE id IN ($1, $2)`, reviewedID, emptyID)
	if err != nil {
		t.Fatalf("drift: %v", err)
	}

	n, err := svc.ReconcileAll(t.Context())
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n != 2 {
		t.Fatalf("reconciled = %d, want 2", n)
	}

	mean, hasReviews, err := postgres.NewRankingRepository().GlobalMeanRating(t.Context(), nil)
	if err != nil {
		t.Fatalf("global mean: %v", err)
	}
	m := ranking.ResolvePriorMean(mean, hasReviews)

	avg, count, score := loadBusinessAggregates(t, reviewedID)
	assertFloatNear(t, "reviewed avg", avg, ranking.AvgRating(8, 2), 0.01)
	if count != 2 {
		t.Fatalf("reviewed count = %d, want 2", count)
	}
	assertFloatNear(t, "reviewed score", score, ranking.RankingScore(8, 2, m), 0.0001)

	emptyAvg, emptyCount, emptyScore := loadBusinessAggregates(t, emptyID)
	assertFloatNear(t, "empty avg", emptyAvg, 0, 0.01)
	if emptyCount != 0 {
		t.Fatalf("empty count = %d, want 0", emptyCount)
	}
	assertFloatNear(t, "empty score", emptyScore, ranking.RankingScore(0, 0, m), 0.0001)

	// Idempotent: second pass keeps the same values.
	if _, err := svc.ReconcileAll(t.Context()); err != nil {
		t.Fatalf("second reconcile: %v", err)
	}
	avg2, count2, score2 := loadBusinessAggregates(t, reviewedID)
	assertFloatNear(t, "idempotent avg", avg2, avg, 0.01)
	if count2 != count {
		t.Fatalf("idempotent count = %d, want %d", count2, count)
	}
	assertFloatNear(t, "idempotent score", score2, score, 0.0001)
}

func TestBayesianOrderManySolidBeatsSinglePerfect(t *testing.T) {
	// Background mid ratings keep global m low enough that twenty 4★ beat one 5★.
	resetTables(t)
	const (
		backgroundCount = 40
		solidCount      = 20
	)
	users := seedUsers(t, backgroundCount+solidCount+1)
	fillerID := seedBusinessNamed(t, "Filler Average")
	solidID := seedBusinessNamed(t, "Solid Many")
	perfectID := seedBusinessNamed(t, "Single Perfect")

	commons := &postgres.DatabaseCommonsImpl{}
	reviews := postgres.NewReviewRepository()
	svc := ranking.NewService(postgres.NewRankingRepository())

	createAndRefresh := func(userID, businessID int64, rating int) {
		t.Helper()
		tx, err := commons.BeginTransactionContext(t.Context())
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		if _, err := reviews.CreateReview(t.Context(), userID, businessID, rating, nil, tx); err != nil {
			_ = tx.Rollback()
			t.Fatalf("create: %v", err)
		}
		if err := svc.RefreshBusiness(t.Context(), businessID, tx); err != nil {
			_ = tx.Rollback()
			t.Fatalf("refresh: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}

	for i := 0; i < backgroundCount; i++ {
		createAndRefresh(users[i], fillerID, 3)
	}
	for i := 0; i < solidCount; i++ {
		createAndRefresh(users[backgroundCount+i], solidID, 4)
	}
	createAndRefresh(users[backgroundCount+solidCount], perfectID, 5)

	// Recompute both targets with the final global prior (same as list consumers).
	for _, businessID := range []int64{solidID, perfectID} {
		tx, err := commons.BeginTransactionContext(t.Context())
		if err != nil {
			t.Fatalf("begin refresh: %v", err)
		}
		if err := svc.RefreshBusiness(t.Context(), businessID, tx); err != nil {
			_ = tx.Rollback()
			t.Fatalf("refresh %d: %v", businessID, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit refresh: %v", err)
		}
	}

	_, _, solidScore := loadBusinessAggregates(t, solidID)
	_, _, perfectScore := loadBusinessAggregates(t, perfectID)

	mean, hasReviews, err := postgres.NewRankingRepository().GlobalMeanRating(t.Context(), nil)
	if err != nil {
		t.Fatalf("global mean: %v", err)
	}
	m := ranking.ResolvePriorMean(mean, hasReviews)
	wantSolid := ranking.RankingScore(float64(solidCount*4), solidCount, m)
	wantPerfect := ranking.RankingScore(5, 1, m)
	assertFloatNear(t, "solid ranking_score", solidScore, wantSolid, 0.0001)
	assertFloatNear(t, "perfect ranking_score", perfectScore, wantPerfect, 0.0001)
	if solidScore <= perfectScore {
		t.Fatalf("solid score %v should outrank single perfect %v (m=%v)", solidScore, perfectScore, m)
	}
}

func resetTables(t *testing.T) {
	t.Helper()
	if err := pg.Truncate(t.Context()); err != nil {
		t.Fatalf("reset tables: %v", err)
	}
}

func seedUserAndBusiness(t *testing.T) (userID, businessID int64) {
	t.Helper()
	users := seedUsers(t, 1)
	return users[0], seedBusiness(t)
}

func seedUsers(t *testing.T, n int) []int64 {
	t.Helper()
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		var id int64
		err := pg.DB.QueryRowContext(t.Context(), `
			INSERT INTO auth.users (email, password_hash)
			VALUES ($1, 'hash')
			RETURNING id`, fmt.Sprintf("ranking-reviewer%d@example.com", i)).Scan(&id)
		if err != nil {
			t.Fatalf("insert user %d: %v", i, err)
		}
		ids = append(ids, id)
	}
	return ids
}

func seedBusiness(t *testing.T) int64 {
	t.Helper()
	return seedBusinessNamed(t, "Ranking Cafe")
}

func seedBusinessNamed(t *testing.T, name string) int64 {
	t.Helper()
	var id int64
	err := pg.DB.QueryRowContext(t.Context(), `
		INSERT INTO business.businesses (name, category, city, state, country)
		VALUES ($1, 'cafe', 'Sao Paulo', 'SP', 'BR')
		RETURNING id`, name).Scan(&id)
	if err != nil {
		t.Fatalf("insert business %q: %v", name, err)
	}
	return id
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

func assertFloatNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %v, want %v (±%v)", label, got, want, tol)
	}
}

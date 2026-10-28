//go:build e2e

package review

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/claudemirbezera/review-bizfinder/internal/common"
	"github.com/claudemirbezera/review-bizfinder/internal/domain"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/review-bizfinder/internal/testutil"
	"github.com/gofiber/fiber/v2"
	"github.com/google/go-cmp/cmp"
)

// End-to-end tests send HTTP requests through the review handlers, the real
// service, and Postgres. They are behind the e2e build tag so `go test ./...`
// stays a unit-test run and does not need Docker.
//
//	go test -tags=e2e ./internal/review/ -run TestE2E -count=1

var (
	pg  *testutil.Postgres
	app *fiber.App
)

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
		fmt.Fprintf(os.Stderr, "postgres e2e setup: %v\n", err)
		return
	}

	if err := postgres.Setup(); err != nil {
		fmt.Fprintf(os.Stderr, "postgres setup: %v\n", err)
		return
	}
	app = newReviewApp()

	code = m.Run()
}

func TestE2ECreateReviewSuccess(t *testing.T) {
	t.Log("POST with X-User-Id creates a review and returns 201")
	resetTables(t)
	userID, businessID := seedUserAndBusiness(t)

	body := `{"rating":4,"comment":"Bom atendimento"}`
	status, header, payload := request(t, http.MethodPost, reviewPath(businessID), body, userIDHeaderValue(userID))
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusCreated, payload)
	}

	got := decodeReview(t, header, payload)
	if got.UserID != strconv.FormatInt(userID, 10) || got.BusinessID != strconv.FormatInt(businessID, 10) {
		t.Fatalf("ids = %+v, want user %d business %d", got, userID, businessID)
	}
	if got.Rating != 4 || got.Comment == nil || *got.Comment != "Bom atendimento" {
		t.Fatalf("payload = %+v", got)
	}
}

func TestE2ECreateReviewMissingUserID(t *testing.T) {
	t.Log("Missing X-User-Id returns 401 and does not insert")
	resetTables(t)
	_, businessID := seedUserAndBusiness(t)

	status, header, body := request(t, http.MethodPost, reviewPath(businessID), `{"rating":4}`, "")
	assertError(t, status, header, body, http.StatusUnauthorized, "X-User-Id header is required")
	assertReviewCount(t, 0)
}

func TestE2ECreateReviewInvalidUserID(t *testing.T) {
	t.Log("Invalid X-User-Id returns 401")
	resetTables(t)
	_, businessID := seedUserAndBusiness(t)

	tests := []struct {
		name   string
		header string
	}{
		{name: "non numeric", header: "abc"},
		{name: "zero", header: "0"},
		{name: "negative", header: "-1"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, header, body := request(t, http.MethodPost, reviewPath(businessID), `{"rating":4}`, test.header)
			assertError(t, status, header, body, http.StatusUnauthorized, "X-User-Id is invalid")
		})
	}
	assertReviewCount(t, 0)
}

func TestE2ECreateReviewDuplicateConflict(t *testing.T) {
	t.Log("A second review for the same author and business returns 409")
	resetTables(t)
	userID, businessID := seedUserAndBusiness(t)

	first := postReview(t, userID, businessID, `{"rating":5}`)
	if first.ID == "" {
		t.Fatal("first create returned empty id")
	}

	status, header, body := request(t, http.MethodPost, reviewPath(businessID), `{"rating":3}`, userIDHeaderValue(userID))
	assertError(t, status, header, body, http.StatusConflict, postgres.ErrConflict.Error())
	assertReviewCount(t, 1)
}

func TestE2ECreateReviewRatingOutOfRange(t *testing.T) {
	t.Log("Rating outside 1-5 returns 400")
	resetTables(t)
	userID, businessID := seedUserAndBusiness(t)

	status, header, body := request(t, http.MethodPost, reviewPath(businessID), `{"rating":6}`, userIDHeaderValue(userID))
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusBadRequest, body)
	}
	assertJSONContentType(t, header)
	var got common.DefaultResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if !strings.Contains(got.Message, "rating") {
		t.Fatalf("message = %q, want it to mention rating", got.Message)
	}
	assertReviewCount(t, 0)
}

func TestE2ECreateReviewMissingBusiness(t *testing.T) {
	t.Log("Unknown business id returns 404")
	resetTables(t)
	userID, _ := seedUserAndBusiness(t)

	status, header, body := request(t, http.MethodPost, reviewPath(999999), `{"rating":4}`, userIDHeaderValue(userID))
	assertNotFound(t, status, header, body)
	assertReviewCount(t, 0)
}

func TestE2ECreateReviewIgnoresBodyUserID(t *testing.T) {
	t.Log("user_id in the JSON body is ignored; author comes from the header")
	resetTables(t)
	userID, businessID := seedUserAndBusiness(t)

	body := `{"rating":4,"user_id":999,"comment":"ok"}`
	got := postReview(t, userID, businessID, body)
	if got.UserID != strconv.FormatInt(userID, 10) {
		t.Fatalf("user_id = %s, want %d from header", got.UserID, userID)
	}
}

func newReviewApp() *fiber.App {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Post(PostReviewHandlerPath, PostReview)
	return app
}

func resetTables(t *testing.T) {
	t.Helper()
	if err := pg.Truncate(t.Context()); err != nil {
		t.Fatalf("reset tables: %v", err)
	}
}

func seedUserAndBusiness(t *testing.T) (userID, businessID int64) {
	t.Helper()
	err := pg.DB.QueryRowContext(t.Context(), `
		INSERT INTO auth.users (email, password_hash)
		VALUES ('reviewer@example.com', 'hash')
		RETURNING id`).Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	err = pg.DB.QueryRowContext(t.Context(), `
		INSERT INTO business.businesses (name, category, city, state, country)
		VALUES ('Cafe do Porto', 'cafe', 'Sao Paulo', 'SP', 'BR')
		RETURNING id`).Scan(&businessID)
	if err != nil {
		t.Fatalf("insert business: %v", err)
	}
	return userID, businessID
}

func postReview(t *testing.T, userID, businessID int64, body string) domain.ReviewResponse {
	t.Helper()
	status, header, payload := request(t, http.MethodPost, reviewPath(businessID), body, userIDHeaderValue(userID))
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusCreated, payload)
	}
	return decodeReview(t, header, payload)
}

func request(t *testing.T, method, path, body, userID string) (int, http.Header, []byte) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID != "" {
		req.Header.Set(userIDHeader, userID)
	}

	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, resp.Header, payload
}

func decodeReview(t *testing.T, header http.Header, body []byte) domain.ReviewResponse {
	t.Helper()
	assertJSONContentType(t, header)

	var got domain.ReviewResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode review: %v\nbody = %s", err, body)
	}
	if got.ID == "" {
		t.Fatal("review id is empty")
	}
	return got
}

func assertError(t *testing.T, status int, header http.Header, body []byte, wantStatus int, wantMessage string) {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("status = %d, want %d, body = %s", status, wantStatus, body)
	}
	assertJSONContentType(t, header)

	var got common.DefaultResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode error body: %v\nbody = %s", err, body)
	}
	want := common.DefaultResponse{Message: wantMessage}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("error body mismatch (-want +got):\n%s", diff)
	}
}

func assertNotFound(t *testing.T, status int, header http.Header, body []byte) {
	t.Helper()
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusNotFound, body)
	}
	if len(bytes.TrimSpace(body)) != 0 {
		t.Fatalf("body = %q, want empty", body)
	}
	if got := header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func assertJSONContentType(t *testing.T, header http.Header) {
	t.Helper()
	if got := header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
}

func assertReviewCount(t *testing.T, want int) {
	t.Helper()
	var count int
	err := pg.DB.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM review.reviews`).Scan(&count)
	if err != nil {
		t.Fatalf("count reviews: %v", err)
	}
	if count != want {
		t.Fatalf("review count = %d, want %d", count, want)
	}
}

func reviewPath(businessID int64) string {
	return "/businesses/" + strconv.FormatInt(businessID, 10) + "/reviews"
}

func userIDHeaderValue(userID int64) string {
	return strconv.FormatInt(userID, 10)
}

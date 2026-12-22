//go:build e2e

package business

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/testutil"
	"github.com/gofiber/fiber/v2"
	"github.com/google/go-cmp/cmp"
)

// End-to-end tests send HTTP requests through the business handlers, the real
// service, and Postgres. They are behind the e2e build tag so `go test ./...`
// stays a unit-test run and does not need Docker.
//
//	go test -tags=e2e ./internal/business/ -run TestE2E -count=1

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
	defer func() {
		if es == nil {
			return
		}
		termCtx, termCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer termCancel()
		if termErr := es.Terminate(termCtx); termErr != nil {
			fmt.Fprintf(os.Stderr, "terminate elasticsearch: %v\n", termErr)
		}
	}()
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres e2e setup: %v\n", err)
		return
	}

	// Handlers call the service created in init. That service reads the pools
	// postgres.Setup opens, so the container has to be ready before any request.
	if err := postgres.Setup(); err != nil {
		fmt.Fprintf(os.Stderr, "postgres setup: %v\n", err)
		return
	}
	app = newBusinessApp()

	code = m.Run()
}

func TestE2EPostAndGetBusinessByID(t *testing.T) {
	t.Log("Create a business over HTTP and read the same record back by id")
	resetTables(t)

	dto := sampleBusinessDTO("Padaria Estrela")
	created := postBusiness(t, dto)
	if created.ID == "" {
		t.Fatal("created business has an empty id")
	}
	assertBusiness(t, responseFromDTO(created.ID, dto), created)

	got := getBusinessByID(t, created.ID)
	assertBusiness(t, created, got)
}

func TestE2EGetBusinessByIDNotFound(t *testing.T) {
	t.Log("A missing numeric id returns 404 with an empty body")
	resetTables(t)

	status, header, body := request(t, http.MethodGet, businessByIDPath("999999"), "")
	assertNotFound(t, status, header, body)
}

func TestE2EGetBusinessByIDNonNumeric(t *testing.T) {
	t.Log("A non-numeric id reaches Postgres and comes back as an internal error")
	resetTables(t)

	status, header, body := request(t, http.MethodGet, businessByIDPath("not-a-number"), "")
	assertErrorContains(t, status, header, body, http.StatusInternalServerError, "error scanning business row")
}

func TestE2EGetBusinessesEmpty(t *testing.T) {
	t.Log("Listing businesses when the table is empty returns 404")
	resetTables(t)

	status, header, body := request(t, http.MethodGet, GetBusinessesHandlerPath, "")
	assertNotFound(t, status, header, body)
}

func TestE2EGetBusinessesFiltersByTerm(t *testing.T) {
	t.Log("The term query parameter filters the list that was stored through POST")
	resetTables(t)

	padariaDTO := sampleBusinessDTO("Padaria Estrela")
	cafeDTO := sampleBusinessDTO("Cafe do Porto")
	cafeDTO.Category = "cafe"

	padaria := postBusiness(t, padariaDTO)
	cafe := postBusiness(t, cafeDTO)

	byName := url.Values{}
	byName.Set("term", "estrela")
	got := getBusinesses(t, byName)
	assertBusiness(t, []domain.BusinessResponse{padaria}, got)

	withPage := url.Values{}
	withPage.Set("term", padariaDTO.Name)
	withPage.Set("page", "1")
	withPage.Set("size", "10")
	got = getBusinesses(t, withPage)
	assertBusiness(t, []domain.BusinessResponse{padaria}, got)

	byCategory := url.Values{}
	byCategory.Set("category", "cafe")
	got = getBusinesses(t, byCategory)
	assertBusiness(t, []domain.BusinessResponse{cafe}, got)

	all := sortedByName(getBusinesses(t, nil))
	want := sortedByName([]domain.BusinessResponse{cafe, padaria})
	assertBusiness(t, want, all)

	missing := url.Values{}
	missing.Set("term", "missing")
	status, header, body := request(t, http.MethodGet, GetBusinessesHandlerPath+"?"+missing.Encode(), "")
	assertNotFound(t, status, header, body)
}

func TestE2EGetBusinessesFiltersByLocation(t *testing.T) {
	t.Log("location matches city or state exactly, and q filters the name")
	resetTables(t)

	saoPaulo := sampleBusinessDTO("Padaria Estrela")
	porto := sampleBusinessDTO("Cafe do Porto")
	porto.City = "Porto"
	porto.State = "PT"
	porto.Category = "cafe"

	createdSaoPaulo := postBusiness(t, saoPaulo)
	createdPorto := postBusiness(t, porto)

	byCity := url.Values{}
	byCity.Set("location", "Sao Paulo")
	got := getBusinesses(t, byCity)
	assertBusiness(t, []domain.BusinessResponse{createdSaoPaulo}, got)

	byState := url.Values{}
	byState.Set("location", "SP")
	got = getBusinesses(t, byState)
	assertBusiness(t, []domain.BusinessResponse{createdSaoPaulo}, got)

	byQuery := url.Values{}
	byQuery.Set("q", "estrela")
	got = getBusinesses(t, byQuery)
	assertBusiness(t, []domain.BusinessResponse{createdSaoPaulo}, got)

	partial := url.Values{}
	partial.Set("location", "paulo")
	status, header, body := request(t, http.MethodGet, GetBusinessesHandlerPath+"?"+partial.Encode(), "")
	assertNotFound(t, status, header, body)

	combined := url.Values{}
	combined.Set("term", "cafe")
	combined.Set("category", "cafe")
	combined.Set("location", "Porto")
	got = getBusinesses(t, combined)
	assertBusiness(t, []domain.BusinessResponse{createdPorto}, got)
}

func TestE2EGetBusinessesDefaultsSizeToTen(t *testing.T) {
	t.Log("Omitting size returns at most 10 businesses, and page walks the rest")
	resetTables(t)

	const total = 12
	for i := 1; i <= total; i++ {
		postBusiness(t, sampleBusinessDTO(fmt.Sprintf("Business %02d", i)))
	}

	firstPage := getBusinesses(t, nil)
	if len(firstPage) != 10 {
		t.Fatalf("len = %d, want 10", len(firstPage))
	}
	if firstPage[0].Name != "Business 01" || firstPage[9].Name != "Business 10" {
		t.Fatalf("first page = %s .. %s", firstPage[0].Name, firstPage[9].Name)
	}

	second := url.Values{}
	second.Set("page", "2")
	second.Set("size", "10")
	secondPage := getBusinesses(t, second)
	if len(secondPage) != 2 || secondPage[0].Name != "Business 11" || secondPage[1].Name != "Business 12" {
		t.Fatalf("second page = %+v", secondPage)
	}
}

func TestE2EPostBusinessRejectsInvalidBody(t *testing.T) {
	tests := []struct {
		about string
		name  string
		body  string
	}{
		{
			about: "Malformed JSON is rejected before the database",
			name:  "Malformed JSON",
			body:  "{",
		},
		{
			about: "An empty object fails domain validation",
			name:  "Missing fields",
			body:  "{}",
		},
		{
			about: "A body with only the name fails domain validation",
			name:  "Incomplete body",
			body:  `{"name":"Padaria Estrela"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.about)
			resetTables(t)

			wantMessage := "Invalid request body"
			var dto domain.BusinessDTO
			if err := json.Unmarshal([]byte(test.body), &dto); err == nil {
				verr := dto.Validate(http.MethodPost)
				if verr == nil {
					t.Fatal("fixture should fail validation")
				}
				wantMessage = verr.Error()
			}

			status, header, body := request(t, http.MethodPost, PostBusinessHandlerPath, test.body)
			assertError(t, status, header, body, http.StatusBadRequest, wantMessage)

			status, header, body = request(t, http.MethodGet, GetBusinessesHandlerPath, "")
			assertNotFound(t, status, header, body)
		})
	}
}

func TestE2EGetBusinessesRejectsInvalidPagination(t *testing.T) {
	tests := []struct {
		about           string
		name            string
		query           string
		expectedMessage string
	}{
		{
			about:           "A non-integer page is rejected",
			name:            "Invalid page",
			query:           "page=abc",
			expectedMessage: "abc is not a valid integer for page",
		},
		{
			about:           "A non-integer size is rejected",
			name:            "Invalid size",
			query:           "size=nope",
			expectedMessage: "nope is not a valid integer for size",
		},
		{
			about:           "An unknown sort value is rejected",
			name:            "Invalid sort",
			query:           "sort=popularity",
			expectedMessage: "popularity is not a valid sort",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.about)
			resetTables(t)

			status, header, body := request(t, http.MethodGet, GetBusinessesHandlerPath+"?"+test.query, "")
			assertError(t, status, header, body, http.StatusBadRequest, test.expectedMessage)
		})
	}
}

func TestE2EGetBusinessesOrdersByRanking(t *testing.T) {
	t.Log("Default and sort=ranking return descending ranking_score with id ASC ties")
	resetTables(t)

	scores := []float64{2.0, 8.0, 5.0, 9.0, 1.0}
	for i, score := range scores {
		dto := sampleBusinessDTO(fmt.Sprintf("Ranked %d", i))
		dto.RankingScore = score
		postBusiness(t, dto)
	}

	assertRankingOrder := func(t *testing.T, got []domain.BusinessResponse) {
		t.Helper()
		if len(got) != len(scores) {
			t.Fatalf("len = %d, want %d", len(got), len(scores))
		}
		for i := 0; i+1 < len(got); i++ {
			if got[i].RankingScore < got[i+1].RankingScore {
				t.Fatalf("out of order at %d: %v then %v", i, got[i].RankingScore, got[i+1].RankingScore)
			}
		}
	}

	assertRankingOrder(t, getBusinesses(t, nil))

	byRanking := url.Values{}
	byRanking.Set("sort", domain.SortByRanking)
	byRanking.Set("size", "20")
	assertRankingOrder(t, getBusinesses(t, byRanking))

	byName := url.Values{}
	byName.Set("sort", domain.SortByName)
	byName.Set("size", "20")
	named := getBusinesses(t, byName)
	for i := 0; i+1 < len(named); i++ {
		if named[i].Name > named[i+1].Name {
			t.Fatalf("name order broken at %d: %q then %q", i, named[i].Name, named[i+1].Name)
		}
	}
}

func newBusinessApp() *fiber.App {
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Use(common.RequireUserIDOnWrites)
	app.Get(GetBusinessesHandlerPath, GetBusinesses)
	app.Get(SearchBusinessesHandlerPath, SearchBusinesses)
	app.Get(GetBusinessByIdHandlerPath, GetBusinessById)
	app.Post(PostBusinessHandlerPath, PostBusiness)
	return app
}

func resetTables(t *testing.T) {
	t.Helper()
	if err := pg.Truncate(t.Context()); err != nil {
		t.Fatalf("reset tables: %v", err)
	}
}

func postBusiness(t *testing.T, dto domain.BusinessDTO) domain.BusinessResponse {
	t.Helper()
	payload, err := json.Marshal(dto)
	if err != nil {
		t.Fatalf("marshal business: %v", err)
	}

	status, header, body := request(t, http.MethodPost, PostBusinessHandlerPath, string(payload))
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusCreated, body)
	}
	return decodeBusiness(t, header, body)
}

func getBusinessByID(t *testing.T, id string) domain.BusinessResponse {
	t.Helper()
	status, header, body := request(t, http.MethodGet, businessByIDPath(id), "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusOK, body)
	}
	return decodeBusiness(t, header, body)
}

func getBusinesses(t *testing.T, query url.Values) []domain.BusinessResponse {
	t.Helper()
	path := GetBusinessesHandlerPath
	if len(query) > 0 {
		path += "?" + query.Encode()
	}

	status, header, body := request(t, http.MethodGet, path, "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusOK, body)
	}
	assertJSONContentType(t, header)

	var raw []map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("decode business list: %v\nbody = %s", err, body)
	}
	for i, item := range raw {
		assertBusinessKeys(t, item, fmt.Sprintf("item %d", i))
	}

	var got []domain.BusinessResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode business list: %v\nbody = %s", err, body)
	}
	return got
}

func decodeBusiness(t *testing.T, header http.Header, body []byte) domain.BusinessResponse {
	t.Helper()
	assertJSONContentType(t, header)

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("decode business: %v\nbody = %s", err, body)
	}
	assertBusinessKeys(t, raw, "business")

	var got domain.BusinessResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode business: %v\nbody = %s", err, body)
	}
	return got
}

// testUserID is the realm subject UUID the gateway would set on a write.
const testUserID = "3f2b8c1e-5d4a-4b6f-9a7e-1c2d3e4f5a6b"

// request sends a call with a valid X-User-Id on POST, as the gateway does.
func request(t *testing.T, method, path, body string) (int, http.Header, []byte) {
	t.Helper()
	userID := ""
	if method == http.MethodPost {
		userID = testUserID
	}
	return requestAs(t, method, path, body, userID)
}

// requestAs sends a call with the given X-User-Id; an empty value sends none.
func requestAs(t *testing.T, method, path, body, userID string) (int, http.Header, []byte) {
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
		req.Header.Set("X-User-Id", userID)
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

func assertErrorContains(t *testing.T, status int, header http.Header, body []byte, wantStatus int, fragment string) {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("status = %d, want %d, body = %s", status, wantStatus, body)
	}
	assertJSONContentType(t, header)

	var got common.DefaultResponse
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode error body: %v\nbody = %s", err, body)
	}
	if !strings.Contains(got.Message, fragment) {
		t.Fatalf("message = %q, want it to contain %q", got.Message, fragment)
	}
	if got.Code != "" {
		t.Fatalf("code = %q, want empty", got.Code)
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

func assertBusinessKeys(t *testing.T, raw map[string]any, what string) {
	t.Helper()
	got := make([]string, 0, len(raw))
	for key := range raw {
		got = append(got, key)
	}
	sort.Strings(got)
	want := []string{"avg_rating", "category", "city", "description", "id", "name", "ranking_score", "review_count", "state"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("%s json fields mismatch (-want +got):\n%s", what, diff)
	}
}

func assertBusiness[T any](t *testing.T, want, got T) {
	t.Helper()
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("business mismatch (-want +got):\n%s", diff)
	}
}

func businessByIDPath(id string) string {
	return "/businesses/" + url.PathEscape(id)
}

func sampleBusinessDTO(name string) domain.BusinessDTO {
	return domain.BusinessDTO{
		Name:         name,
		Description:  "Pão e café da manhã",
		Category:     "bakery",
		City:         "Sao Paulo",
		State:        "SP",
		Country:      "BR",
		Lat:          -23.5505,
		Lng:          -46.6333,
		AvgRating:    4.5,
		ReviewCount:  3,
		RankingScore: 12.25,
	}
}

func responseFromDTO(id string, dto domain.BusinessDTO) domain.BusinessResponse {
	return domain.BusinessResponse{
		ID:           id,
		Name:         dto.Name,
		Description:  dto.Description,
		Category:     dto.Category,
		City:         dto.City,
		State:        dto.State,
		AvgRating:    dto.AvgRating,
		ReviewCount:  dto.ReviewCount,
		RankingScore: dto.RankingScore,
	}
}

func sortedByName(businesses []domain.BusinessResponse) []domain.BusinessResponse {
	out := append([]domain.BusinessResponse(nil), businesses...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func TestE2EPostBusinessRequiresUserID(t *testing.T) {
	t.Log("A business create without X-User-Id is 401 and stores nothing")
	resetTables(t)

	payload, err := json.Marshal(sampleBusinessDTO("Padaria Estrela"))
	if err != nil {
		t.Fatalf("marshal business: %v", err)
	}

	status, header, body := requestAs(t, http.MethodPost, PostBusinessHandlerPath, string(payload), "")
	assertError(t, status, header, body, http.StatusUnauthorized, "X-User-Id header is required")

	status, header, body = requestAs(t, http.MethodPost, PostBusinessHandlerPath, string(payload), "1")
	assertError(t, status, header, body, http.StatusUnauthorized, "X-User-Id is invalid")

	status, header, body = request(t, http.MethodGet, GetBusinessesHandlerPath, "")
	assertNotFound(t, status, header, body)
}

func TestE2EPostBusinessIgnoresBodyAuthor(t *testing.T) {
	t.Log("Extra author fields in the body are ignored; the response has no owner")
	resetTables(t)

	var fields map[string]any
	raw, err := json.Marshal(sampleBusinessDTO("Padaria Estrela"))
	if err != nil {
		t.Fatalf("marshal business: %v", err)
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal business: %v", err)
	}
	fields["user_id"] = "00000000-0000-0000-0000-000000000099"
	fields["owner"] = "someone-else"
	payload, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal business with author: %v", err)
	}

	status, header, body := request(t, http.MethodPost, PostBusinessHandlerPath, string(payload))
	if status != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", status, http.StatusCreated, body)
	}
	// decodeBusiness fails if the response carries any key beyond the public ones.
	decodeBusiness(t, header, body)
}

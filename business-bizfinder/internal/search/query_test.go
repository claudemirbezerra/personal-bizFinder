package search

import (
	"encoding/json"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/google/go-cmp/cmp"
)

func TestBuildSearchBodyMultiMatchOR(t *testing.T) {
	body := BuildSearchBody(domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10})
	query := asMap(t, body["query"])
	boolQuery := asMap(t, query["bool"])
	must := asSlice(t, boolQuery["must"])
	if len(must) != 1 {
		t.Fatalf("must len = %d, want 1", len(must))
	}
	multi := asMap(t, asMap(t, must[0])["multi_match"])
	if multi["query"] != "cafe" {
		t.Fatalf("multi_match.query = %#v, want cafe", multi["query"])
	}
	fields := asStringSlice(t, multi["fields"])
	if diff := cmp.Diff([]string{"name", "description"}, fields); diff != "" {
		t.Fatalf("fields mismatch (-want +got):\n%s", diff)
	}
	// cafe is a whole word query; substring matching of Cafeteria is not expressed here.
	if _, ok := multi["operator"]; ok {
		t.Fatalf("operator = %#v, want default OR (unset)", multi["operator"])
	}
}

func TestBuildSearchBodyCategoryTermFilter(t *testing.T) {
	body := BuildSearchBody(domain.SearchBusinessesRequest{Category: "bakery", Page: 1, Size: 10})
	filters := boolFilters(t, body)
	if len(filters) != 1 {
		t.Fatalf("filter len = %d, want 1", len(filters))
	}
	term := asMap(t, asMap(t, filters[0])["term"])
	if term["category"] != "bakery" {
		t.Fatalf("term.category = %#v, want bakery", term["category"])
	}
}

func TestBuildSearchBodyLocationShouldCityOrState(t *testing.T) {
	body := BuildSearchBody(domain.SearchBusinessesRequest{Location: "Sao Paulo", Page: 1, Size: 10})
	filters := boolFilters(t, body)
	if len(filters) != 1 {
		t.Fatalf("filter len = %d, want 1", len(filters))
	}
	locBool := asMap(t, asMap(t, filters[0])["bool"])
	if locBool["minimum_should_match"] != 1 && locBool["minimum_should_match"] != float64(1) {
		t.Fatalf("minimum_should_match = %#v, want 1", locBool["minimum_should_match"])
	}
	should := asSlice(t, locBool["should"])
	if len(should) != 2 {
		t.Fatalf("should len = %d, want 2", len(should))
	}
	city := asMap(t, asMap(t, should[0])["term"])
	state := asMap(t, asMap(t, should[1])["term"])
	if city["city"] != "Sao Paulo" {
		t.Fatalf("city term = %#v", city)
	}
	if state["state"] != "Sao Paulo" {
		t.Fatalf("state term = %#v", state)
	}
}

func TestBuildSearchBodyMatchAllWhenNoCriteria(t *testing.T) {
	body := BuildSearchBody(domain.SearchBusinessesRequest{Page: 1, Size: 10})
	query := asMap(t, body["query"])
	if _, ok := query["match_all"]; !ok {
		t.Fatalf("query = %#v, want match_all", query)
	}
}

func TestBuildSearchBodySortAndPagination(t *testing.T) {
	body := BuildSearchBody(domain.SearchBusinessesRequest{Page: 2, Size: 5})
	if body["from"] != 5 {
		t.Fatalf("from = %#v, want 5", body["from"])
	}
	if body["size"] != 5 {
		t.Fatalf("size = %#v, want 5", body["size"])
	}
	sort := asSlice(t, body["sort"])
	if len(sort) != 2 {
		t.Fatalf("sort len = %d, want 2", len(sort))
	}
	first := asMap(t, sort[0])
	second := asMap(t, sort[1])
	if asMap(t, first["ranking_score"])["order"] != "desc" {
		t.Fatalf("ranking_score sort = %#v", first)
	}
	if asMap(t, second["id"])["order"] != "asc" {
		t.Fatalf("id sort = %#v", second)
	}
}

func TestBuildSearchBodyDefaultPageSize(t *testing.T) {
	body := BuildSearchBody(domain.SearchBusinessesRequest{})
	if body["from"] != 0 {
		t.Fatalf("from = %#v, want 0", body["from"])
	}
	if body["size"] != 10 {
		t.Fatalf("size = %#v, want 10", body["size"])
	}
}

func TestBuildSearchBodyCombinedCriteria(t *testing.T) {
	body := BuildSearchBody(domain.SearchBusinessesRequest{
		Term:     "espresso",
		Category: "cafe",
		Location: "SP",
		Page:     1,
		Size:     10,
	})
	boolQuery := asMap(t, asMap(t, body["query"])["bool"])
	must := asSlice(t, boolQuery["must"])
	filter := asSlice(t, boolQuery["filter"])
	if len(must) != 1 || len(filter) != 2 {
		t.Fatalf("must=%d filter=%d, want must=1 filter=2", len(must), len(filter))
	}
}

func boolFilters(t *testing.T, body map[string]any) []any {
	t.Helper()
	return asSlice(t, asMap(t, asMap(t, body["query"])["bool"])["filter"])
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("got %T, want map[string]any", v)
	}
	return m
}

func asSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	if !ok {
		t.Fatalf("got %T, want []any", v)
	}
	return s
}

func asStringSlice(t *testing.T, v any) []string {
	t.Helper()
	raw, ok := v.([]string)
	if ok {
		return raw
	}
	items := asSlice(t, v)
	out := make([]string, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("item %d: got %T, want string", i, item)
		}
		out[i] = s
	}
	return out
}

func TestBuildSearchBodyJSONRoundTrip(t *testing.T) {
	body := BuildSearchBody(domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10})
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	query := asMap(t, decoded["query"])
	must := asSlice(t, asMap(t, query["bool"])["must"])
	multi := asMap(t, asMap(t, must[0])["multi_match"])
	if multi["query"] != "cafe" {
		t.Fatalf("round-trip query = %#v", multi["query"])
	}
}

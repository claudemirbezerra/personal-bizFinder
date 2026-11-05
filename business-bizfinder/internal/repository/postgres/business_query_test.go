package postgres

import (
	"strings"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/google/go-cmp/cmp"
)

func TestBuildQueryGetBusinessesFiltersAndPage(t *testing.T) {
	query, args, err := buildQueryGetBusinesses(BusinessQuery{
		Term:     `100%_pad`,
		Category: "bak",
		City:     "paulo",
		Page:     2,
		Size:     5,
	})
	if err != nil {
		t.Fatalf("build query: %v", err)
	}

	wantQuery := "SELECT " + businessResponseColumns + " FROM business.businesses WHERE name ILIKE $1 AND category = $2 AND (city = $3 OR state = $4) ORDER BY businesses.ranking_score DESC, businesses.id ASC LIMIT 5 OFFSET 5"
	if query != wantQuery {
		t.Fatalf("query = %q, want %q", query, wantQuery)
	}

	wantArgs := []interface{}{`%100\%\_pad%`, "bak", "paulo", "paulo"}
	if diff := cmp.Diff(wantArgs, args); diff != "" {
		t.Fatalf("args mismatch (-want +got):\n%s", diff)
	}
}

func TestBuildQueryGetBusinessesDefaultsPageSize(t *testing.T) {
	query, args, err := buildQueryGetBusinesses(BusinessQuery{})
	if err != nil {
		t.Fatalf("build query: %v", err)
	}

	wantQuery := "SELECT " + businessResponseColumns + " FROM business.businesses ORDER BY businesses.ranking_score DESC, businesses.id ASC LIMIT 10 OFFSET 0"
	if query != wantQuery {
		t.Fatalf("query = %q, want %q", query, wantQuery)
	}
	if len(args) != 0 {
		t.Fatalf("args = %#v, want none", args)
	}
}

func TestBuildQueryGetBusinessesSortRanking(t *testing.T) {
	query, _, err := buildQueryGetBusinesses(BusinessQuery{Sort: domain.SortByRanking, Size: 5})
	if err != nil {
		t.Fatalf("build query: %v", err)
	}
	if !strings.Contains(query, "ORDER BY businesses.ranking_score DESC, businesses.id ASC") {
		t.Fatalf("query = %q, want ranking order", query)
	}
}

func TestBuildQueryGetBusinessesSortName(t *testing.T) {
	query, _, err := buildQueryGetBusinesses(BusinessQuery{Sort: domain.SortByName, Size: 5})
	if err != nil {
		t.Fatalf("build query: %v", err)
	}
	want := "ORDER BY businesses.name ASC, businesses.id ASC"
	if !strings.Contains(query, want) {
		t.Fatalf("query = %q, want %q", query, want)
	}
}

func TestBuildQueryGetBusinessesSortTieBreakUsesID(t *testing.T) {
	for _, sort := range []string{"", domain.SortByRanking, domain.SortByName} {
		query, _, err := buildQueryGetBusinesses(BusinessQuery{Sort: sort})
		if err != nil {
			t.Fatalf("sort %q: %v", sort, err)
		}
		if !strings.Contains(query, "businesses.id ASC") {
			t.Fatalf("sort %q query = %q, want id ASC tie-break", sort, query)
		}
	}
}

func TestConnectionStringPrefersDatabaseURL(t *testing.T) {
	previous := common.GetEnv("DATABASE_URL")
	t.Cleanup(func() { common.SetEnv("DATABASE_URL", previous) })

	const url = "postgres://user:pass@db:5432/bizfinder?sslmode=disable"
	common.SetEnv("DATABASE_URL", "  "+url+"  ")

	if got := getWriteConnectionString(); got != url {
		t.Fatalf("write = %q, want %q", got, url)
	}
	if got := getReadConnectionString(); got != url {
		t.Fatalf("read = %q, want %q", got, url)
	}
}

func TestConnectionStringFallsBackToParts(t *testing.T) {
	previous := common.GetEnv("DATABASE_URL")
	t.Cleanup(func() { common.SetEnv("DATABASE_URL", previous) })
	common.SetEnv("DATABASE_URL", " ")

	got := getWriteConnectionString()
	for _, part := range []string{"host=", "user=", "dbname="} {
		if !strings.Contains(got, part) {
			t.Fatalf("connection string = %q, want it to contain %q", got, part)
		}
	}
}

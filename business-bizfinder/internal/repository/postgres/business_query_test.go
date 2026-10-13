package postgres

import (
	"strings"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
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

	wantQuery := "SELECT " + businessResponseColumns + " FROM business.businesses WHERE name ILIKE $1 AND category = $2 AND (city = $3 OR state = $4) ORDER BY name ASC, id ASC LIMIT 5 OFFSET 5"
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

	wantQuery := "SELECT " + businessResponseColumns + " FROM business.businesses ORDER BY name ASC, id ASC LIMIT 10 OFFSET 0"
	if query != wantQuery {
		t.Fatalf("query = %q, want %q", query, wantQuery)
	}
	if len(args) != 0 {
		t.Fatalf("args = %#v, want none", args)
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

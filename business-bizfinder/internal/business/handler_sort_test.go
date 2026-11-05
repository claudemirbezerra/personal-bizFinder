package business

import (
	"testing"

	"github.com/claudemirbezera/business-bizfinder/internal/domain"
)

func TestParseBusinessSort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "omitted defaults to ranking", raw: "", want: domain.SortByRanking},
		{name: "whitespace defaults to ranking", raw: "   ", want: domain.SortByRanking},
		{name: "ranking", raw: "ranking", want: domain.SortByRanking},
		{name: "name", raw: "name", want: domain.SortByName},
		{name: "invalid popularity", raw: "popularity", wantErr: true},
		{name: "invalid score", raw: "score", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseBusinessSort(test.raw)
			if test.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				if got != "" {
					t.Fatalf("got = %q, want empty on error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != test.want {
				t.Fatalf("got = %q, want %q", got, test.want)
			}
		})
	}
}

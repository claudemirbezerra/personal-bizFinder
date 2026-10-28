package postgres

import "testing"

func TestWithReviewSearchPath(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "url",
			in:   "postgres://user:pass@localhost:5432/bizfinder?sslmode=disable",
			want: "postgres://user:pass@localhost:5432/bizfinder?sslmode=disable&search_path=review",
		},
		{
			name: "url without query",
			in:   "postgres://user:pass@localhost:5432/bizfinder",
			want: "postgres://user:pass@localhost:5432/bizfinder?search_path=review",
		},
		{
			name: "keyword",
			in:   "host=localhost port=5432 user=admin password=secret dbname=bizfinder sslmode=disable",
			want: "host=localhost port=5432 user=admin password=secret dbname=bizfinder sslmode=disable search_path=review",
		},
		{
			name: "already set",
			in:   "postgres://user:pass@localhost:5432/bizfinder?sslmode=disable&options=-csearch_path%3Dreview",
			want: "postgres://user:pass@localhost:5432/bizfinder?sslmode=disable&options=-csearch_path%3Dreview",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := withReviewSearchPath(tt.in)
			if got != tt.want {
				t.Fatalf("withReviewSearchPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

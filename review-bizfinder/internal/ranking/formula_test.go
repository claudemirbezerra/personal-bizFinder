package ranking

import "testing"

func TestResolvePriorMean(t *testing.T) {
	t.Parallel()

	if got := ResolvePriorMean(4.2, false); got != FallbackPriorMean {
		t.Fatalf("empty catalog: got %v, want %v", got, FallbackPriorMean)
	}
	if got := ResolvePriorMean(4.2, true); got != 4.2 {
		t.Fatalf("with reviews: got %v, want 4.2", got)
	}
}

func TestAvgRating(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sum  float64
		n    int
		want float64
	}{
		{name: "zero reviews", sum: 0, n: 0, want: 0},
		{name: "first review", sum: 5, n: 1, want: 5},
		{name: "multi-review mean", sum: 12, n: 3, want: 4},
		{name: "rounds to 2 decimals", sum: 10, n: 3, want: 3.33},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := AvgRating(test.sum, test.n); got != test.want {
				t.Fatalf("AvgRating(%v,%d) = %v, want %v", test.sum, test.n, got, test.want)
			}
		})
	}
}

func TestRankingScore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sum  float64
		n    int
		m    float64
		want float64
	}{
		{name: "zero reviews equals prior", sum: 0, n: 0, m: 3.5, want: 3.5},
		{name: "first review damps toward prior", sum: 5, n: 1, m: 3.5, want: 3.6364},
		{name: "multi-review", sum: 20, n: 5, m: 3.5, want: 3.6667},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got := RankingScore(test.sum, test.n, test.m)
			if got != test.want {
				t.Fatalf("RankingScore(%v,%d,%v) = %v, want %v", test.sum, test.n, test.m, got, test.want)
			}
		})
	}
}

func TestBayesianRelativeOrderManySolidBeatsSinglePerfect(t *testing.T) {
	t.Parallel()

	// Documented prior m=3.5, C=10: twenty 4★ reviews outrank a lone 5★.
	const m = FallbackPriorMean
	manySolid := RankingScore(20*4, 20, m)
	singlePerfect := RankingScore(5, 1, m)
	if manySolid <= singlePerfect {
		t.Fatalf("many solid score %v should outrank single perfect %v (C=%v m=%v)", manySolid, singlePerfect, PriorWeight, m)
	}
}

package cache

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/google/go-cmp/cmp"
)

func TestDetailKeyValueAndLife(t *testing.T) {
	mini := miniredis.RunT(t)
	client := newMiniClient(t, mini)
	row := domain.BusinessResponse{
		ID:           "7",
		Name:         "Cafe Central",
		Description:  "espresso",
		Category:     "Bakery",
		City:         "São Paulo",
		State:        "SP",
		AvgRating:    4.5,
		ReviewCount:  3,
		RankingScore: 9.1,
	}

	if err := client.SetDetail(t.Context(), "  7  ", row); err != nil {
		t.Fatalf("SetDetail: %v", err)
	}
	keys := mini.Keys()
	if len(keys) != 1 || keys[0] != "business:7" {
		t.Fatalf("keys = %v, want [business:7]", keys)
	}
	if ttl := mini.TTL("business:7"); ttl != 5*time.Minute {
		t.Fatalf("ttl = %s, want 5m", ttl)
	}
	raw, err := mini.Get("business:7")
	if err != nil {
		t.Fatalf("Get raw: %v", err)
	}
	if raw == "" || raw[0] != '{' {
		t.Fatalf("value = %s, want a JSON object", raw)
	}
	wantRaw, err := json.Marshal(row)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if raw != string(wantRaw) {
		t.Fatalf("value = %s, want %s", raw, wantRaw)
	}

	got, hit, err := client.GetDetail(t.Context(), "7")
	if err != nil {
		t.Fatalf("GetDetail: %v", err)
	}
	if !hit {
		t.Fatal("trimmed id was a miss")
	}
	if diff := cmp.Diff(row, got); diff != "" {
		t.Fatalf("detail mismatch (-want +got):\n%s", diff)
	}
}

func TestDetailForgetDeletesOnlyThatID(t *testing.T) {
	mini := miniredis.RunT(t)
	client := newMiniClient(t, mini)
	kept := domain.BusinessResponse{ID: "2", Name: "Kept"}
	dropped := domain.BusinessResponse{ID: "1", Name: "Dropped"}
	if err := client.SetDetail(t.Context(), "1", dropped); err != nil {
		t.Fatalf("set 1: %v", err)
	}
	if err := client.SetDetail(t.Context(), "2", kept); err != nil {
		t.Fatalf("set 2: %v", err)
	}

	if err := client.ForgetDetail(t.Context(), " 1 "); err != nil {
		t.Fatalf("ForgetDetail: %v", err)
	}
	if _, hit, err := client.GetDetail(t.Context(), "1"); err != nil || hit {
		t.Fatalf("forgotten id hit=%v err=%v", hit, err)
	}
	got, hit, err := client.GetDetail(t.Context(), "2")
	if err != nil || !hit {
		t.Fatalf("kept id hit=%v err=%v", hit, err)
	}
	if diff := cmp.Diff(kept, got); diff != "" {
		t.Fatalf("kept detail mismatch (-want +got):\n%s", diff)
	}
	if _, err := mini.Get("business:1"); err == nil {
		t.Fatal("business:1 still exists")
	}
	if _, err := mini.Get("business:2"); err != nil {
		t.Fatalf("business:2 missing: %v", err)
	}
}

func TestDetailMissDoesNotCreateKey(t *testing.T) {
	mini := miniredis.RunT(t)
	client := newMiniClient(t, mini)

	got, hit, err := client.GetDetail(t.Context(), "missing")
	if err != nil || hit || got != (domain.BusinessResponse{}) {
		t.Fatalf("missing hit=%v err=%v row=%#v", hit, err, got)
	}
	if err := client.ForgetDetail(t.Context(), "missing"); err != nil {
		t.Fatalf("ForgetDetail missing: %v", err)
	}
	if keys := mini.Keys(); len(keys) != 0 {
		t.Fatalf("keys = %v, want none", keys)
	}

	if err := mini.Set("business:9", `{`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	got, hit, err = client.GetDetail(t.Context(), "9")
	if err != nil || hit || got != (domain.BusinessResponse{}) {
		t.Fatalf("decode error hit=%v err=%v row=%#v, want a miss", hit, err, got)
	}
}

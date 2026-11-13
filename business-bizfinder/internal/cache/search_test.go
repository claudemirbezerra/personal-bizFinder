package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/google/go-cmp/cmp"
)

func TestSearchKeyIdentity(t *testing.T) {
	cafe := domain.SearchBusinessesRequest{
		Term:     "Cafe",
		Category: "Bakery",
		Location: "São Paulo",
		Page:     1,
		Size:     10,
	}
	lower := cafe
	lower.Term = "cafe"
	cafeKey := mustSearchKey(t, cafe)
	lowerKey := mustSearchKey(t, lower)
	if cafeKey != lowerKey {
		t.Fatalf("Cafe key %s and cafe key %s differ", cafeKey, lowerKey)
	}

	folded := cafe
	folded.Location = "Sao Paulo"
	if got := mustSearchKey(t, folded); got == cafeKey {
		t.Fatal("São Paulo and Sao Paulo share a key")
	}

	otherCategory := cafe
	otherCategory.Category = "bakery"
	if got := mustSearchKey(t, otherCategory); got == cafeKey {
		t.Fatal("category was lowercased into the same key")
	}

	otherPage := cafe
	otherPage.Page = 2
	if got := mustSearchKey(t, otherPage); got == cafeKey {
		t.Fatal("a different page shares a key")
	}

	otherSize := cafe
	otherSize.Size = 5
	if got := mustSearchKey(t, otherSize); got == cafeKey {
		t.Fatal("a different size shares a key")
	}

	const canonical = `{"q":"cafe","category":"Bakery","location":"São Paulo","page":1,"size":10}`
	if strings.Contains(canonical, "sort") || strings.Contains(canonical, "user") {
		t.Fatalf("canonical identity includes an extra field: %s", canonical)
	}
	sum := sha256.Sum256([]byte(canonical))
	want := "search:v1:" + hex.EncodeToString(sum[:])
	if cafeKey != want {
		t.Fatalf("key = %s, want %s", cafeKey, want)
	}
	if strings.Contains(cafeKey, "user") {
		t.Fatalf("key contains a user id: %s", cafeKey)
	}
}

func TestSearchSetGetRoundTrip(t *testing.T) {
	mini := miniredis.RunT(t)
	client := newMiniClient(t, mini)
	req := domain.SearchBusinessesRequest{
		Term:     "Cafe",
		Category: "Bakery",
		Location: "São Paulo",
		Page:     1,
		Size:     10,
	}
	stored := []domain.BusinessResponse{{
		ID:           "7",
		Name:         "Cafe Central",
		Description:  "espresso",
		Category:     "Bakery",
		City:         "São Paulo",
		State:        "SP",
		AvgRating:    4.5,
		ReviewCount:  3,
		RankingScore: 9.1,
	}}

	if err := client.SetSearch(t.Context(), req, stored); err != nil {
		t.Fatalf("SetSearch: %v", err)
	}

	keys := mini.Keys()
	if len(keys) != 1 {
		t.Fatalf("keys = %v, want one shared key", keys)
	}
	if keys[0] != mustSearchKey(t, req) {
		t.Fatalf("stored key = %s, want %s", keys[0], mustSearchKey(t, req))
	}
	if ttl := mini.TTL(keys[0]); ttl != 120*time.Second {
		t.Fatalf("ttl = %s, want 120s", ttl)
	}
	raw, err := mini.Get(keys[0])
	if err != nil {
		t.Fatalf("Get raw: %v", err)
	}
	wantRaw, err := json.Marshal(stored)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if raw != string(wantRaw) {
		t.Fatalf("value = %s, want %s", raw, wantRaw)
	}

	again := req
	again.Term = "cafe"
	got, hit, err := client.GetSearch(t.Context(), again)
	if err != nil {
		t.Fatalf("GetSearch: %v", err)
	}
	if !hit {
		t.Fatal("cafe was a miss after storing Cafe")
	}
	if diff := cmp.Diff(stored, got); diff != "" {
		t.Fatalf("rows mismatch (-want +got):\n%s", diff)
	}

	if err := client.SetSearch(t.Context(), again, stored); err != nil {
		t.Fatalf("second SetSearch: %v", err)
	}
	if keys = mini.Keys(); len(keys) != 1 {
		t.Fatalf("keys after shared set = %v, want one key", keys)
	}
}

func TestSearchEmptySuccessIsArray(t *testing.T) {
	mini := miniredis.RunT(t)
	client := newMiniClient(t, mini)
	req := domain.SearchBusinessesRequest{Term: "missing", Page: 1, Size: 10}

	if err := client.SetSearch(t.Context(), req, nil); err != nil {
		t.Fatalf("SetSearch: %v", err)
	}
	keys := mini.Keys()
	if len(keys) != 1 {
		t.Fatalf("keys = %v", keys)
	}
	raw, err := mini.Get(keys[0])
	if err != nil {
		t.Fatalf("Get raw: %v", err)
	}
	if raw != "[]" {
		t.Fatalf("empty success = %s, want []", raw)
	}
	got, hit, err := client.GetSearch(t.Context(), req)
	if err != nil || !hit {
		t.Fatalf("GetSearch hit=%v err=%v", hit, err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("rows = %#v, want empty slice", got)
	}
}

func TestSearchDecodeErrorIsMiss(t *testing.T) {
	mini := miniredis.RunT(t)
	client := newMiniClient(t, mini)
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}
	key := mustSearchKey(t, req)
	if err := mini.Set(key, `{`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, hit, err := client.GetSearch(t.Context(), req)
	if err != nil {
		t.Fatalf("GetSearch: %v", err)
	}
	if hit || got != nil {
		t.Fatalf("decode error hit=%v rows=%#v, want a miss", hit, got)
	}
}

func mustSearchKey(t *testing.T, req domain.SearchBusinessesRequest) string {
	t.Helper()
	key, err := searchKey(req)
	if err != nil {
		t.Fatalf("searchKey: %v", err)
	}
	return key
}

func newMiniClient(t *testing.T, mini *miniredis.Miniredis) *Client {
	t.Helper()
	prev := common.GetEnv("REDIS_URL")
	common.SetEnv("REDIS_URL", "redis://"+mini.Addr()+"/0")
	t.Cleanup(func() { common.SetEnv("REDIS_URL", prev) })
	client, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client == nil {
		t.Fatal("NewClient returned nil")
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

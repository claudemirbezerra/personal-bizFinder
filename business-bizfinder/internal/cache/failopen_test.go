package cache

import (
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
)

func TestNewClientClosedAddressStaysNonNil(t *testing.T) {
	setRedisURL(t, "redis://127.0.0.1:1/0")

	client, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client == nil {
		t.Fatal("closed address returned a nil client")
	}
	t.Cleanup(func() { _ = client.Close() })
}

func TestGetAgainstClosedRedisReturnsQuickly(t *testing.T) {
	req := domain.SearchBusinessesRequest{Term: "cafe", Page: 1, Size: 10}

	t.Run("closed miniredis", func(t *testing.T) {
		mini := miniredis.RunT(t)
		client := newMiniClient(t, mini)
		mini.Close()
		assertGetFailsFast(t, client, req)
	})

	t.Run("closed port", func(t *testing.T) {
		setRedisURL(t, "redis://127.0.0.1:1/0")
		client, err := NewClient()
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		if client == nil {
			t.Fatal("closed port returned a nil client")
		}
		t.Cleanup(func() { _ = client.Close() })
		assertGetFailsFast(t, client, req)
	})
}

func assertGetFailsFast(t *testing.T, client *Client, req domain.SearchBusinessesRequest) {
	t.Helper()
	start := time.Now()
	rows, hit, err := client.GetSearch(t.Context(), req)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("Get returned a nil error")
	}
	if hit || rows != nil {
		t.Fatalf("Get hit=%v rows=%#v, want an error", hit, rows)
	}
	if elapsed >= time.Second {
		t.Fatalf("Get took %s, want under 1s", elapsed)
	}
	if client == nil || client.client == nil {
		t.Fatal("Get cleared the client")
	}
}

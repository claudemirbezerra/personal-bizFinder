package cmd_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/claudemirbezera/review-bizfinder/cmd"
	"github.com/google/go-cmp/cmp"
)

func TestHealthHandler(t *testing.T) {
	app := cmd.CreateApp()

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, cmd.HealthHandlerPath, nil))
	if err != nil {
		t.Fatalf("request health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if diff := cmp.Diff("OK", string(body)); diff != "" {
		t.Fatalf("body mismatch (-want +got):\n%s", diff)
	}
}

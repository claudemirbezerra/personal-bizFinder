package cmd_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestSwaggerDocs(t *testing.T) {
	app := cmd.CreateApp()

	docReq := httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil)
	docResp, err := app.Test(docReq)
	if err != nil {
		t.Fatalf("requesting swagger spec: %v", err)
	}
	defer docResp.Body.Close()

	if docResp.StatusCode != http.StatusOK {
		t.Fatalf("swagger spec status = %d, want %d", docResp.StatusCode, http.StatusOK)
	}

	spec, err := io.ReadAll(docResp.Body)
	if err != nil {
		t.Fatalf("reading swagger spec: %v", err)
	}
	body := string(spec)
	for _, path := range []string{`"/health"`, `"/businesses/{businessId}/reviews"`, `"/reviews/{id}"`} {
		if !strings.Contains(body, path) {
			t.Fatalf("swagger spec does not document %s: %s", path, body)
		}
	}

	uiReq := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
	uiResp, err := app.Test(uiReq)
	if err != nil {
		t.Fatalf("requesting swagger ui: %v", err)
	}
	defer uiResp.Body.Close()

	if uiResp.StatusCode != http.StatusOK {
		t.Fatalf("swagger ui status = %d, want %d", uiResp.StatusCode, http.StatusOK)
	}

	for _, path := range []string{"/", "/swagger"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("requesting %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMovedPermanently {
			t.Fatalf("%s status = %d, want %d", path, resp.StatusCode, http.StatusMovedPermanently)
		}
		if loc := resp.Header.Get("Location"); loc != "/swagger/index.html" {
			t.Fatalf("%s location = %q, want /swagger/index.html", path, loc)
		}
	}
}

func TestMetricsHandler(t *testing.T) {
	app := cmd.CreateApp()

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if err != nil {
		t.Fatalf("request metrics: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

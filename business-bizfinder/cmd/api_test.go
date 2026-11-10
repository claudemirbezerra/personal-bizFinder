package cmd_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/cmd"
	"github.com/google/go-cmp/cmp"
)

type handlerHttpTest struct {
	about                string
	handlerPath          string
	method               string
	expectedStatusCode   int
	expectedResponseBody string
}

var defaultHandlers = []handlerHttpTest{
	{
		about:                "Health check endpoint",
		handlerPath:          cmd.HealthHandlerPath,
		method:               http.MethodGet,
		expectedStatusCode:   http.StatusOK,
		expectedResponseBody: "OK",
	},
}

func TestDefaultHandler(t *testing.T) {
	app := cmd.CreateApp()

	for _, test := range defaultHandlers {
		t.Log(test.about)

		r := httptest.NewRequest(test.method, test.handlerPath, nil)

		resp, err := app.Test(r)
		if err != nil {
			t.Errorf("Error making request to %s: %v", test.handlerPath, err)
			return
		}

		bb, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Errorf("Error reading response body from %s: %v", test.handlerPath, err)
			return
		}

		b := string(bb)
		if resp.StatusCode != test.expectedStatusCode {
			t.Errorf("Expected status code %d, got %d for %s", test.expectedStatusCode, resp.StatusCode, test.handlerPath)
		}

		if diff := cmp.Diff(test.expectedResponseBody, b); diff != "" {
			t.Errorf("Response body mismatch for %s (-want +got):\n%s", test.handlerPath, diff)
		}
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
	if !strings.Contains(string(spec), `"/businesses"`) {
		t.Fatalf("swagger spec does not document /businesses: %s", spec)
	}
	if !strings.Contains(string(spec), `"/businesses/search"`) {
		t.Fatalf("swagger spec does not document /businesses/search: %s", spec)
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

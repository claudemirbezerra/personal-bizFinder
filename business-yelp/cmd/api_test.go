package cmd_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/claudemirbezera/business-yelp/cmd"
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

package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFiberRoutesAdaptExistingHandlers(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	frontend := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("app")) })
	app := New(api, frontend)
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected API status: %d", response.StatusCode)
	}
	response, err = app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected frontend status: %d", response.StatusCode)
	}
	if app.Config().AppName != "Inspector" {
		t.Fatalf("unexpected app name: %s", app.Config().AppName)
	}
}

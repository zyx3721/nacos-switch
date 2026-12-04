package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSwaggerDocumentServed(t *testing.T) {
	app := &App{}
	request := httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil)
	response := httptest.NewRecorder()
	app.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"swagger": "2.0"`) {
		t.Fatalf("unexpected swagger document: %s", response.Body.String())
	}
}

func TestSwaggerUIServed(t *testing.T) {
	app := &App{}
	request := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
	response := httptest.NewRecorder()
	app.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if !strings.Contains(strings.ToLower(response.Body.String()), "swagger") {
		t.Fatalf("unexpected swagger ui: %s", response.Body.String())
	}
}

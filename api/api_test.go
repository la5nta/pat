package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSandboxHandlerCSP(t *testing.T) {
	rec := httptest.NewRecorder()
	sandboxHandler(func(http.ResponseWriter, *http.Request) {})(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "allow-downloads") {
		t.Errorf("Content-Security-Policy %q does not allow downloads", csp)
	}
	if strings.Contains(csp, "allow-same-origin") {
		t.Errorf("Content-Security-Policy %q must not allow same-origin", csp)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "null" {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, "null")
	}
}

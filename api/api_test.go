package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
)

func newTestCrossOriginProtection() *http.CrossOriginProtection {
	protection := http.NewCrossOriginProtection()
	protection.AddInsecureBypassPattern("/api/form")
	return protection
}

func TestCrossOriginProtection(t *testing.T) {
	handler := newTestCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	tests := []struct {
		name         string
		method       string
		path         string
		secFetchSite string
		origin       string
		wantStatus   int
	}{
		{"same-origin POST", http.MethodPost, "/api/mailbox/out", "same-origin", "", http.StatusNoContent},
		{"cross-site POST", http.MethodPost, "/api/mailbox/out", "cross-site", "", http.StatusForbidden},
		{"same-site POST", http.MethodPost, "/api/mailbox/out", "same-site", "", http.StatusForbidden},
		{"null origin POST", http.MethodPost, "/api/mailbox/out", "", "null", http.StatusForbidden},
		{"sandboxed form POST", http.MethodPost, "/api/form", "cross-site", "null", http.StatusNoContent},
		{"headerless POST", http.MethodPost, "/api/mailbox/out", "", "", http.StatusNoContent},
		{"cross-site GET", http.MethodGet, "/api/connect", "cross-site", "", http.StatusNoContent},
		{"cross-site PUT", http.MethodPut, "/api/config", "cross-site", "", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			req.Host = "example.com"
			if tt.secFetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tt.secFetchSite)
			}
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestCrossOriginProtectionWrapsRouterBeforeRoutes(t *testing.T) {
	router := mux.NewRouter()
	handler := newTestCrossOriginProtection().Handler(router)
	router.HandleFunc("/test", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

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

package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDistHandler(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{
			name:       "valid asset",
			path:       "/dist/js/app.js",
			wantStatus: http.StatusOK,
		},
		{
			name:       "non-existent asset",
			path:       "/dist/foobar",
			wantStatus: http.StatusNotFound,
		},
	}
	handler := DistHandler()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestDistHandlerETag(t *testing.T) {
	handler := DistHandler()
	const assetPath = "/dist/js/app.js"

	get := func(ifNoneMatch string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, assetPath, nil)
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	first := get("")
	if first.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", first.Code, http.StatusOK)
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("got empty ETag")
	}
	if got := first.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("got Cache-Control %q, want %q", got, "no-cache")
	}

	if rec := get(etag); rec.Code != http.StatusNotModified {
		t.Errorf("matching ETag: got status %d, want %d", rec.Code, http.StatusNotModified)
	} else if rec.Body.Len() != 0 {
		t.Errorf("matching ETag: got %d response body bytes, want 0", rec.Body.Len())
	}

	if rec := get(`"stale"`); rec.Code != http.StatusOK {
		t.Errorf("stale ETag: got status %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestUIHandler(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{
			name:       "main UI",
			path:       "/ui",
			wantStatus: http.StatusOK,
		},
		{
			name:       "config UI",
			path:       "/ui/config",
			wantStatus: http.StatusOK,
		},
		{
			name:       "non-existent UI page",
			path:       "/ui/foobar",
			wantStatus: http.StatusNotFound,
		},
	}
	handler := UIHandler("N0CALL")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestRenderTemplateEditor(t *testing.T) {
	const templateText = "Hello, world!"
	rec := httptest.NewRecorder()
	if err := RenderTemplateEditor(rec, templateText); err != nil {
		t.Fatalf("RenderTemplateEditor returned error: %v", err)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("got Content-Type %q, want text/html", ct)
	}
	if !strings.Contains(rec.Body.String(), templateText) {
		t.Error("rendered page does not contain the template text")
	}
}

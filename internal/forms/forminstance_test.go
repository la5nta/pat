package forms

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFormInstanceKey(t *testing.T) {
	t.Run("query parameter", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/form?forminstance=query-key", nil)
		if key := FormInstanceKey(r); key != "query-key" {
			t.Errorf("key = %q, want %q", key, "query-key")
		}
	})

	t.Run("missing", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/api/form", nil)
		if key := FormInstanceKey(r); key != "" {
			t.Errorf("key = %q, want empty string", key)
		}
	})
}

func TestPostFormDataHandlerAcceptsFormInstanceQuery(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("name", "value"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t, dir)
	defer m.Close()
	oldNow := now
	now = time.Now
	defer func() { now = oldNow }()

	req := httptest.NewRequest(http.MethodPost, "/api/form?template=template.txt&forminstance=query-key", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	m.PostFormDataHandler(dir)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if _, ok := m.GetPostedFormData("query-key"); !ok {
		t.Error("posted form data not stored under the forminstance query parameter")
	}
}

func TestGetFormTemplateHandlerEmbedsFormInstanceKey(t *testing.T) {
	dir := t.TempDir()
	writeTestFormFiles(t, dir, "form.html")

	m := newTestManager(t, dir)
	defer m.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/forms?template=template.txt&forminstance=query-key", nil)
	rec := httptest.NewRecorder()
	m.GetFormTemplateHandler(dir)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "forminstance=query-key") {
		t.Errorf("served form action does not carry the form instance key:\n%s", rec.Body.String())
	}
}

func TestGetFormTemplateHandlerServesTextEditor(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "template.txt"), []byte("Msg:\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t, dir)
	defer m.Close()
	m.config.RenderTemplateEditor = func(w http.ResponseWriter, templateText string) error {
		_, err := io.WriteString(w, templateText)
		return err
	}

	req := httptest.NewRequest(http.MethodGet, "/api/forms?template=template.txt&forminstance=query-key", nil)
	rec := httptest.NewRecorder()
	m.GetFormTemplateHandler(dir)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "" {
		t.Errorf("unexpected redirect to %q", location)
	}
	if !strings.Contains(rec.Body.String(), "Hello") {
		t.Errorf("template editor content missing from response:\n%s", rec.Body.String())
	}
}

func writeTestFormFiles(t *testing.T, dir, formFile string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, formFile), []byte(`<html><body><form method="post" action="http://{FormServer}:{FormPort}"></form></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "template.txt"), []byte("Form: "+formFile+"\nMsg:\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestManager(t *testing.T, dir string) *Manager {
	t.Helper()
	return NewManager(Config{
		FormsPath:       dir,
		SequencePath:    filepath.Join(dir, "sequence.json"),
		MyCall:          "LA5NTA",
		AppVersion:      "test",
		LocatorProvider: mockLocatorProvider("JO29PJ"),
	})
}

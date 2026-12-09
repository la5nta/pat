package forms

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error { b.closed = true; return nil }

type responseTransport struct{ body *trackedBody }

func (t responseTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 500, Status: "500 Internal Server Error", Body: t.body, Header: make(http.Header)}, nil
}
func TestFormsVersionErrorClosesBody(t *testing.T) {
	previous := client
	defer func() { client = previous }()
	body := &trackedBody{Reader: strings.NewReader("error")}
	client = httpClient{http.Client{Transport: responseTransport{body}}}
	if _, err := (&Manager{}).getLatestFormsInfo(context.Background()); err == nil {
		t.Fatal("expected error")
	}
	if !body.closed {
		t.Fatal("response body not closed")
	}
}

func TestForgetPostedFormData(t *testing.T) {
	m := &Manager{}
	m.postedFormData.m = map[string]Message{"id": {}}
	m.ForgetPostedFormData("id")
	if _, ok := m.GetPostedFormData("id"); ok {
		t.Fatal("form still retained")
	}
}

package cmsapi

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error { b.closed = true; return nil }

type responseTransport struct {
	status int
	body   *trackedBody
}

func (t responseTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: t.status, Status: http.StatusText(t.status), Body: t.body, Header: make(http.Header)}, nil
}
func TestGatewayBodiesClosed(t *testing.T) {
	old := http.DefaultClient
	defer func() { http.DefaultClient = old }()
	b := &trackedBody{Reader: strings.NewReader("error")}
	http.DefaultClient = &http.Client{Transport: responseTransport{http.StatusInternalServerError, b}}
	if _, err := GetGatewayStatus(context.Background(), "", 48); err == nil {
		t.Fatal("expected error")
	}
	if !b.closed {
		t.Fatal("error response body not closed")
	}
	b = &trackedBody{Reader: strings.NewReader("{}")}
	http.DefaultClient = &http.Client{Transport: responseTransport{http.StatusOK, b}}
	f, err := GetGatewayStatusCached(context.Background(), filepath.Join(t.TempDir(), "cache"), true)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if !b.closed {
		t.Fatal("download response body not closed")
	}
}

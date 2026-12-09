package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPromptIgnoresStaleResponse(t *testing.T) {
	hub := NewPromptHub()
	defer hub.Close()
	hub.Respond("stale", "", nil)
	result := hub.Prompt(context.Background(), 80*time.Millisecond, PromptKindPassword, "test")
	select {
	case r := <-result:
		if !errors.Is(r.Err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want deadline exceeded", r.Err)
		}
	case <-time.After(time.Second):
		t.Fatal("prompt was abandoned after a stale response")
	}
}

func TestPromptCloseUnblocksRequests(t *testing.T) {
	hub := NewPromptHub()
	result := hub.Prompt(context.Background(), time.Hour, PromptKindPassword, "test")
	if err := hub.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-result:
		if !errors.Is(r.Err, context.Canceled) {
			t.Fatalf("got %v, want cancellation", r.Err)
		}
	case <-time.After(time.Second):
		t.Fatal("closing hub left prompt blocked")
	}
	result = hub.Prompt(context.Background(), time.Hour, PromptKindPassword, "after close")
	if r := <-result; !errors.Is(r.Err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", r.Err)
	}
	hub.Respond("late", "", nil)
}

type immediatePrompter struct{}

func (immediatePrompter) Prompt(p Prompt) { p.Respond("ok", nil) }
func TestPromptResponseIsNotBlockedByStaleResponse(t *testing.T) {
	hub := NewPromptHub()
	defer hub.Close()
	hub.AddPrompter(immediatePrompter{})
	hub.Respond("stale", "wrong", nil)
	select {
	case r := <-hub.Prompt(context.Background(), time.Second, PromptKindPassword, "test"):
		if r.Err != nil || r.Value != "ok" {
			t.Fatalf("got %+v", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("prompt response blocked")
	}
}

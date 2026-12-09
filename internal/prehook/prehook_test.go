package prehook

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestExecuteReturnsWhenChildExitsWithoutInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a shell script")
	}
	dir := t.TempDir()
	name := "hook"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	conn := Wrap(a)
	done := make(chan error, 1)
	go func() { done <- conn.Execute(context.Background(), Script{Dir: dir, File: name, Env: os.Environ()}) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("prehook did not stop its blocked reader")
	}
	go b.Write([]byte("ready"))
	buf := make([]byte, 5)
	if _, err := conn.Read(buf); err != nil || string(buf) != "ready" {
		t.Fatalf("connection unusable after prehook: %q %v", buf, err)
	}
}

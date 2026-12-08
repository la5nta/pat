package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTailFileStopsAtEOF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	lines, done, err := tailFile(path)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	close(done)
	select {
	case _, ok := <-lines:
		if ok {
			t.Fatal("expected lines channel to be closed")
		}
	case <-time.After(time.Second):
		t.Fatal("tailer did not stop while at EOF")
	}
}

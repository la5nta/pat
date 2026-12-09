package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
)

func TestAccountCacheClosesFile(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("uses /proc to count descriptors")
	}
	prev := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(prev)
	path := filepath.Join(t.TempDir(), "cache.json")
	data, _ := json.Marshal(struct {
		Expires       time.Time
		AccountExists bool
	}{time.Now().Add(time.Hour), true})
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if _, err := accountExistsCached(context.Background(), "TEST", path); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		target, _ := os.Readlink(filepath.Join("/proc/self/fd", entry.Name()))
		if target == path {
			t.Fatal("cache file descriptor remains open")
		}
	}
}

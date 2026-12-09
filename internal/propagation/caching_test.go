package propagation

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestCacheReleasesKeyLocks(t *testing.T) {
	c := &cache{dir: t.TempDir(), locks: make(map[string]*cacheLock)}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); unlock := c.lock(fmt.Sprint(i % 5)); unlock() }(i)
	}
	wg.Wait()
	if len(c.locks) != 0 {
		t.Fatalf("%d locks retained", len(c.locks))
	}
}

func TestCachePrunesExpiredEntries(t *testing.T) {
	c := &cache{dir: t.TempDir(), locks: make(map[string]*cacheLock)}
	key := cacheKey(PredictionParams{})
	p := filepath.Join(c.dir, key)
	if err := os.WriteFile(p, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-maxCacheAge - time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	c.prune()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expired file still exists: %v", err)
	}
}

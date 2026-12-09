package propagation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/la5nta/pat/internal/debug"
)

// predictionCache is a singleton for caching prediction results.
var predictionCache = newCache()

// CachingPredictor is a middleware that adds caching to a Predictor.
type CachingPredictor struct {
	predictor Predictor
	cache     *cache
}

// WithCaching wraps a Predictor with a caching layer.
func WithCaching(predictor Predictor) *CachingPredictor {
	return &CachingPredictor{
		predictor: predictor,
		cache:     predictionCache,
	}
}

// Predict implements the Predictor interface, adding a caching layer.
func (p *CachingPredictor) Predict(ctx context.Context, params PredictionParams) (*Prediction, error) {
	key := cacheKey(params)

	// Lock based on the cache key to prevent concurrent predictions for the same params.
	unlock := p.cache.lock(key)
	defer unlock()

	// Check cache
	if pred, err := p.cache.get(key); err == nil {
		return pred, nil
	}

	// Run prediction if not in cache
	pred, err := p.predictor.Predict(ctx, params)
	if err != nil {
		return nil, err
	}

	// Cache the result
	if err := p.cache.set(key, pred); err != nil {
		debug.Printf("failed to write prediction cache: %v", err)
	}
	return pred, nil
}

// cache manages the file-based cache for predictions.
type cache struct {
	dir       string
	locks     map[string]*cacheLock
	mu        sync.Mutex
	lastPrune time.Time
}

type cacheLock struct {
	mu   sync.Mutex
	refs int
}

const (
	maxCacheAge     = 30 * 24 * time.Hour
	maxCacheEntries = 10000
	pruneInterval   = time.Minute
)

// newCache creates a new cache instance.
func newCache() *cache {
	dir := filepath.Join(os.TempDir(), "pat-prediction-cache")
	if err := os.MkdirAll(dir, 0755); err != nil {
		debug.Printf("Failed to create prediction cache key: %s", err)
		return &cache{
			locks: make(map[string]*cacheLock),
		}
	}
	return &cache{
		dir:   dir,
		locks: make(map[string]*cacheLock),
	}
}

// cacheKey generates a cache key from the prediction parameters.
func cacheKey(params PredictionParams) string {
	keyString := fmt.Sprint(
		params.Time.Year(),
		int(params.Time.Month()),
		params.Time.Hour(),
		params.SSN,
		params.From,
		params.To,
		int(float64(params.Frequency)/1e6), // The integer part of the frequency in MHz is close enough for caching.
		params.TransmitPower,
	)
	hash := sha256.Sum256([]byte(keyString))
	return hex.EncodeToString(hash[:])
}

// get returns the cached prediction for the given key.
func (c *cache) get(key string) (*Prediction, error) {
	if c.dir == "" {
		return nil, os.ErrNotExist
	}
	path := filepath.Join(c.dir, key)
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if time.Since(info.ModTime()) > maxCacheAge {
		_ = os.Remove(path)
		return nil, os.ErrNotExist
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pred Prediction
	if err := json.Unmarshal(data, &pred); err != nil {
		return nil, err
	}
	return &pred, nil
}

// set stores a prediction in the cache.
func (c *cache) set(key string, pred *Prediction) error {
	if c.dir == "" {
		return nil // Caching is disabled
	}
	data, err := json.Marshal(pred)
	if err != nil {
		return err
	}
	path := filepath.Join(c.dir, key)
	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	c.prune()
	return nil
}

// lock serializes predictions for a key and removes idle locks.
func (c *cache) lock(key string) func() {
	c.mu.Lock()
	l := c.locks[key]
	if l == nil {
		l = &cacheLock{}
		c.locks[key] = l
	}
	l.refs++
	c.mu.Unlock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		c.mu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(c.locks, key)
		}
		c.mu.Unlock()
	}
}

// prune bounds the on-disk cache without scanning the directory for every prediction.
func (c *cache) prune() {
	c.mu.Lock()
	if time.Since(c.lastPrune) < pruneInterval {
		c.mu.Unlock()
		return
	}
	c.lastPrune = time.Now()
	c.mu.Unlock()
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type cacheFile struct {
		name     string
		modified time.Time
	}
	var files []cacheFile
	for _, entry := range entries {
		if entry.IsDir() || len(entry.Name()) != sha256.Size*2 {
			continue
		}
		if _, err := hex.DecodeString(entry.Name()); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if time.Since(info.ModTime()) > maxCacheAge {
			_ = os.Remove(filepath.Join(c.dir, entry.Name()))
		} else {
			files = append(files, cacheFile{entry.Name(), info.ModTime()})
		}
	}
	if len(files) <= maxCacheEntries {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modified.Before(files[j].modified) })
	for _, f := range files[:len(files)-maxCacheEntries] {
		_ = os.Remove(filepath.Join(c.dir, f.name))
	}
}

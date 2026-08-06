package cache

import "time"

// Cache is a small TTL-aware key-value store for string-slice values —
// exactly what wpdev's version lists need, no more.
type Cache interface {
	// Get returns the cached value for key if it exists and is no older
	// than maxAge, and whether a usable value was found. A missing key
	// and a stale key both report false
	Get(key string, maxAge time.Duration) ([]string, bool)

	// Set stores value under key, timestamped now.
	Set(key string, value []string) error

	// Delete removes a cached key. Does not throw error if key does not exist.
	Delete(key string) error
}

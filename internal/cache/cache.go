package cache

import "time"

type Cache interface {
	// A missing key and a stale one both report false.
	Get(key string, maxAge time.Duration) ([]string, bool)

	Set(key string, value []string) error

	Delete(key string) error
}

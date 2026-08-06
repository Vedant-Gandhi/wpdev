package cache

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// A single entry for json
type entry struct {
	Value     []string  `json:"value"`
	WrittenAt time.Time `json:"written_at"`
}

// Stores the JSON file. It protects from OS level concurrent writes to different keys but not the same.
type FileCache struct {
	dir string
}

func NewFileCache(dir string) *FileCache {
	os.MkdirAll(dir, 0o700)
	return &FileCache{dir: dir}
}

func DefaultDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".wpdev", "cache")
}

func (c *FileCache) path(key string) string {
	return filepath.Join(c.dir, key+".json")
}

func (c *FileCache) Get(key string, maxAge time.Duration) ([]string, bool) {
	data, err := os.ReadFile(c.path(key))
	if err != nil {
		return nil, false
	}
	var e entry
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, false
	}
	if time.Since(e.WrittenAt) > maxAge {
		return nil, false
	}
	return e.Value, true
}

func (c *FileCache) Set(key string, value []string) error {
	e := entry{Value: value, WrittenAt: time.Now()}
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode cache entry for %q: %w", key, err)
	}

	tmp, err := os.CreateTemp(c.dir, ".tmp-"+key+"-*")
	if err != nil {
		return fmt.Errorf("could not create temp file for cache write: %w", err)
	}
	tmpName := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("could not write cache data: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("could not finalize cache write: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("could not set cache file permissions: %w", err)
	}
	if err := os.Rename(tmpName, c.path(key)); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("could not finalize cache write: %w", err)
	}
	return nil
}

func (c *FileCache) Delete(key string) error {
	err := os.Remove(c.path(key))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("could not delete cache entry %q: %w", key, err)
	}
	return nil
}

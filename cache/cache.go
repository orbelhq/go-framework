// Package cache keeps values for a while in files, one per key, under storage/cache: shared by every process of
// the API, and emptied with orbel cache:clear.
package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Cache is a folder of cached values.
type Cache struct {
	dir string
}

// entry is what a cache file holds: the value in JSON and when it expires (zero for never).
type entry struct {
	Expires time.Time       `json:"expires"`
	Value   json.RawMessage `json:"value"`
}

// New returns the cache stored in dir; the folder is created on the first Set.
func New(dir string) *Cache {
	return &Cache{dir: dir}
}

// Get reads the value of key into target, as json.Unmarshal does. It returns false when the key is missing or
// expired.
func (c *Cache) Get(ctx context.Context, key string, target any) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	content, err := os.ReadFile(c.file(key))

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	var stored entry

	if err == nil {
		err = json.Unmarshal(content, &stored)
	}

	if err != nil {
		return false, err
	}

	if !stored.Expires.IsZero() && !time.Now().Before(stored.Expires) {
		return false, c.Delete(ctx, key)
	}

	return true, json.Unmarshal(stored.Value, target)
}

// Set stores the value of key for ttl, or forever when ttl is 0.
func (c *Cache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	encoded, err := json.Marshal(value)

	if err != nil {
		return err
	}

	stored := entry{Value: encoded}

	if ttl > 0 {
		stored.Expires = time.Now().Add(ttl)
	}

	return c.write(key, stored)
}

// Delete removes key; a missing key is not an error.
func (c *Cache) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	err := os.Remove(c.file(key))

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// Clear removes every key.
func (c *Cache) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	files, err := filepath.Glob(filepath.Join(c.dir, "*.json"))

	for _, file := range files {
		err = errors.Join(err, os.Remove(file))
	}

	return err
}

// Remember returns the cached value of key, or computes it, stores it for ttl and returns it:
// cache.Remember(ctx, app.Cache, "stats", time.Hour, countUsers).
func Remember[T any](
	ctx context.Context, c *Cache, key string, ttl time.Duration, compute func() (T, error),
) (T, error) {
	var value T

	found, err := c.Get(ctx, key, &value)

	if found || err != nil {
		return value, err
	}

	value, err = compute()

	if err != nil {
		return value, err
	}

	return value, c.Set(ctx, key, value, ttl)
}

// write stores the entry in a temporary file, then renames it, so that a reader never sees half a file.
func (c *Cache) write(key string, stored entry) error {
	content, err := json.Marshal(stored)

	if err != nil {
		return err
	}

	if err := os.MkdirAll(c.dir, 0o750); err != nil {
		return err
	}

	temporary, err := os.CreateTemp(c.dir, "*.tmp")

	if err != nil {
		return err
	}

	_, err = temporary.Write(content)
	err = errors.Join(err, temporary.Close())

	if err == nil {
		err = os.Rename(temporary.Name(), c.file(key))
	}

	return errors.Join(err, removeIfLeft(temporary.Name()))
}

func removeIfLeft(file string) error {
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// file is the file of a key: the SHA-256 of the key, so that any key is a safe file name.
func (c *Cache) file(key string) string {
	sum := sha256.Sum256([]byte(key))

	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+".json")
}

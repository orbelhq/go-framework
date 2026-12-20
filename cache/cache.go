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
	"regexp"
	"time"

	"github.com/orbelhq/go-framework/internal/file"
)

// entryName is the name of a file of the cache: the SHA-256 of its key, in hexadecimal.
var entryName = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)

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

// Get reads the value of key into target, as json.Unmarshal does. It returns false when the key is missing,
// expired or its file is damaged: the next Set replaces it.
func (c *Cache) Get(ctx context.Context, key string, target any) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}

	content, err := os.ReadFile(c.file(key))

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	var stored entry

	if json.Unmarshal(content, &stored) != nil {
		return false, nil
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

	return ignoreMissing(os.Remove(c.file(key)))
}

// Clear removes every key. It only removes the files the cache wrote, named by the SHA-256 of their key, so that a
// CACHE_PATH set to the wrong folder never loses other JSON files.
func (c *Cache) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	files, err := filepath.Glob(filepath.Join(c.dir, "*.json"))

	for _, file := range files {
		if entryName.MatchString(filepath.Base(file)) {
			err = errors.Join(err, os.Remove(file))
		}
	}

	return err
}

// Prune removes the expired and damaged entries, which Get only removes when it reads them: a session never used
// again or the counter of a client gone would stay on disk until orbel cache:clear.
func (c *Cache) Prune(ctx context.Context) error {
	root, err := os.OpenRoot(c.dir)

	if errors.Is(err, fs.ErrNotExist) {
		return ctx.Err()
	}

	if err != nil {
		return err
	}

	defer func() { _ = root.Close() }()

	files, err := fs.Glob(root.FS(), "*.json")

	for _, name := range files {
		if ctx.Err() != nil {
			break
		}

		if entryName.MatchString(name) && expired(root, name) {
			err = errors.Join(err, ignoreMissing(root.Remove(name)))
		}
	}

	return errors.Join(ctx.Err(), err)
}

// expired tells whether the entry in the file is past its time, or damaged.
func expired(root *os.Root, name string) bool {
	content, err := root.ReadFile(name)

	if err != nil {
		return false
	}

	var stored entry

	if json.Unmarshal(content, &stored) != nil {
		return true
	}

	return !stored.Expires.IsZero() && !time.Now().Before(stored.Expires)
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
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

// write stores the entry so that a reader never sees half a file.
func (c *Cache) write(key string, stored entry) error {
	content, err := json.Marshal(stored)

	if err != nil {
		return err
	}

	return file.Write(c.file(key), content)
}

// file is the file of a key: the SHA-256 of the key, so that any key is a safe file name.
func (c *Cache) file(key string) string {
	sum := sha256.Sum256([]byte(key))

	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+".json")
}

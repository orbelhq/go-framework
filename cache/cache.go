// Package cache keeps values for a while in files, one per key, under storage/cache: shared by every process of
// the API, and emptied with orbel cache clear.
package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"time"

	"github.com/orbelhq/go-framework/internal/atomicfile"
)

// entryName is the name of a file of the cache: the SHA-256 of its key, in hexadecimal.
var entryName = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)

// Cache is a folder of cached values.
type Cache struct {
	dir string
}

// entry is what a cache file holds: the value and when it expires (zero for never).
// Set writes an entry[any]; readers decode an entry[json.RawMessage].
type entry[T any] struct {
	Expires time.Time `json:"expires"`
	Value   T         `json:"value"`
}

// New returns the cache stored in dir; the folder is created on the first Set.
func New(dir string) *Cache {
	return &Cache{dir: dir}
}

// Get reads the value of key into target, as json.Unmarshal does. It returns false when the key is missing,
// expired or its file is damaged: the next Set replaces it.
func (c *Cache) Get(ctx context.Context, key string, target any) (bool, error) {
	found := false

	err := c.inFolder(ctx, func(folder *os.Root) error {
		content, err := folder.ReadFile(name(key))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		if err != nil {
			return err
		}

		var stored entry[json.RawMessage]

		if json.Unmarshal(content, &stored) != nil {
			return nil
		}

		if stored.expired() {
			return removeFile(folder, name(key))
		}

		found = true

		return json.Unmarshal(stored.Value, target)
	})

	return found, err
}

// Set stores the value of key for ttl, or forever when ttl is 0.
func (c *Cache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	stored := entry[any]{Value: value}

	if ttl > 0 {
		stored.Expires = time.Now().Add(ttl)
	}

	content, err := json.Marshal(stored)
	if err != nil {
		return err
	}

	return atomicfile.Write(c.dir, name(key), content)
}

// Delete removes key; a missing key is not an error.
func (c *Cache) Delete(ctx context.Context, key string) error {
	return c.inFolder(ctx, func(folder *os.Root) error {
		return removeFile(folder, name(key))
	})
}

// Clear removes every key. It only removes the files the cache wrote, named by the SHA-256 of their key, so that a
// CACHE_PATH set to the wrong folder never loses other JSON files.
func (c *Cache) Clear(ctx context.Context) error {
	return c.inFolder(ctx, func(folder *os.Root) error {
		return removeEntries(ctx, folder, every)
	})
}

// Prune removes the expired and damaged entries, which Get only removes when it reads them: a session never used
// again or the counter of a client gone would stay on disk until orbel cache clear.
func (c *Cache) Prune(ctx context.Context) error {
	return c.inFolder(ctx, func(folder *os.Root) error {
		return removeEntries(ctx, folder, expired)
	})
}

// inFolder calls use with the folder of the cache, unless the request is canceled. A folder that does not exist yet
// holds no entry: use is not called.
func (c *Cache) inFolder(ctx context.Context, use func(folder *os.Root) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	folder, err := os.OpenRoot(c.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	defer func() { _ = folder.Close() }()

	return use(folder)
}

// removeEntries removes the files of the cache that selects picks, until the request is canceled. A file that
// cannot be removed does not stop the others: its error is joined to the result.
func removeEntries(ctx context.Context, folder *os.Root, selects func(folder *os.Root, name string) bool) error {
	files, err := fs.ReadDir(folder.FS(), ".")
	if err != nil {
		return err
	}

	var failed []error

	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failed, err)...)
		}

		if !entryName.MatchString(file.Name()) || !selects(folder, file.Name()) {
			continue
		}

		if err := removeFile(folder, file.Name()); err != nil {
			failed = append(failed, err)
		}
	}

	return errors.Join(failed...)
}

// every selects every entry of the cache.
func every(*os.Root, string) bool {
	return true
}

// expired tells whether the entry in the file is past its time, or damaged.
func expired(folder *os.Root, name string) bool {
	content, err := folder.ReadFile(name)
	if err != nil {
		return false
	}

	var stored entry[json.RawMessage]

	return json.Unmarshal(content, &stored) != nil || stored.expired()
}

// expired tells whether the entry is past its time.
func (e entry[T]) expired() bool {
	return !e.Expires.IsZero() && !time.Now().Before(e.Expires)
}

// removeFile removes a file of the cache; a file already gone is not an error.
func removeFile(folder *os.Root, name string) error {
	if err := folder.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// Remember returns the cached value of key, or computes it, stores it for ttl and returns it:
// cache.Remember(ctx, app.Cache(), "stats", time.Hour, countUsers).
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

// name is the file name of a key: the SHA-256 of the key, so that any key is a safe file name.
func name(key string) string {
	sum := sha256.Sum256([]byte(key))

	return hex.EncodeToString(sum[:]) + ".json"
}

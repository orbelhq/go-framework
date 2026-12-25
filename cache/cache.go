// Package cache keeps values for a while in files, one per key, under storage/cache: shared by every process of
// the API, and emptied with orbel cache clear.
package cache

import (
	"context"
	"crypto/rand"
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

// entry is what a cache file holds: the value as JSON and when it expires (zero for never).
type entry struct {
	Expires time.Time       `json:"expires"`
	Value   json.RawMessage `json:"value"`
}

// New returns the cache stored in dir; the folder is created on the first Set.
func New(dir string) *Cache {
	return &Cache{dir: dir}
}

// Get reads the value of key into target, as json.Unmarshal does. It returns false when the key is missing,
// expired or its file is damaged: the next Set replaces it, and Prune removes it. Get never removes a file, so that
// it cannot remove the entry that a concurrent Set has just written.
func (c *Cache) Get(ctx context.Context, key string, target any) (bool, error) {
	found := false

	err := c.inFolder(ctx, func(folder *os.Root) error {
		var err error

		found, err = readValue(folder, name(key), target)

		return err
	})

	return found, err
}

// readValue reads the value of the entry in the file into target: false when it is missing, damaged or expired.
func readValue(folder *os.Root, file string, target any) (bool, error) {
	stored, ok, err := readEntry(folder, file)
	if !ok || stored.expired(time.Now()) {
		return false, err
	}

	return true, json.Unmarshal(stored.Value, target)
}

// readEntry reads the entry of a file: false for a file that is missing or damaged.
func readEntry(folder *os.Root, file string) (entry, bool, error) {
	content, err := folder.ReadFile(file)
	if err != nil {
		return entry{}, false, ignoreMissing(err)
	}

	var stored entry

	return stored, json.Unmarshal(content, &stored) == nil, nil
}

// ignoreMissing is the error, nil for a file or a folder that does not exist.
func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// Set stores the value of key for ttl, or forever when ttl is 0. With a negative ttl, the time left until a past date,
// the value has already expired.
func (c *Cache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	content, err := encodeEntry(value, ttl)
	if err != nil {
		return err
	}

	return atomicfile.Write(c.dir, name(key), content)
}

// encodeEntry is the file of an entry: the value, and when it expires.
func encodeEntry(value any, ttl time.Duration) ([]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	// An entry of a time and a valid JSON value always encodes.
	content, _ := json.Marshal(entry{Value: encoded, Expires: expiry(ttl)})

	return content, nil
}

// expiry is when an entry stored now for ttl expires: never for a ttl of 0.
func expiry(ttl time.Duration) time.Time {
	if ttl == 0 {
		return time.Time{}
	}

	return time.Now().Add(ttl)
}

// Delete removes key; a missing key is not an error.
func (c *Cache) Delete(ctx context.Context, key string) error {
	return c.inFolder(ctx, func(folder *os.Root) error {
		return removeFile(folder, name(key))
	})
}

// Take removes key and tells whether it held a value that has not expired: of the calls made at once, by any process
// that shares the folder, one gets true.
func (c *Cache) Take(ctx context.Context, key string) (bool, error) {
	taken := false

	err := c.inFolder(ctx, func(folder *os.Root) error {
		var err error

		taken, err = takeFile(folder, name(key))

		return err
	})

	return taken, err
}

// takeFile takes the file of an entry: true for the one call that gets it while its value is live.
func takeFile(folder *os.Root, file string) (bool, error) {
	live, err := readValue(folder, file, new(json.RawMessage))
	if err != nil {
		return false, err
	}

	err = claimFile(folder, file)

	return live && err == nil, ignoreMissing(err)
}

// claimFile removes the file for one call, and fails for the others. It renames the file first: on macOS, several
// removals of a file at once can all succeed, and a rename has one winner.
func claimFile(folder *os.Root, file string) error {
	claimed := rand.Text() + ".tmp"

	if err := folder.Rename(file, claimed); err != nil {
		return err
	}

	return folder.Remove(claimed)
}

// Clear removes every key. It only removes the files the cache wrote, named by the SHA-256 of their key, so that a
// CACHE_PATH set to the wrong folder never loses other JSON files.
func (c *Cache) Clear(ctx context.Context) error {
	return c.inFolder(ctx, func(folder *os.Root) error {
		return removeEntries(ctx, folder, every)
	})
}

// Prune removes the expired and damaged entries, which Get leaves on disk: without it, a session never used again
// would stay there until orbel cache clear.
func (c *Cache) Prune(ctx context.Context) error {
	return c.inFolder(ctx, func(folder *os.Root) error {
		return removeEntries(ctx, folder, expired)
	})
}

// inFolder calls use with the folder of the cache, unless the request is canceled. A folder that does not exist yet
// holds no entry: use is not called.
func (c *Cache) inFolder(ctx context.Context, use func(folder *os.Root) error) error {
	folder, err := openFolder(ctx, c.dir)
	if err != nil {
		return ignoreMissing(err)
	}

	defer func() { _ = folder.Close() }()

	return use(folder)
}

// openFolder opens the folder, unless the request is canceled.
func openFolder(ctx context.Context, dir string) (*os.Root, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return os.OpenRoot(dir)
}

// removeEntries removes the files of the cache that selects picks, until the request is canceled. A file that
// cannot be removed does not stop the others: its error is joined to the result.
func removeEntries(ctx context.Context, folder *os.Root, selects func(folder *os.Root, name string) bool) error {
	files, err := fs.ReadDir(folder.FS(), ".")
	if err != nil {
		return err
	}

	return removeFiles(ctx, folder, files, selects)
}

// removeFiles removes the files that selects picks, until the request is canceled, and joins their errors.
func removeFiles(
	ctx context.Context, folder *os.Root, files []fs.DirEntry, selects func(folder *os.Root, name string) bool,
) error {
	var failed []error

	for i := 0; i < len(files) && ctx.Err() == nil; i++ {
		failed = append(failed, removeSelected(folder, files[i].Name(), selects))
	}

	return errors.Join(append(failed, ctx.Err())...)
}

// removeSelected removes the file when it is an entry of the cache that selects picks.
func removeSelected(folder *os.Root, file string, selects func(folder *os.Root, name string) bool) error {
	if !entryName.MatchString(file) || !selects(folder, file) {
		return nil
	}

	return removeFile(folder, file)
}

// every selects every entry of the cache.
func every(*os.Root, string) bool {
	return true
}

// expired tells whether the entry in the file is past its time, or damaged.
func expired(folder *os.Root, name string) bool {
	stored, ok, err := readEntry(folder, name)

	return err == nil && (!ok || stored.expired(time.Now()))
}

// expired tells whether the entry is past its time at now.
func (e entry) expired(now time.Time) bool {
	return !e.Expires.IsZero() && !now.Before(e.Expires)
}

// removeFile removes a file of the cache; a file already gone is not an error.
func removeFile(folder *os.Root, name string) error {
	return ignoreMissing(folder.Remove(name))
}

// Remember returns the cached value of key, or computes it with the context, stores it for ttl and returns it:
// cache.Remember(ctx, app.Cache(), "stats", time.Hour, countUsers). Two calls at the same time on a missing key
// both compute it, and the last one to finish stays cached.
func Remember[T any](
	ctx context.Context, c *Cache, key string, ttl time.Duration, compute func(ctx context.Context) (T, error),
) (T, error) {
	var value T

	found, err := c.Get(ctx, key, &value)
	if found || err != nil {
		return value, err
	}

	return computeAndSet(ctx, c, key, ttl, compute)
}

// computeAndSet computes the value of key and stores it for ttl.
func computeAndSet[T any](
	ctx context.Context, c *Cache, key string, ttl time.Duration, compute func(ctx context.Context) (T, error),
) (T, error) {
	value, err := compute(ctx)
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

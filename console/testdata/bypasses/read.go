package bypasses

import "os"

// Read reads a file whose path the caller chooses, which gosec reports despite its directive.
func Read(path string) ([]byte, error) {
	return os.ReadFile(path) //gosec:disable G304
}

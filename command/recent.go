package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wolfgarnet/pixframe/atomicfile"
)

// recentKept is how many entries run are remembered.
const recentKept = 20

// readRecent reads the keys of entries run, newest first; a file not
// there yet is none.
func readRecent(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the recent commands: %w", err)
	}
	var keys []string
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, fmt.Errorf("reading the recent commands: %w", err)
	}
	return keys, nil
}

// writeRecent saves the keys of entries run.
func writeRecent(path string, keys []string) error {
	data, err := json.MarshalIndent(keys, "", "\t")
	if err != nil {
		return fmt.Errorf("saving the recent commands: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("saving the recent commands: %w", err)
	}
	if err := atomicfile.Write(path, data, 0o644); err != nil {
		return fmt.Errorf("saving the recent commands: %w", err)
	}
	return nil
}

// remember puts key first, once, keeping recentKept.
func remember(keys []string, key string) []string {
	kept := []string{key}
	for _, earlier := range keys {
		if earlier != key && len(kept) < recentKept {
			kept = append(kept, earlier)
		}
	}
	return kept
}

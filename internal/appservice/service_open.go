package appservice

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Open creates an independent file-backed Service. It never publishes or
// replaces DefaultService; reopening preserves durable data, not process-local
// grant/actor/selection custody. Call Close before opening the same directory.
func Open(dataDir string) (*Service, error) {
	if dataDir == "" || len(dataDir) > maxDefaultStoreDataDirBytes || !utf8.ValidString(dataDir) ||
		strings.TrimSpace(dataDir) != dataDir || !filepath.IsAbs(dataDir) || filepath.Clean(dataDir) != dataDir {
		return nil, fmt.Errorf("open: data_dir must be a clean absolute path")
	}
	for _, value := range dataDir {
		if unicode.IsControl(value) {
			return nil, fmt.Errorf("open: data_dir contains a control character")
		}
	}
	store, err := newFileStore(dataDir)
	if err != nil {
		return nil, err
	}
	return newServiceWithStore(store), nil
}

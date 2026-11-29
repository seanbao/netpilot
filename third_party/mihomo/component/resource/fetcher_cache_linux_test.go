package resource

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"golang.org/x/sys/unix"
)

// Count real opens of the cache inode. Alternating OPEN and CLOSE events
// prevent identical adjacent inotify events from being coalesced.
func TestWarmCandidateReadsCacheFileOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules")
	if err := os.WriteFile(path, []byte("cached rules"), 0600); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if _, err := unix.InotifyAddWatch(fd, path, unix.IN_OPEN|unix.IN_CLOSE_NOWRITE); err != nil {
		t.Fatal(err)
	}
	f := NewFetcher("rules", 0, NewFileVehicle(path), nil, func(b []byte) (string, error) { return string(b), nil }, nil)
	defer f.Close()
	f.BindEffects(new(ruleauthority.ProviderOwner), ruleauthority.Rules, "", nil)
	result, err := f.Initial()
	if err != nil || result != "cached rules" {
		t.Fatal(result, err)
	}
	var data [4096]byte
	n, err := unix.Read(fd, data[:])
	if err != nil || n != 2*unix.SizeofInotifyEvent {
		t.Fatalf("cache opens/closes produced %d bytes, want one pair: %v", n, err)
	}
}

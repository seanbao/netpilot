//go:build linux && !android

package desktophost

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// gsettings get prints an effective GVariant. Check the writable layer
// separately so an explicitly pinned default survives a set/reset cycle.
func gnomeUserValuePresent(ctx context.Context, schema, key, effective string) (bool, error) {
	group := strings.ReplaceAll(strings.TrimPrefix(schema, "org.gnome."), ".", "/")
	switch os.Getenv("GSETTINGS_BACKEND") {
	case "keyfile":
		dir, err := os.UserConfigDir()
		if err != nil {
			return false, err
		}
		f, err := os.Open(filepath.Join(dir, "glib-2.0", "settings", "keyfile"))
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 4096), maxLegacyProxyJournalBytes)
		inGroup := false
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(line, "[") {
				inGroup = line == "["+group+"]"
			} else if k, _, ok := strings.Cut(line, "="); inGroup && ok && strings.TrimSpace(k) == key {
				return true, nil
			}
		}
		return false, scanner.Err()
	case "", "dconf":
		db, err := dconfUserDatabase()
		if err != nil {
			return false, err
		}
		cmd := exec.CommandContext(ctx, "dconf", "read", "/"+group+"/"+key)
		cmd.Env = append(os.Environ(), "DCONF_PROFILE=/dev/stdin")
		cmd.Stdin = strings.NewReader(db + "\n")
		b, err := cmd.CombinedOutput()
		if err != nil || len(b) == 0 {
			return false, err
		}
		if strings.TrimSuffix(string(b), "\n") != effective {
			return false, errors.New("GNOME proxy setting changed or is locked")
		}
		return true, nil
	default:
		return false, errors.New("unrecognized GNOME settings backend")
	}
}

// Read only the first (writable) database of the active dconf profile.
// Administrator databases may supply the very same value as a user override.
func dconfUserDatabase() (string, error) {
	mandatory := filepath.Join("/run/dconf/user", strconv.Itoa(os.Getuid()))
	name := os.Getenv("DCONF_PROFILE")
	var paths []string
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); name == "" && runtime != "" {
		paths = append(paths, filepath.Join(runtime, "dconf/profile"))
	}
	if filepath.IsAbs(name) {
		paths = append(paths, name)
	} else {
		profile := name
		if profile == "" {
			profile = "user"
		}
		dirs := os.Getenv("XDG_DATA_DIRS")
		if dirs == "" {
			dirs = "/usr/local/share:/usr/share"
		}
		for _, dir := range append([]string{"/etc"}, filepath.SplitList(dirs)...) {
			paths = append(paths, filepath.Join(dir, "dconf/profile", profile))
		}
	}
	for _, path := range append([]string{mandatory}, paths...) {
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		var db string
		for line := range strings.SplitSeq(string(data), "\n") {
			line, _, _ = strings.Cut(line, "#")
			if line = strings.TrimSpace(line); line == "" {
				continue
			}
			if db != "" {
				if path == mandatory {
					return "", errors.New("cannot isolate the mandatory dconf user database")
				}
				break
			}
			db = line
		}
		if strings.HasPrefix(db, "user-db:") || strings.HasPrefix(db, "service-db:") {
			return db, nil
		}
		return "", errors.New("dconf profile has no writable user database")
	}
	if name != "" {
		return "", errors.New("dconf profile is missing")
	}
	return "user-db:user", nil
}

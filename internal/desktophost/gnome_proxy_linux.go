//go:build linux && !android

package desktophost

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var gsettingsArrayEntry = regexp.MustCompile(gsettingsString)

func (nativeProxy) mergeIgnoreHosts(existing, required string) (string, error) {
	seen := make(map[string]bool)
	var merged []string
	for _, list := range []string{existing, required} {
		if !validGSettingsValue(gnomeIgnoreHostsKey, list) {
			return "", errors.New("invalid GNOME bypass list")
		}
		// gsettings prints each value canonically. Keep its original quoted
		// literal, including escaped characters and commas inside a hostname.
		for _, entry := range gsettingsArrayEntry.FindAllString(list, -1) {
			host := strings.ToLower(entry[1 : len(entry)-1])
			if !seen[host] {
				seen[host] = true
				merged = append(merged, entry)
			}
		}
	}
	return "[" + strings.Join(merged, ", ") + "]", nil
}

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
		path := "/" + group + "/"
		cmd := exec.CommandContext(ctx, "dconf", "read", path+key)
		if errors.Is(cmd.Err, exec.ErrNotFound) {
			return gsettingsUserValuePresent(ctx, db, path, key, effective)
		}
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

//go:generate glib-compile-schemas --strict gsettings
//go:embed gsettings/gschemas.compiled
var proxyProbeSchema []byte

// The CLI only exposes effective values. Read the isolated user database
// through a relocatable schema with a distinct default, so even an explicitly
// pinned default is distinguishable from inheritance. Ship the compiled schema
// in the daemon so a headless installation needs only the gsettings CLI.
func gsettingsUserValuePresent(ctx context.Context, db, path, key, effective string) (bool, error) {
	probe, fallback := "app.netpilot.ProxyUserValue", "''"
	switch key {
	case "mode": // "none", "manual" or "auto"
	case "host":
		if effective == fallback {
			probe, fallback = probe+".Nonempty", "'netpilot'"
		}
	case "port":
		fallback = "-1" // Outside the proxy port schema's range.
	case "ignore-hosts":
		fallback = "@as []"
		if effective == fallback {
			probe, fallback = probe+".Nonempty", "['netpilot']"
		}
	default:
		return false, errors.New("unknown GSettings proxy key")
	}
	dir, err := os.MkdirTemp("", "netpilot-gsettings-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "gschemas.compiled"), proxyProbeSchema, 0600); err != nil {
		return false, err
	}
	cmd := exec.CommandContext(ctx, "gsettings", "--schemadir", dir, "get", probe+":"+path, key)
	cmd.Env = append(os.Environ(), "DCONF_PROFILE=/dev/stdin")
	cmd.Stdin = strings.NewReader(db + "\n")
	b, err := cmd.Output()
	if err != nil {
		return false, err
	}
	switch strings.TrimSuffix(string(b), "\n") {
	case fallback:
		return false, nil
	case effective:
		return true, nil
	default:
		return false, errors.New("GNOME proxy setting changed or is locked")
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

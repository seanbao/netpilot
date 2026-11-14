//go:build linux && !android

package desktophost

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const loginEntryName = "app.netpilot.NetPilot.desktop"

func (h *Coordinator) protocolHandlers(*bool) (protocolStatus, error) {
	return protocolStatus{}, unsupported()
}

func checkLoginExecutable(path string) error {
	dir, err := openDesktopDir(filepath.Dir(path), false, loginExecutableDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	f, err := dir.open(filepath.Base(path), unix.O_PATH)
	if err != nil {
		return err
	}
	defer f.Close()
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Mode&0022 != 0 ||
		(st.Uid != 0 && st.Uid != uint32(os.Geteuid())) {
		return errors.New("expected a protected desktop executable owned by the current user or root")
	}
	pinned := "/proc/self/fd/" + strconv.FormatUint(uint64(f.Fd()), 10)
	return unix.Faccessat(unix.AT_FDCWD, pinned, unix.X_OK, unix.AT_EACCESS)
}

func desktopExec(path string) (string, error) {
	if strings.Contains(path, "=") {
		return "", errors.New("desktop Exec paths cannot contain an equals sign")
	}
	// Desktop Entry string unescaping precedes Exec argument unquoting and
	// field-code expansion. Preserve the executable as a single literal word.
	arg := strings.ReplaceAll(path, "%", "%%")
	if strings.ContainsAny(path, " \t\n\"'\\><~|&;$*?#()`") {
		arg = `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "$", `\\$`, "`", "\\\\`").Replace(arg) + `"`
	}
	if strings.Contains(path, "%") {
		// GDesktopAppInfo looks up argv[0] before expanding literal %%.
		// Pass this exceptional path as one argument, without a shell.
		return "/usr/bin/env -- " + arg, nil
	}
	return arg, nil
}

func platformLaunchAtLogin(path string, enabled *bool) (bool, error) {
	config, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(config) || slices.Contains(strings.Split(config, "/"), "..") {
		return false, errors.New("expected an absolute XDG configuration directory without traversal")
	}
	enabling := enabled != nil && *enabled
	var command string
	if enabling {
		command, err = desktopExec(path)
		if err != nil {
			return false, err
		}
	}
	dir, err := openDesktopDir(filepath.Join(config, "autostart"), enabling, loginConfigDir)
	if errors.Is(err, os.ErrNotExist) && (enabled == nil || !*enabled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer dir.Close()
	active, existing, err := readLoginEntry(dir, command)
	if err != nil || enabled == nil || (enabling && active) {
		return active, err
	}
	if *enabled {
		entry := "[Desktop Entry]\nType=Application\nName=NetPilot\nExec=" + command + "\nX-GNOME-Autostart-enabled=true\n"
		_, err = dir.publish(loginEntryName, []byte(entry))
	} else if existing != nil {
		if err = dir.removeSame(loginEntryName, existing); err == nil {
			err = dir.sync()
		}
	}
	if err != nil {
		return false, err
	}
	active, _, err = readLoginEntry(dir, command)
	return active, err
}

func readLoginEntry(dir *privateDir, command string) (bool, os.FileInfo, error) {
	f, err := dir.openUserFile(loginEntryName, unix.O_RDONLY, false)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, nil, err
	}
	data, err := readLimited(f, 64<<10)
	if err != nil {
		return false, nil, err
	}
	var inEntry bool
	keys := make(map[string]string)
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
		} else if key, value, ok := strings.Cut(line, "="); inEntry && ok {
			keys[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	// Preserve an existing minimized login for this executable when re-enabled.
	exec := strings.TrimSuffix(keys["Exec"], " --minimized")
	matches := exec != "" && (command == "" || exec == command ||
		(!strings.ContainsAny(command, ` "`) && exec == `"`+command+`"`))
	return keys["Type"] == "Application" && matches &&
		keys["Hidden"] != "true" && keys["X-GNOME-Autostart-enabled"] != "false", info, nil
}

package desktophost

import (
	"errors"
	"os"

	"golang.org/x/sys/windows/registry"
)

const loginRunKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func checkLoginExecutable(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected a regular desktop executable")
	}
	return nil
}

func platformLaunchAtLogin(path string, enabled *bool) (bool, error) {
	return windowsLaunchAtLogin(loginRunKey, path, enabled)
}

func windowsLaunchAtLogin(subkey, path string, enabled *bool) (bool, error) {
	var key registry.Key
	var err error
	access := uint32(registry.QUERY_VALUE)
	if enabled != nil {
		access |= registry.SET_VALUE
	}
	if enabled != nil && *enabled {
		key, _, err = registry.CreateKey(registry.CURRENT_USER, subkey, access)
	} else {
		key, err = registry.OpenKey(registry.CURRENT_USER, subkey, access)
	}
	if errors.Is(err, registry.ErrNotExist) && (enabled == nil || !*enabled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	if enabled != nil && !*enabled {
		err = key.DeleteValue("NetPilot")
		if errors.Is(err, registry.ErrNotExist) {
			err = nil
		}
		return false, err
	}
	command, err := windowsLoginCommand(path)
	if err != nil {
		if enabled == nil {
			return false, nil
		}
		return false, err
	}
	read := func() (bool, error) {
		value, kind, err := key.GetStringValue("NetPilot")
		if errors.Is(err, registry.ErrNotExist) || errors.Is(err, registry.ErrUnexpectedType) {
			return false, nil
		}
		return err == nil && kind == registry.SZ && matchesWindowsLoginCommand(value, command), err
	}
	active, err := read()
	if err != nil || (enabled == nil && !active) {
		return false, err
	}
	if err := checkLoginExecutable(path); err != nil {
		if enabled == nil && errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if active {
		return true, nil // Preserve an existing --minimized suffix.
	}
	if err := key.SetStringValue("NetPilot", command); err != nil {
		return false, err
	}
	return read()
}

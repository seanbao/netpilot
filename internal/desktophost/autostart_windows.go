package desktophost

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const loginRunKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func platformLaunchAtLogin(path string, enabled *bool) (bool, error) {
	return windowsLaunchAtLogin(loginRunKey, path, enabled)
}

func windowsLaunchAtLogin(subkey, path string, enabled *bool) (bool, error) {
	command, err := windowsLoginCommand(path)
	if err != nil {
		return false, err
	}
	var key registry.Key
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
	if enabled != nil {
		if *enabled {
			err = key.SetStringValue("NetPilot", command)
		} else {
			err = key.DeleteValue("NetPilot")
		}
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			return false, err
		}
	}
	value, kind, err := key.GetStringValue("NetPilot")
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return err == nil && kind == registry.SZ && strings.EqualFold(value, command), err
}

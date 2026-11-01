package desktophost

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const protocolCommandKey = `shell\open\command`

var (
	ktm                = windows.NewLazySystemDLL("ktmw32.dll")
	createTransaction  = ktm.NewProc("CreateTransaction")
	commitTransaction  = ktm.NewProc("CommitTransaction")
	advapi             = windows.NewLazySystemDLL("advapi32.dll")
	openTransacted     = advapi.NewProc("RegOpenKeyTransactedW")
	createTransacted   = advapi.NewProc("RegCreateKeyTransactedW")
	deleteTransacted   = advapi.NewProc("RegDeleteKeyTransactedW")
	notifyAssociations = windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify")
)

func (h *Coordinator) protocolHandlers(enabled *bool) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	path, err := h.guiExecutable()
	if err != nil {
		return false, err
	}
	return windowsProtocolHandlers(`Software\Classes`, path, enabled)
}

// Both schemes change in one transaction. A competing registration conflicts
// with our ownership check and deletion, and a failure rolls back both schemes.
type protocolTransaction uintptr

func (tx protocolTransaction) open(path string, create bool) (registry.Key, bool, error) {
	if tx == 0 {
		k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.READ)
		return k, err == nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, false, err
	}
	const access = registry.READ | registry.SET_VALUE
	var key registry.Key
	var code uintptr
	existing := true
	if create {
		var disposition uint32
		code, _, _ = createTransacted.Call(uintptr(registry.CURRENT_USER), uintptr(unsafe.Pointer(name)), 0, 0, 0, access, 0,
			uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&disposition)), uintptr(tx), 0)
		const regOpenedExistingKey = 2
		existing = disposition == regOpenedExistingKey
	} else {
		code, _, _ = openTransacted.Call(uintptr(registry.CURRENT_USER), uintptr(unsafe.Pointer(name)), 0, access,
			uintptr(unsafe.Pointer(&key)), uintptr(tx), 0)
	}
	if code != 0 {
		return 0, false, syscall.Errno(code)
	}
	return key, existing, nil
}

func protocolString(key registry.Key, name string) (string, bool, error) {
	value, kind, err := key.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) || errors.Is(err, registry.ErrUnexpectedType) {
		return "", false, nil
	}
	return value, kind == registry.SZ, err
}

var errProtocolInUse = errors.New("protocol belongs to another application")

func (tx protocolTransaction) scheme(path, command string, enabled *bool) (bool, error) {
	install := enabled != nil && *enabled
	root, existed, err := tx.open(path, install)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer root.Close()
	marker, isString, err := protocolString(root, "URL Protocol")
	if err != nil {
		return false, err
	}
	registered := isString && marker == ""

	// An existing scheme with no matching command is reserved by its owner.
	key, _, err := tx.open(path+`\`+protocolCommandKey, install && !existed)
	if errors.Is(err, registry.ErrNotExist) {
		if install {
			return false, errProtocolInUse
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	value, valid, err := protocolString(key, "")
	if err != nil {
		return false, err
	}
	owned := valid && strings.EqualFold(value, command)
	if enabled == nil {
		return owned && registered, nil
	}
	if install {
		if existed && !owned {
			return false, errProtocolInUse
		}
		if !owned {
			if err := key.SetStringValue("", command); err != nil {
				return false, err
			}
		}
		return true, root.SetStringValue("URL Protocol", "")
	}
	if !owned {
		return false, nil
	}
	if registered {
		if err := root.DeleteValue("URL Protocol"); err != nil {
			return false, err
		}
	}
	return true, key.DeleteValue("")
}

// Remove only the empty command hierarchy. Keep other verbs, values and icons.
func (tx protocolTransaction) prune(path string) error {
	for _, suffix := range [...]string{`\shell\open\command`, `\shell\open`, `\shell`, ""} {
		key, _, err := tx.open(path+suffix, false)
		if err != nil {
			return err
		}
		info, err := key.Stat()
		key.Close()
		if err != nil || info.SubKeyCount != 0 || info.ValueCount != 0 {
			return err
		}
		name, err := windows.UTF16PtrFromString(path + suffix)
		if err != nil {
			return err
		}
		code, _, _ := deleteTransacted.Call(uintptr(registry.CURRENT_USER), uintptr(unsafe.Pointer(name)), 0, 0, uintptr(tx), 0)
		if code != 0 {
			return syscall.Errno(code)
		}
	}
	return nil
}

func windowsProtocolHandlers(classes, exe string, enabled *bool) (bool, error) {
	// Explorer substitutes percent placeholders throughout a protocol command,
	// including inside quotes. Such an install path cannot be bound literally.
	if enabled != nil && *enabled && strings.Contains(exe, "%") {
		return false, errors.New("protocol executable path contains a shell placeholder")
	}
	quoted, err := quotedWindowsExecutable(exe)
	if err != nil {
		return false, err
	}
	if enabled == nil || *enabled {
		if err := checkLoginExecutable(exe); err != nil {
			if enabled == nil && errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
	}
	command := quoted + ` "%1"`
	paths := [...]string{classes + `\netpilot`, classes + `\clash`}
	if enabled != nil {
		handle, _, err := createTransaction.Call(0, 0, 0, 0, 0, 0, 0)
		if windows.Handle(handle) == windows.InvalidHandle {
			return false, err
		}
		// Closing the last handle aborts an uncommitted transaction.
		defer windows.CloseHandle(windows.Handle(handle))
		tx := protocolTransaction(handle)
		for _, path := range paths {
			owned, err := tx.scheme(path, command, enabled)
			if err != nil {
				return false, err
			}
			if !*enabled && owned {
				if err := tx.prune(path); err != nil {
					return false, err
				}
			}
		}
		if ok, _, err := commitTransaction.Call(handle); ok == 0 {
			return false, err
		}
		notifyAssociations.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED
	}
	allRegistered := true
	for _, path := range paths {
		registered, err := protocolTransaction(0).scheme(path, command, nil)
		if err != nil {
			return false, err
		}
		if enabled != nil && registered != *enabled {
			return false, errors.New("protocol registration did not match the requested setting")
		}
		allRegistered = allRegistered && registered
	}
	return allRegistered, nil
}

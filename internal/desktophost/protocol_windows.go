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
const urlAssociations = `Software\Microsoft\Windows\Shell\Associations\UrlAssociations`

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

func (h *Coordinator) protocolHandlers(enabled *bool) (protocolStatus, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	path, err := h.guiExecutable()
	if err != nil {
		return protocolStatus{}, err
	}
	return windowsProtocolHandlers(registry.LOCAL_MACHINE, `Software\Classes`, urlAssociations, path, enabled)
}

// Both schemes change in one transaction. A competing registration conflicts
// with our ownership check and deletion, and a failure rolls back both schemes.
type protocolTransaction uintptr

func (tx protocolTransaction) open(hive registry.Key, path string, access uint32, create bool) (registry.Key, bool, error) {
	if tx == 0 {
		k, err := registry.OpenKey(hive, path, access)
		return k, err == nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, false, err
	}
	var key registry.Key
	var code uintptr
	existing := true
	if create {
		var disposition uint32
		code, _, _ = createTransacted.Call(uintptr(hive), uintptr(unsafe.Pointer(name)), 0, 0, 0, uintptr(access), 0,
			uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&disposition)), uintptr(tx), 0)
		const regOpenedExistingKey = 2
		existing = disposition == regOpenedExistingKey
	} else {
		code, _, _ = openTransacted.Call(uintptr(hive), uintptr(unsafe.Pointer(name)), 0, uintptr(access),
			uintptr(unsafe.Pointer(&key)), uintptr(tx), 0)
	}
	if code != 0 {
		return 0, false, syscall.Errno(code)
	}
	return key, existing, nil
}

func protocolString(key registry.Key, name string) (string, bool, error) {
	value, kind, err := key.GetStringValue(name)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, registry.ErrUnexpectedType) {
		return "", false, nil
	}
	return value, kind == registry.SZ, err
}

func (tx protocolTransaction) inspect(hive registry.Key, path, command string) (schemeClaim, error) {
	root, _, err := tx.open(hive, path, registry.READ, false)
	if errors.Is(err, os.ErrNotExist) {
		return schemeClaim{}, nil
	}
	if err != nil {
		return schemeClaim{}, err
	}
	defer root.Close()
	claim := schemeClaim{exists: true}
	marker, valid, err := protocolString(root, "URL Protocol")
	if err != nil {
		return claim, err
	}
	key, _, err := tx.open(hive, path+`\`+protocolCommandKey, registry.READ, false)
	if errors.Is(err, os.ErrNotExist) {
		return claim, nil
	}
	if err != nil {
		return claim, err
	}
	defer key.Close()
	value, isString, err := protocolString(key, "")
	claim.ours = isString && strings.EqualFold(value, command)
	claim.registered = claim.ours && valid && marker == ""
	return claim, err
}

func (tx protocolTransaction) userChoice(associations, scheme string) (string, error) {
	key, _, err := tx.open(registry.CURRENT_USER, associations+`\`+scheme+`\UserChoice`, registry.QUERY_VALUE, false)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer key.Close()
	progID, _, err := key.GetStringValue("ProgId")
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return progID, err
}

func (tx protocolTransaction) update(path, command string, enabled, wasOwned bool) error {
	const access = registry.READ | registry.SET_VALUE
	root, existed, err := tx.open(registry.CURRENT_USER, path, access, enabled)
	if err != nil {
		return err
	}
	defer root.Close()
	if existed != wasOwned {
		return errProtocolInUse
	}
	key, _, err := tx.open(registry.CURRENT_USER, path+`\`+protocolCommandKey, access, enabled)
	if err != nil {
		return err
	}
	defer key.Close()
	if wasOwned {
		value, valid, err := protocolString(key, "")
		if err != nil {
			return err
		}
		if !valid || !strings.EqualFold(value, command) {
			return errProtocolInUse
		}
	}
	if enabled {
		if err := key.SetStringValue("", command); err != nil {
			return err
		}
		return root.SetStringValue("URL Protocol", "")
	}
	if marker, valid, err := protocolString(root, "URL Protocol"); err != nil {
		return err
	} else if valid && marker == "" {
		if err := root.DeleteValue("URL Protocol"); err != nil {
			return err
		}
	}
	return key.DeleteValue("")
}

// Remove only the empty command hierarchy. Keep other verbs, values and icons.
func (tx protocolTransaction) prune(path string) error {
	for _, suffix := range [...]string{`\shell\open\command`, `\shell\open`, `\shell`, ""} {
		key, _, err := tx.open(registry.CURRENT_USER, path+suffix, registry.READ, false)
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

func windowsProtocolHandlers(machine registry.Key, classes, associations, exe string, enabled *bool) (protocolStatus, error) {
	var status protocolStatus
	if enabled != nil && *enabled && strings.Contains(exe, "%") {
		return status, errors.New("protocol executable path contains a shell placeholder")
	}
	quoted, err := quotedWindowsExecutable(exe)
	if err != nil {
		return status, err
	}
	if enabled != nil && *enabled {
		if err := checkLoginExecutable(exe); err != nil {
			return status, err
		}
	}
	command := quoted + ` "%1"`
	read := func(tx protocolTransaction) (protocolStatus, error) {
		return inspectProtocols(func(scheme string, system bool) (schemeClaim, error) {
			hive := registry.CURRENT_USER
			if system {
				hive = machine
			}
			return tx.inspect(hive, classes+`\`+scheme, command)
		}, func(scheme string) (string, error) {
			return tx.userChoice(associations, scheme)
		})
	}
	if enabled == nil {
		return read(0)
	}
	// LazyProc.Call panics on a missing export. Resolve the whole write path
	// before creating a transaction, while keeping read-only inspection usable.
	for _, api := range []*windows.LazyProc{createTransaction, commitTransaction, openTransacted, createTransacted, deleteTransacted, notifyAssociations} {
		if err := api.Find(); err != nil {
			return status, err
		}
	}
	handle, _, err := createTransaction.Call(0, 0, 0, 0, 0, 0, 0)
	if windows.Handle(handle) == windows.InvalidHandle || handle == 0 {
		return status, err
	}
	// Closing the last handle aborts an uncommitted transaction.
	defer windows.CloseHandle(windows.Handle(handle))
	tx := protocolTransaction(handle)
	status, err = read(tx)
	if err != nil {
		return status, err
	}
	if *enabled && (status.NetPilot.registrationBlocked || status.Clash.registrationBlocked) {
		return status, errProtocolInUse
	}
	for _, scheme := range []struct {
		name  string
		state schemeOwnership
	}{
		{"netpilot", status.NetPilot}, {"clash", status.Clash},
	} {
		path := classes + `\` + scheme.name
		if !*enabled && !scheme.state.Owned {
			continue
		}
		if err := tx.update(path, command, *enabled, scheme.state.Owned); err != nil {
			return status, err
		}
		if !*enabled {
			if err := tx.prune(path); err != nil {
				return status, err
			}
		}
	}
	if ok, _, err := commitTransaction.Call(handle); ok == 0 {
		return status, err
	}
	notifyAssociations.Call(0x08000000, 0, 0, 0)
	status, err = read(0)
	if err == nil && ((*enabled && !status.allOwned()) || (!*enabled && (status.NetPilot.Owned || status.Clash.Owned))) {
		err = errors.New("protocol registration did not match the requested setting")
	}
	return status, err
}

//go:build windows

package desktophost

import (
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestWindowsLoginRunValue(t *testing.T) {
	// Exercise the real registry without touching the user's startup list.
	subkey := `Software\NetPilotTest-` + randomHex(10)
	t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, subkey) })
	exe := filepath.Join(t.TempDir(), "NetPilot 应用.exe")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	on, off := true, false
	check := func(value *bool, want bool) {
		t.Helper()
		if got, err := windowsLaunchAtLogin(subkey, exe, value); err != nil || got != want {
			t.Fatalf("Run value = %v, %v; want %v", got, err, want)
		}
	}
	check(nil, false)
	check(&off, false)
	check(&on, true)
	key, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	cmd, kind, err := key.GetStringValue("NetPilot")
	if err != nil || kind != registry.SZ || cmd != `"`+exe+`"` {
		t.Fatal("incorrect Run command", cmd, err)
	}
	args, err := windows.DecomposeCommandLine(cmd)
	if err != nil || len(args) != 1 || args[0] != exe {
		t.Fatal("Run command does not round trip", args, err)
	}
	check(nil, true)
	if err := key.SetStringValue("NetPilot", cmd+" --minimized"); err != nil {
		t.Fatal(err)
	}
	check(nil, true)
	check(&on, true)
	if got, _, err := key.GetStringValue("NetPilot"); err != nil || got != cmd+" --minimized" {
		t.Fatal("re-enabling lost the minimized preference", got, err)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	check(nil, false)
	if err := key.SetStringValue("Other", "untouched"); err != nil {
		t.Fatal(err)
	}
	// A moved installation can still remove the stale reserved entry.
	exe = filepath.Join(t.TempDir(), "NetPilot.exe")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	check(nil, false)
	exe = `C:\` + strings.Repeat("directory\\", 32) + "netpilot.exe"
	check(nil, false)
	check(&off, false)
	check(nil, false)
	if _, _, err := key.GetStringValue("NetPilot"); err != registry.ErrNotExist {
		t.Fatal("disabled value still exists", err)
	}
	if other, _, err := key.GetStringValue("Other"); err != nil || other != "untouched" {
		t.Fatal("unrelated startup entry changed", err)
	}
}

// Use the native registry operations on an isolated key, without broadcasting
// a change to the user's actual Internet Settings.
type testWindowsProxy struct{ nativeProxy }

func (testWindowsProxy) notify() error { return nil }

type testConnection struct {
	mode                uint32
	server, bypass, pac string
}

func (c *testConnection) flags() (uint32, error) { return c.mode, nil }
func (c *testConnection) set(flags uint32, server, bypass, pac string) error {
	*c = testConnection{flags, server, bypass, pac}
	return nil
}

func TestWindowsProxyPACRecovery(t *testing.T) {
	const pac = "AutoConfigURL"
	for _, scenario := range []string{"absent", "url", "expandable", "user-edit", "replacement", "legacy", "legacy-with-pac"} {
		t.Run(scenario, func(t *testing.T) {
			subkey := `Software\NetPilotTest-` + randomHex(10)
			key, _, err := registry.CreateKey(registry.CURRENT_USER, subkey, registry.ALL_ACCESS)
			if err != nil {
				t.Fatal(err)
			}
			key.Close()
			t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, subkey) })
			ctx := t.Context()
			flags := uint32(1 | 4 | 8) // Direct, explicit PAC and WPAD.
			if scenario == "absent" {
				flags = 1 | 8
			}
			connection := &testConnection{mode: flags}
			backend := testWindowsProxy{nativeProxy{subkey, connection}}
			p := systemProxy{backend: backend, journal: filepath.Join(privateTestDir(t), "journal")}
			address := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8000}
			before := proxyValue{Key: pac, Value: "https://example.invalid/prior.pac", Kind: registry.SZ, Present: true}
			switch scenario {
			case "absent":
				before = proxyValue{Key: pac}
			case "expandable":
				before.Kind, before.Value = registry.EXPAND_SZ, `%USERPROFILE%\proxy.pac`
			}
			write := func(v proxyValue) {
				t.Helper()
				if err := backend.write(ctx, v); err != nil {
					t.Fatal(err)
				}
			}
			check := func(want proxyValue) {
				t.Helper()
				if got, err := backend.read(ctx, want.Key); err != nil || got != want {
					t.Fatalf("read %s = %+v, %v; want %+v", want.Key, got, err, want)
				}
			}
			write(before)
			disabled := proxyValue{Key: "ProxyEnable", Value: "0", Kind: registry.DWORD, Present: true}
			write(disabled)
			if strings.HasPrefix(scenario, "legacy") {
				// Neither previous journal format owned automatic discovery.
				n := 3
				if scenario == "legacy-with-pac" {
					n = 4
				}
				var legacy []proxyChange
				for _, applied := range backend.settings(address)[:n] {
					original, err := backend.read(ctx, applied.Key)
					if err != nil {
						t.Fatal(err)
					}
					legacy = append(legacy, proxyChange{original, applied})
					write(applied)
				}
				data, err := json.Marshal(legacy)
				if err != nil {
					t.Fatal(err)
				}
				if err := atomicPrivateWrite(p.journal, data); err != nil {
					t.Fatal(err)
				}
				if err := p.restore(); err != nil || connection.mode != flags {
					t.Fatal("legacy recovery changed unowned flags", err)
				}
			}
			if err := p.enable(ctx, address); err != nil {
				t.Fatal(err)
			}
			check(proxyValue{Key: pac})
			check(proxyValue{Key: "ProxyEnable", Value: "1", Kind: registry.DWORD, Present: true})
			changes, err := p.recoveryChanges()
			if err != nil || len(changes) != 5 || changes[3] != (proxyChange{before, proxyValue{Key: pac}}) ||
				changes[4].Before.Value != strconv.FormatUint(uint64(flags), 10) ||
				changes[4].Applied.Value != "3" || connection.mode != 3 || connection.pac != "" || connection.server != address.String() {
				t.Fatal("PAC was not journaled", changes, err)
			}
			if scenario == "user-edit" {
				flags = 1 | 8
				connection.mode = flags
				before.Value = "https://example.invalid/updated.pac"
				write(before)
			}
			if scenario == "replacement" {
				replacement := proxyValue{Key: "ProxyServer", Value: "replacement.example:8080", Kind: registry.SZ, Present: true}
				write(replacement)
				if err := p.restore(); err != nil {
					t.Fatal(err)
				}
				check(replacement)
				check(proxyValue{Key: "ProxyEnable", Value: "1", Kind: registry.DWORD, Present: true})
				check(before)
				if connection.mode != 3 || connection.server != replacement.Value || connection.pac != before.Value {
					t.Fatal("replacement per-connection proxy disabled", connection)
				}
				return
			}
			if err := p.restore(); err != nil {
				t.Fatal(err)
			}
			check(before)
			check(disabled)
			if connection.mode != flags || connection.pac != before.Value || connection.server != "" {
				t.Fatal("per-connection settings not restored", connection)
			}
		})
	}
}

func TestWindowsMissingIntegrationAPIsFailBeforeAnyWrite(t *testing.T) {
	// Do not touch the machine's actual settings, even on a native desktop.
	open, query, set := openTransacted, internetQueryOption, internetSetOption
	t.Cleanup(func() {
		openTransacted, internetQueryOption, internetSetOption = open, query, set
	})
	missing := advapi.NewProc("NetPilotMissingProcedureForTest")
	openTransacted, internetQueryOption, internetSetOption = missing, missing, missing
	exe := filepath.Join(t.TempDir(), "NetPilot.exe")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	classes := `Software\NetPilotTest-` + randomHex(10)
	check := func(enabled *bool) error {
		_, err := windowsProtocolHandlers(registry.LOCAL_MACHINE, classes, classes+`\Choices`, exe, enabled)
		return err
	}
	if err := check(nil); err != nil {
		t.Fatal("registration inspection should not require write APIs", err)
	}
	for _, enabled := range []bool{true, false} {
		if check(&enabled) == nil {
			t.Fatal("registration claimed success without transactional APIs")
		}
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, classes, registry.READ); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			k.Close()
		}
		t.Fatal("registration touched the registry", err)
	}
	backend, available := desktopProxyBackend()
	if available {
		t.Fatal("system proxy was advertised without WinINet")
	}
	if _, err := (systemWinInet{}).flags(); err == nil {
		t.Fatal("proxy read succeeded without WinINet")
	}
	if (systemWinInet{}).set(0, "", "", "") == nil || backend.notify() == nil {
		t.Fatal("proxy write succeeded without WinINet")
	}
}

func TestWindowsProtocolRegistrationOwnership(t *testing.T) {
	classes := `Software\NetPilotTest-` + randomHex(10)
	exe := filepath.Join(t.TempDir(), "NetPilot 应用.exe")
	on, off := true, false
	if _, err := windowsProtocolHandlers(registry.LOCAL_MACHINE, classes, classes+`\Choices`, exe, &on); err == nil {
		t.Fatal("registered a missing executable")
	}
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	check := func(enable *bool, want bool) {
		t.Helper()
		if got, err := windowsProtocolHandlers(registry.LOCAL_MACHINE, classes, classes+`\Choices`, exe, enable); err != nil || got.allOwned() != want {
			t.Fatalf("registered = %v, %v; want %v", got, err, want)
		}
	}
	check(nil, false)
	unsafePath := filepath.Join(t.TempDir(), "NetPilot-%1.exe")
	if err := os.WriteFile(unsafePath, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := windowsProtocolHandlers(registry.LOCAL_MACHINE, classes, classes+`\Choices`, unsafePath, &on); err == nil {
		t.Fatal("registered an executable path subject to shell expansion")
	}
	check(&on, true)
	check(nil, true)
	clash := classes + `\clash`
	key, err := registry.OpenKey(registry.CURRENT_USER, clash+`\`+protocolCommandKey, registry.READ|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if key != 0 {
			key.Close()
		}
	}()
	command, _, err := key.GetStringValue("")
	if err != nil || command != `"`+exe+`" "%1"` {
		t.Fatal(command, err)
	}
	const foreign = `"C:\Other App\app.exe" "%1"`
	if err := key.SetStringValue("", foreign); err != nil {
		t.Fatal(err)
	}
	check(nil, false)
	check(&off, false)
	if current, _, err := key.GetStringValue(""); err != nil || current != foreign {
		t.Fatal("foreign handler changed", err)
	}
	if _, err := windowsProtocolHandlers(registry.LOCAL_MACHINE, classes, classes+`\Choices`, exe, &on); err == nil {
		t.Fatal("foreign registration replaced")
	}
	if leftover, err := registry.OpenKey(registry.CURRENT_USER, classes+`\netpilot`, registry.READ); !errors.Is(err, registry.ErrNotExist) {
		if err == nil {
			leftover.Close()
		}
		t.Fatal("partial scheme registration", err)
	}
	// The test owns this isolated key. Restore our command to exercise normal removal.
	if err := key.SetStringValue("", command); err != nil {
		t.Fatal(err)
	}
	key.Close()
	key = 0
	check(&on, true)
	check(&off, false)
	check(&off, false)
	if err := registry.DeleteKey(registry.CURRENT_USER, classes); err != nil {
		t.Fatal("scheme keys were left behind", err)
	}
}

// The machine hive is backed by a second temporary HKCU key so this exercises
// the native transactional operations without changing any system association.
func TestWindowsProtocolMachineConflict(t *testing.T) {
	base := `Software\NetPilotTest-` + randomHex(10)
	machine, _, err := registry.CreateKey(registry.CURRENT_USER, base, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer machine.Close()
	classes := `NetPilotTest-` + randomHex(10)
	exe := filepath.Join(t.TempDir(), "NetPilot.exe")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	on, off := true, false
	foreign := `"C:\Other App\app.exe" "%1"`
	machineCommand := classes + `\clash\` + protocolCommandKey
	key, _, err := registry.CreateKey(machine, machineCommand, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	if err := key.SetStringValue("", foreign); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, suffix := range []string{`\clash\shell\open\command`, `\clash\shell\open`, `\clash\shell`, `\clash`, ""} {
			_ = registry.DeleteKey(registry.CURRENT_USER, base+`\`+classes+suffix)
		}
		_ = registry.DeleteKey(registry.CURRENT_USER, base)
		_ = registry.DeleteKey(registry.CURRENT_USER, classes)
	})
	state, err := windowsProtocolHandlers(machine, classes, classes+`\Choices`, exe, &on)
	if !errors.Is(err, errProtocolInUse) || !state.Clash.Foreign || state.NetPilot.Owned || state.Clash.Owned {
		t.Fatal(state, err)
	}
	// Simulate a prior per-user NetPilot registration while HKLM owns clash.
	userPath := classes + `\netpilot`
	user, _, err := registry.CreateKey(registry.CURRENT_USER, userPath, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	err = user.SetStringValue("URL Protocol", "")
	user.Close()
	if err != nil {
		t.Fatal(err)
	}
	handler, _, err := registry.CreateKey(registry.CURRENT_USER, userPath+`\`+protocolCommandKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	err = handler.SetStringValue("", `"`+exe+`" "%1"`)
	handler.Close()
	if err != nil {
		t.Fatal(err)
	}
	state, err = windowsProtocolHandlers(machine, classes, classes+`\Choices`, exe, nil)
	if err != nil || !state.NetPilot.Owned || state.allOwned() || !state.Clash.Foreign {
		t.Fatal(state, err)
	}
	state, err = windowsProtocolHandlers(machine, classes, classes+`\Choices`, exe, &off)
	if err != nil || state.NetPilot.Owned || !state.Clash.Foreign {
		t.Fatal(state, err)
	}
	if value, _, err := key.GetStringValue(""); err != nil || value != foreign {
		t.Fatal(value, err)
	}
	if shadow, err := registry.OpenKey(registry.CURRENT_USER, classes+`\clash`, registry.READ); !errors.Is(err, registry.ErrNotExist) {
		if err == nil {
			shadow.Close()
		}
		t.Fatal("machine registration shadowed", err)
	}
	// An older machine handler can coexist with a valid per-user command.
	// Windows selects the latter until the user explicitly chooses another app.
	path := classes + `\clash`
	user, _, err = registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	if err := user.SetStringValue("URL Protocol", ""); err != nil {
		t.Fatal(err)
	}
	user.Close()
	handler, _, err = registry.CreateKey(registry.CURRENT_USER, path+`\`+protocolCommandKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	if err := handler.SetStringValue("", `"`+exe+`" "%1"`); err != nil {
		t.Fatal(err)
	}
	handler.Close()
	choices := classes + `\Choices`
	state, err = windowsProtocolHandlers(machine, classes, choices, exe, &on)
	if err != nil || !state.allOwned() || !state.Clash.Owned || state.Clash.Foreign {
		t.Fatal("owned HKCU handler was hidden by HKLM", state, err)
	}
	choiceKey := choices + `\clash\UserChoice`
	choice, _, err := registry.CreateKey(registry.CURRENT_USER, choiceKey, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer choice.Close()
	t.Cleanup(func() {
		for _, name := range []string{choiceKey, choices + `\clash`, choices} {
			_ = registry.DeleteKey(registry.CURRENT_USER, name)
		}
	})
	if err := choice.SetStringValue("ProgId", "Other.URL"); err != nil {
		t.Fatal(err)
	}
	state, err = windowsProtocolHandlers(machine, classes, choices, exe, &on)
	if !errors.Is(err, errProtocolInUse) || !state.Clash.Foreign || !state.Clash.Owned || state.Clash.Active {
		t.Fatal("foreign UserChoice ignored", state, err)
	}
	state, err = windowsProtocolHandlers(machine, classes, choices, exe, &off)
	if err != nil || state.NetPilot.Owned || state.Clash.Owned || !state.Clash.Foreign {
		t.Fatal("could not remove just our commands", state, err)
	}
	if selected, _, err := choice.GetStringValue("ProgId"); err != nil || selected != "Other.URL" {
		t.Fatal("UserChoice changed during removal", selected, err)
	}
	if value, _, err := key.GetStringValue(""); err != nil || value != foreign {
		t.Fatal("machine command changed during removal", value, err)
	}
}

// NTFS confidentiality depends on the DACL, independently of Go's ModePerm.
func TestWindowsTokenACL(t *testing.T) {
	s := startTest(t, isolated(t))
	token := s.Ready().TokenFile
	sd, err := windows.GetNamedSecurityInfo(token, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil || !owner.Equals(user.User.Sid) {
		t.Fatal("token owner differs from the current user")
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("token DACL permits inherited access")
	}
	acl, _, err := sd.DACL()
	var ace *windows.ACCESS_ALLOWED_ACE
	if err != nil || acl == nil || acl.AceCount != 1 || windows.GetAce(acl, 0, &ace) != nil ||
		ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || !user.User.Sid.Equals((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
		t.Fatal("token is accessible beyond the current user")
	}
}

func TestWindowsDefaultRoutesIncludeNextHopAndInterfaceMetric(t *testing.T) {
	v4 := windows.MibIpForwardRow2{InterfaceIndex: 2, InterfaceLuid: 12, ValidLifetime: 60, Metric: 5}
	*(*windows.RawSockaddrInet4)(unsafe.Pointer(&v4.NextHop)) = windows.RawSockaddrInet4{
		Family: windows.AF_INET, Addr: [4]byte{192, 0, 2, 1},
	}
	v6 := windows.MibIpForwardRow2{InterfaceIndex: 3, InterfaceLuid: 13, ValidLifetime: 60, Metric: 10}
	ip := netip.MustParseAddr("fe80::1")
	*(*windows.RawSockaddrInet6)(unsafe.Pointer(&v6.NextHop)) = windows.RawSockaddrInet6{
		Family: windows.AF_INET6, Addr: ip.As16(),
	}
	local, expired, removed := v4, v6, v4
	local.DestinationPrefix.PrefixLength = 24
	expired.ValidLifetime = 0
	removed.InterfaceIndex, removed.InterfaceLuid = 4, 14
	routes, err := windowsDefaultRoutes([]windows.MibIpForwardRow2{v4, removed, v6, local, expired}, map[int]bool{2: true, 3: true, 4: true},
		func(row *windows.MibIpInterfaceRow) error {
			if row.InterfaceLuid == removed.InterfaceLuid {
				return windows.ERROR_NOT_FOUND
			}
			row.Connected = 1
			row.Metric = uint32(row.InterfaceLuid)
			return nil
		})
	want := []defaultRoute{{2, netip.MustParseAddr("192.0.2.1"), 17}, {3, ip, 23}}
	if err != nil || !slices.Equal(routes, want) {
		t.Fatal(routes, err)
	}
	routes, err = windowsDefaultRoutes([]windows.MibIpForwardRow2{v4, v6}, map[int]bool{2: true, 3: true},
		func(row *windows.MibIpInterfaceRow) error {
			if row.InterfaceLuid == v6.InterfaceLuid {
				return windows.ERROR_ACCESS_DENIED
			}
			row.Connected = 1
			return nil
		})
	if err != windows.ERROR_ACCESS_DENIED || len(routes) != 0 {
		t.Fatal("partial route table accepted after interface lookup failed", routes, err)
	}
}

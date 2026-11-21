//go:build linux && !android

package desktophost

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/sing-tun/resolved"
	"golang.org/x/sys/unix"
)

func TestResolvedDenialKeepsTUNActiveAndClearsOnClose(t *testing.T) {
	s := startTest(t, isolated(t))
	control := connect(t, s.Ready(), 'C')
	startProfile(t, control, saveProfile(t, control))
	const warning = "SetLinkDNS on TUN link 7: Access denied"
	configured := false
	s.host.mu.Lock()
	s.host.engine.tunAdapter = &testTun{tunCapability: tunCapability{true, "ready"}, dns: tunDNSStatus{&configured, warning}}
	s.host.mu.Unlock()
	for _, enable := range []bool{true, false} {
		active, err := s.host.setTUNEnabled(t.Context(), enable)
		if err != nil || active != enable {
			t.Fatal("TUN toggle", active, err)
		}
		snapshot, _ := s.host.event()
		data, err := json.Marshal(snapshot)
		var record map[string]any
		if err != nil || json.Unmarshal(data, &record) != nil {
			t.Fatalf("snapshot: %s, %v", data, err)
		}
		if snapshot.Mixed == "" || snapshot.TUN != enable {
			t.Fatal("incorrect active ingress", snapshot)
		}
		if enable {
			if record["tun_dns_warning"] != warning || record["tun_dns_configured"] != false {
				t.Fatal(record)
			}
		} else if _, warning := record["tun_dns_warning"]; warning || record["tun_dns_configured"] != nil {
			t.Fatal("stale DNS status after close", record)
		}
	}
}

func goodLinkProperties() map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"DNS": dbus.MakeVariant([]resolved.DNSAddress{
			{Family: unix.AF_INET6, Address: netip.MustParseAddr("fdfe:dcba:9876::2").AsSlice()},
			{Family: unix.AF_INET, Address: []byte{198, 18, 0, 2}},
		}),
		"Domains":      dbus.MakeVariant([]resolved.Domain{{Domain: ".", RoutingOnly: true}}),
		"DefaultRoute": dbus.MakeVariant(true),
	}
}

func TestExactResolvedProperties(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"DNS", []resolved.DNSAddress{{Family: unix.AF_INET, Address: []byte{198, 18, 0, 2}}}},
		{"DNS", []resolved.DNSAddress{
			{Family: unix.AF_INET6, Address: []byte{198, 18, 0, 2}},
			{Family: unix.AF_INET6, Address: netip.MustParseAddr("fdfe:dcba:9876::2").AsSlice()}}},
		{"DNS", "198.18.0.2"}, {"DNS", nil},
		{"Domains", []resolved.Domain{{Domain: ".", RoutingOnly: false}}},
		{"Domains", []resolved.Domain{{Domain: ".", RoutingOnly: true}, {Domain: "lan", RoutingOnly: true}}},
		{"Domains", nil}, {"DefaultRoute", false}, {"DefaultRoute", nil},
	} {
		props := goodLinkProperties()
		if tc.value == nil {
			delete(props, tc.key)
		} else {
			props[tc.key] = dbus.MakeVariant(tc.value)
		}
		if got := unmatchedDNSProperty(props, buildCapability().Tun.DnsAddresses); got != tc.key {
			t.Errorf("%s=%v reported %q", tc.key, tc.value, got)
		}
	}
}

type monitoredTestTun struct {
	testTun
	signal   func()
	setupErr error
}

func (a *monitoredTestTun) Open(ctx context.Context, config LC.Tun) (*tunDevice, error) {
	device, err := a.testTun.Open(ctx, config)
	if err == nil {
		platformWatchTunDNS(ctx, device, 7, a.setupErr, a.signal)
	}
	return device, err
}

func TestLiveResolvedTUNSession(t *testing.T) {
	// Exercise the real godbus encoder, signal match rules and IPC snapshots
	// against a private bus. The machine's resolver and interfaces stay idle.
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", strings.TrimSpace(address))
	bus, err := dbus.ConnectSystemBus()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()

	const firstPath dbus.ObjectPath = "/org/freedesktop/resolve1/link/first"
	const replacementPath dbus.ObjectPath = "/org/freedesktop/resolve1/link/replacement"
	var mu sync.Mutex
	path := firstPath
	configured := false
	var blockNext func()
	if err := bus.ExportMethodTable(map[string]any{"GetLink": func(m dbus.Message, index int32) (dbus.ObjectPath, *dbus.Error) {
		if index != 7 || m.Flags != dbus.FlagNoAutoStart {
			return "", dbus.MakeFailedError(errors.New("unexpected GetLink request"))
		}
		mu.Lock()
		defer mu.Unlock()
		return path, nil
	}}, resolved.Path, resolved.Manager); err != nil {
		t.Fatal(err)
	}
	for _, p := range []dbus.ObjectPath{firstPath, replacementPath} {
		err := bus.ExportMethodTable(map[string]any{"GetAll": func(m dbus.Message, iface string) (map[string]dbus.Variant, *dbus.Error) {
			if iface != resolved.Link || m.Flags != dbus.FlagNoAutoStart {
				return nil, dbus.MakeFailedError(errors.New("unexpected GetAll request"))
			}
			mu.Lock()
			valid := configured
			block := blockNext
			blockNext = nil
			mu.Unlock()
			if block != nil {
				block()
			}
			props := goodLinkProperties()
			props["DefaultRoute"] = dbus.MakeVariant(valid)
			return props, nil
		}}, p, properties)
		if err != nil {
			t.Fatal(err)
		}
	}
	own := func() {
		t.Helper()
		if _, err := bus.RequestName(resolved.Service, dbus.NameFlagDoNotQueue); err != nil {
			t.Fatal(err)
		}
	}
	own()
	s := startTest(t, isolated(t))
	control := connect(t, s.Ready(), 'C')
	startProfile(t, control, saveProfile(t, control))
	adapter := &monitoredTestTun{testTun: testTun{tunCapability: tunCapability{true, "ready"}},
		signal: s.host.signal, setupErr: errors.New("test setup denied")}
	s.host.mu.Lock()
	s.host.engine.tunAdapter = adapter
	s.host.mu.Unlock()
	toggle := func(enabled bool) {
		t.Helper()
		active, err := s.host.setTUNEnabled(t.Context(), enabled)
		if active != enabled || err != nil {
			t.Fatalf("toggle %t: %t, %v", enabled, active, err)
		}
	}
	toggle(true)
	event, changed := s.host.event()
	if event.TUNDNSConfigured == nil || *event.TUNDNSConfigured || event.TUNDNSWarning != adapter.setupErr.Error() {
		t.Fatal(event.tunDNSStatus)
	}
	emit := func(valid bool) {
		t.Helper()
		mu.Lock()
		configured = valid
		p := path
		mu.Unlock()
		if err := bus.Emit(p, properties+".PropertiesChanged", resolved.Link, map[string]dbus.Variant{}, []string{"DefaultRoute"}); err != nil {
			t.Fatal(err)
		}
	}
	await := func(want string, timeout time.Duration) {
		t.Helper()
		deadline := time.After(timeout)
		for {
			select {
			case <-changed:
			case <-deadline:
				t.Fatalf("no change signal for %s, last status %+v", want, event.tunDNSStatus)
			}
			event, changed = s.host.event()
			if !event.TUN {
				t.Fatal("TUN stopped")
			}
			st := event.tunDNSStatus
			switch {
			case want == "absent" && st.TUNDNSConfigured == nil && st.TUNDNSWarning == "":
				return
			case want == "valid" && st.TUNDNSConfigured != nil && *st.TUNDNSConfigured && st.TUNDNSWarning == "":
				return
			case want == "invalid" && st.TUNDNSConfigured != nil && !*st.TUNDNSConfigured && strings.Contains(st.TUNDNSWarning, "DefaultRoute"):
				return
			}
		}
	}
	emit(true)
	await("valid", 2*time.Second)
	emit(false)
	await("invalid", 2*time.Second)
	if _, err := bus.ReleaseName(resolved.Service); err != nil {
		t.Fatal(err)
	}
	await("absent", 2*time.Second)
	mu.Lock()
	path, configured = replacementPath, true
	mu.Unlock()
	own()
	await("valid", 2*time.Second)
	emit(false)
	await("invalid", 2*time.Second)

	// resolved 255 can change a link without notifying its property subscribers.
	mu.Lock()
	configured = true
	mu.Unlock()
	await("valid", 13*time.Second)

	// Retire a device with GetAll in flight. The next instance uses the
	// same ifindex, but a reply to the old connection cannot change it.
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	mu.Lock()
	blockNext = func() { close(entered); <-release }
	mu.Unlock()
	emit(false)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("GetAll did not start")
	}
	retired := make(chan error, 1)
	go func() { _, err := s.host.setTUNEnabled(t.Context(), false); retired <- err }()
	select {
	case err := <-retired:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not cancel in-flight readback")
	}
	if adapter.closes != 1 {
		t.Fatal("device close count", adapter.closes)
	}
	mu.Lock()
	configured = true
	mu.Unlock()
	toggle(true)
	unblock()
	event, _ = s.host.event()
	if event.TUNDNSConfigured == nil || !*event.TUNDNSConfigured || event.TUNDNSWarning != "" {
		t.Fatal(event.tunDNSStatus)
	}
	toggle(false)
}

//go:build linux && !android

package tun

import (
	"bufio"
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/metacubex/sing-tun/resolved"
	"golang.org/x/sys/unix"
)

type resolvedRecorder struct {
	mu     sync.Mutex
	calls  []dbus.Message
	reject string
}

func (r *resolvedRecorder) record(msg dbus.Message) *dbus.Error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, msg)
	if msg.Headers[dbus.FieldMember].Value() == r.reject {
		return &dbus.Error{Name: "org.freedesktop.DBus.Error.AccessDenied", Body: []any{"link permission denied"}}
	}
	return nil
}

func TestResolvedLinkRequests(t *testing.T) {
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", strings.TrimSpace(address))
	runtimeDir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	retained := filepath.Join(runtimeDir, "systemd", "resolve")
	if err := os.MkdirAll(retained, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stub-resolv.conf", "resolv.conf"} {
		if err := os.WriteFile(filepath.Join(retained, name), []byte("nameserver 127.0.0.53\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	marker := filepath.Join(bin, "invoked")
	t.Setenv("RESOLVED_TEST_MARKER", marker)
	if err := os.WriteFile(filepath.Join(bin, "resolvectl"), []byte("#!/bin/sh\n: > \"$RESOLVED_TEST_MARKER\"\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Error("resolved link operations executed a program from PATH")
		}
	})
	link := &NativeTun{ifIndex: 11, options: Options{
		Inet4Address: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")},
		Inet6Address: []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/126")}}}
	if SystemdResolvedActive() {
		t.Fatal("stopped service has an owner")
	}
	if err := link.setSearchDomainForSystemdResolved(true); err != nil {
		t.Fatal(err)
	}

	service, err := dbus.ConnectSystemBus()
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	rec := new(resolvedRecorder)
	err = service.ExportMethodTable(map[string]any{
		"SetLinkDNS":          func(m dbus.Message, i int32, dns []resolved.DNSAddress) *dbus.Error { return rec.record(m) },
		"SetLinkDomains":      func(m dbus.Message, i int32, domains []resolved.Domain) *dbus.Error { return rec.record(m) },
		"SetLinkDefaultRoute": func(m dbus.Message, i int32, enabled bool) *dbus.Error { return rec.record(m) },
		"RevertLink":          func(m dbus.Message, i int32) *dbus.Error { return rec.record(m) },
	}, resolved.Path, resolved.Manager)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.RequestName(resolved.Service, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	if !SystemdResolvedActive() {
		t.Fatal("active owner missed")
	}

	methods := []string{"SetLinkDNS", "SetLinkDomains", "SetLinkDefaultRoute", "RevertLink"}
	dns := []resolved.DNSAddress{
		{Family: unix.AF_INET, Address: netip.MustParseAddr("198.18.0.2").AsSlice()},
		{Family: unix.AF_INET6, Address: netip.MustParseAddr("fdfe:dcba:9876::2").AsSlice()},
	}
	for _, rejected := range append([]string{""}, methods...) {
		rec.mu.Lock()
		rec.reject, rec.calls = rejected, nil
		rec.mu.Unlock()
		setup := link.setSearchDomainForSystemdResolved(true)
		revert := link.setSearchDomainForSystemdResolved(false)
		failure := setup
		if rejected == "RevertLink" {
			failure = revert
		}
		var busErr dbus.Error
		if rejected == "" {
			if setup != nil || revert != nil {
				t.Fatal(setup, revert)
			}
		} else if !errors.As(failure, &busErr) || busErr.Name != "org.freedesktop.DBus.Error.AccessDenied" {
			t.Fatalf("%s lost its structured denial: %v", rejected, failure)
		}

		rec.mu.Lock()
		calls := append([]dbus.Message(nil), rec.calls...)
		rec.mu.Unlock()
		want := []string{}
		for _, method := range methods[:3] {
			want = append(want, method)
			if method == rejected {
				break
			}
		}
		want = append(want, "RevertLink")
		if len(calls) != len(want) {
			t.Fatalf("received %d requests, want %v", len(calls), want)
		}
		for i, m := range calls {
			if m.Flags != dbus.FlagNoAutoStart || m.Body[0] != int32(11) || m.Headers[dbus.FieldMember].Value() != want[i] {
				t.Fatalf("unexpected request: %v", &m)
			}
			var index int32
			switch want[i] {
			case "SetLinkDNS":
				var got []resolved.DNSAddress
				if dbus.Store(m.Body, &index, &got) != nil || !reflect.DeepEqual(got, dns) {
					t.Fatal(m.Body)
				}
			case "SetLinkDomains":
				var got []resolved.Domain
				if dbus.Store(m.Body, &index, &got) != nil || !reflect.DeepEqual(got, []resolved.Domain{{Domain: ".", RoutingOnly: true}}) {
					t.Fatal(m.Body)
				}
			case "SetLinkDefaultRoute":
				if m.Body[1] != true {
					t.Fatal(m.Body)
				}
			}
		}
	}
	t.Run("noninteractive authorization", func(t *testing.T) {
		testResolvedAuthorization(t, service, link, rec)
	})
	if _, err := service.ReleaseName(resolved.Service); err != nil {
		t.Fatal(err)
	}
	if SystemdResolvedActive() {
		t.Fatal("stopped resolver still reported active")
	}
	if err = link.setSearchDomainForSystemdResolved(false); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "missing"))
	if SystemdResolvedActive() {
		t.Fatal("unavailable bus reported active")
	}
}

func testResolvedAuthorization(t *testing.T, service *dbus.Conn, link *NativeTun, rec *resolvedRecorder) {
	const authority = "org.freedesktop.PolicyKit1"
	if _, err := service.RequestName(authority, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	type subject struct {
		Kind    string
		Details map[string]dbus.Variant
	}
	type decision struct {
		Authorized bool
		Challenge  bool
		Details    map[string]string
	}
	actions := []string{"set-dns-servers", "set-domains", "set-default-route"}
	for _, tc := range []struct {
		name   string
		result decision
		want   string
	}{
		{"authorized", decision{Authorized: true}, ""},
		{"challenge", decision{Challenge: true}, "org.freedesktop.DBus.Error.InteractiveAuthorizationRequired"},
		{"denied", decision{}, "org.freedesktop.DBus.Error.AccessDenied"},
	} {
		tc := tc // The exported D-Bus handler outlives this loop iteration.
		t.Run(tc.name, func(t *testing.T) {
			check := func(m dbus.Message, s subject, action string, details map[string]string, flags uint32, id string) (decision, *dbus.Error) {
				if s.Kind != "system-bus-name" || s.Details["name"].Value() != m.Headers[dbus.FieldSender].Value() ||
					flags != 0 || m.Flags != 0 || len(details) != 0 || id != "" {
					t.Errorf("unexpected authorization request: %v", &m)
				}
				switch action {
				case resolved.Service + ".set-dns-servers", resolved.Service + ".set-domains":
					return decision{Authorized: true}, nil
				case resolved.Service + ".set-default-route", resolved.Service + ".revert":
					return tc.result, nil
				default:
					t.Errorf("unexpected authorization action %s", action)
					return decision{}, nil
				}
			}
			if err := service.ExportMethodTable(map[string]any{"CheckAuthorization": check},
				"/org/freedesktop/PolicyKit1/Authority", authority+".Authority"); err != nil {
				t.Fatal(err)
			}
			client, err := dbus.ConnectSystemBus()
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			verify := func(err error) {
				t.Helper()
				var busErr dbus.Error
				if tc.want == "" && err != nil || tc.want != "" && (!errors.As(err, &busErr) || busErr.Name != tc.want) {
					t.Fatalf("got %v, want %q", err, tc.want)
				}
			}
			verify(checkLegacyResolvedActions(ctx, client, actions))
			if os.Geteuid() != 0 {
				rec.mu.Lock()
				rec.reject, rec.calls = "", nil
				rec.mu.Unlock()
				verify(link.setSearchDomainForSystemdResolved(true))
				verify(link.setSearchDomainForSystemdResolved(false))
				rec.mu.Lock()
				defer rec.mu.Unlock()
				wantWrites := 0
				if tc.want == "" {
					wantWrites = 4
				}
				if len(rec.calls) != wantWrites {
					t.Fatalf("resolver received %d writes, want %d", len(rec.calls), wantWrites)
				}
			}
		})
	}
	// A modern resolved checks the caller's interactive flag and supplies the
	// actual interface name to its own authorizer.
	const systemd = "org.freedesktop.systemd1"
	if _, err := service.RequestName(systemd, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	get := func(iface, prop string) (dbus.Variant, *dbus.Error) {
		if iface != systemd+".Manager" || prop != "Version" {
			t.Errorf("unexpected systemd property %s.%s", iface, prop)
		}
		return dbus.MakeVariant("257.2"), nil
	}
	if err := service.ExportMethodTable(map[string]any{"Get": get}, "/org/freedesktop/systemd1", "org.freedesktop.DBus.Properties"); err != nil {
		t.Fatal(err)
	}
	if err := link.setSearchDomainForSystemdResolved(true); err != nil {
		t.Fatal(err)
	}
}

func TestTunDeviceDescriptorIsCloseOnExec(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tun")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	fd, err := openTunDevice(path)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	if err != nil || flags&unix.FD_CLOEXEC == 0 {
		t.Fatalf("fd flags %x, %v", flags, err)
	}
}

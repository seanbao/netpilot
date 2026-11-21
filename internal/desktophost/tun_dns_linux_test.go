//go:build linux && !android

package desktophost

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestResolvedTUNDNS(t *testing.T) {
	const denied = "Interactive authentication required"
	for _, tc := range []struct {
		name, verb, output string
		absent             bool
		setupErr, queryErr error
		wantWarning        string
		wantCalls          int
	}{
		{name: "resolved absent", absent: true},
		{name: "both servers and routes confirmed", wantCalls: 3},
		{name: "Polkit rejected setup", setupErr: errors.New(denied), wantWarning: denied},
		{name: "query denied", verb: "dns", queryErr: errors.New(denied), wantWarning: denied, wantCalls: 1},
		{name: "unexpected DNS server", verb: "dns", output: "Link 7 (NetPilot): 192.0.2.1", wantWarning: "dns", wantCalls: 1},
		{name: "wrong interface", verb: "domain", output: "Link 3 (eth0): ~.", wantWarning: "domain", wantCalls: 2},
		{name: "missing root domain", verb: "domain", output: "Link 7 (NetPilot):", wantWarning: "domain", wantCalls: 2},
		{name: "inactive default route", verb: "default-route", output: "Link 7 (NetPilot): no", wantWarning: "default-route", wantCalls: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			status := verifyResolvedDNS(t.Context(), !tc.absent, "NetPilot", tc.setupErr, func(ctx context.Context, verb, link string) ([]byte, error) {
				calls++
				if _, ok := ctx.Deadline(); !ok || link != "NetPilot" {
					t.Fatalf("unexpected resolver query for %q, bounded=%v", link, ok)
				}
				if verb == tc.verb {
					return []byte(tc.output), tc.queryErr
				}
				values := map[string]string{"dns": "fdfe:dcba:9876::2\n        198.18.0.2", "domain": "~.", "default-route": "yes"}
				return []byte("Link 7 (NetPilot): " + values[verb] + "\n"), nil
			})
			if calls != tc.wantCalls || (status.TUNDNSConfigured == nil) != tc.absent {
				t.Fatalf("status=%+v calls=%d", status, calls)
			}
			if !tc.absent && *status.TUNDNSConfigured != (tc.wantWarning == "") {
				t.Fatal("incorrect configured flag", status)
			}
			if (status.TUNDNSWarning == "") != (tc.wantWarning == "") || !strings.Contains(status.TUNDNSWarning, tc.wantWarning) {
				t.Fatalf("unexpected warning %q", status.TUNDNSWarning)
			}
		})
	}
}

func TestResolvedDenialKeepsTUNActiveAndClearsOnClose(t *testing.T) {
	s := startTest(t, isolated(t))
	control := connect(t, s.Ready(), 'C')
	startProfile(t, control, saveProfile(t, control))
	const warning = "resolvectl dns NetPilot: Interactive authentication required"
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

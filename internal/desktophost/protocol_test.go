//go:build (linux && !android) || windows

package desktophost

import "testing"

func TestProtocolOwnershipAcrossRegistryHives(t *testing.T) {
	owned := schemeClaim{true, true, true}
	foreign := schemeClaim{exists: true}
	for _, tc := range []struct {
		name                   string
		user, machine          [2]schemeClaim
		all, any, clashForeign bool
	}{
		{name: "unclaimed"},
		{name: "full", user: [2]schemeClaim{owned, owned}, all: true, any: true},
		{name: "HKLM-only foreign", machine: [2]schemeClaim{{}, foreign}, clashForeign: true},
		{name: "HKCU-only foreign", user: [2]schemeClaim{{}, foreign}, clashForeign: true},
		{name: "partial", user: [2]schemeClaim{owned, {}}, machine: [2]schemeClaim{{}, foreign}, any: true, clashForeign: true},
		{name: "machine conflict under owned user entry", user: [2]schemeClaim{owned, owned}, machine: [2]schemeClaim{{}, foreign}, any: true, clashForeign: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := inspectProtocols(func(name string, machine bool) (schemeClaim, error) {
				i := 0
				if name == "clash" {
					i = 1
				}
				if machine {
					return tc.machine[i], nil
				}
				return tc.user[i], nil
			})
			if err != nil || s.allOwned() != tc.all || (s.NetPilot.Owned || s.Clash.Owned) != tc.any || s.Clash.Foreign != tc.clashForeign {
				t.Fatal(s, err)
			}
		})
	}
}

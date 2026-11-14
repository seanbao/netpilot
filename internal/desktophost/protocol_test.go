//go:build (linux && !android) || windows

package desktophost

import "testing"

func TestProtocolOwnershipAcrossRegistryHives(t *testing.T) {
	owned := schemeClaim{true, true, true}
	foreign := schemeClaim{exists: true}
	for _, tc := range []struct {
		name                               string
		user, machine                      [2]schemeClaim
		choice                             string // clash UserChoice
		all, any, active, foreign, blocked bool
	}{
		{name: "unclaimed"},
		{name: "full", user: [2]schemeClaim{owned, owned}, all: true, any: true, active: true},
		{name: "HKLM-only foreign", machine: [2]schemeClaim{{}, foreign}, foreign: true, blocked: true},
		{name: "HKCU-only foreign", user: [2]schemeClaim{{}, foreign}, foreign: true, blocked: true},
		{name: "partial", user: [2]schemeClaim{owned, {}}, machine: [2]schemeClaim{{}, foreign}, any: true, foreign: true, blocked: true},
		{name: "owned user over foreign machine", user: [2]schemeClaim{owned, owned}, machine: [2]schemeClaim{{}, foreign}, all: true, any: true, active: true},
		{name: "selected scheme ignores case", user: [2]schemeClaim{owned, owned}, machine: [2]schemeClaim{{}, foreign}, choice: "CLASH", all: true, any: true, active: true},
		{name: "foreign UserChoice overrides owned user", user: [2]schemeClaim{owned, owned}, choice: "Other.URL", any: true, foreign: true, blocked: true},
		{name: "selected own command cannot authorize shadowing", machine: [2]schemeClaim{{}, foreign}, choice: "NetPilot.URL", active: true, blocked: true},
		{name: "machine owned only", machine: [2]schemeClaim{{}, owned}, active: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := inspectProtocols(func(name string, machine bool) (schemeClaim, error) {
				switch name {
				case "Other.URL":
					return foreign, nil
				case "NetPilot.URL":
					return schemeClaim{exists: true, ours: true}, nil
				}
				i := 0
				if name == "clash" {
					i = 1
				}
				if machine {
					return tc.machine[i], nil
				}
				return tc.user[i], nil
			}, func(name string) (string, error) {
				if name == "clash" {
					return tc.choice, nil
				}
				return "", nil
			})
			if err != nil || s.allOwned() != tc.all || (s.NetPilot.Owned || s.Clash.Owned) != tc.any ||
				s.Clash.Active != tc.active || s.Clash.Foreign != tc.foreign || s.Clash.registrationBlocked != tc.blocked {
				t.Fatal(s, err)
			}
		})
	}
}

//go:build (linux && !android) || windows

package desktophost

import (
	"errors"
	"strings"
)

var errProtocolInUse = errors.New("protocol belongs to another application")

type schemeClaim struct{ exists, ours, registered bool }

type schemeOwnership struct {
	Owned               bool `json:"owned"` // Removable per-user command.
	Registered          bool `json:"registered"`
	MachineOwned        bool `json:"machine_owned"`
	Foreign             bool `json:"foreign"`
	Active              bool `json:"active"` // Windows launches this NetPilot installation.
	registrationBlocked bool
}

type protocolStatus struct {
	NetPilot schemeOwnership `json:"netpilot"`
	Clash    schemeOwnership `json:"clash"`
}

func (s protocolStatus) allOwned() bool {
	return s.NetPilot.Registered && s.Clash.Registered && s.NetPilot.Active && s.Clash.Active
}

func mergedClaim(user, machine schemeClaim) schemeClaim {
	if user.exists {
		return user
	}
	return machine
}

func inspectProtocols(read func(string, bool) (schemeClaim, error), userChoice func(string) (string, error)) (protocolStatus, error) {
	var result protocolStatus
	for _, item := range []struct {
		name  string
		state *schemeOwnership
	}{
		{"netpilot", &result.NetPilot}, {"clash", &result.Clash},
	} {
		user, err := read(item.name, false)
		if err != nil {
			return protocolStatus{}, err
		}
		machine, err := read(item.name, true)
		if err != nil {
			return protocolStatus{}, err
		}
		effective := mergedClaim(user, machine)
		active, foreign := effective.registered, effective.exists && !effective.ours
		choice, err := userChoice(item.name)
		if err != nil {
			return protocolStatus{}, err
		}
		if choice != "" && !strings.EqualFold(choice, item.name) {
			// A selected ProgID identifies an open command and does not need
			// the URL Protocol marker on its own class key.
			selectedUser, err := read(choice, false)
			if err != nil {
				return protocolStatus{}, err
			}
			selectedMachine, err := read(choice, true)
			if err != nil {
				return protocolStatus{}, err
			}
			active = mergedClaim(selectedUser, selectedMachine).ours
			foreign = !active
		}
		*item.state = schemeOwnership{
			Owned: user.ours, Registered: user.registered, MachineOwned: machine.registered,
			Active: active, Foreign: foreign,
			registrationBlocked: foreign || !user.ours && (user.exists || machine.exists && !machine.ours),
		}
	}
	return result, nil
}

//go:build (linux && !android) || windows

package desktophost

import "errors"

var errProtocolInUse = errors.New("protocol belongs to another application")

type schemeClaim struct{ exists, ours, registered bool }

type schemeOwnership struct {
	Owned        bool `json:"owned"` // Removable per-user command.
	Registered   bool `json:"registered"`
	MachineOwned bool `json:"machine_owned"`
	Foreign      bool `json:"foreign"`
}

type protocolStatus struct {
	NetPilot schemeOwnership `json:"netpilot"`
	Clash    schemeOwnership `json:"clash"`
}

func (s protocolStatus) allOwned() bool {
	return s.NetPilot.Registered && s.Clash.Registered && !s.NetPilot.Foreign && !s.Clash.Foreign
}

func inspectProtocols(read func(string, bool) (schemeClaim, error)) (protocolStatus, error) {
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
		*item.state = schemeOwnership{Owned: user.ours, Registered: user.registered, MachineOwned: machine.registered,
			Foreign: user.exists && !user.ours || machine.exists && !machine.ours}
	}
	return result, nil
}

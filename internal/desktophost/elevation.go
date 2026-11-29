//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"

	"github.com/seanbao/netpilot/internal/appservice"
)

type elevationSession struct {
	Profile      string
	Port         int
	SystemProxy  bool
	SmartRouting *bool
}

type elevationPhase uint8

const (
	elevationIdle elevationPhase = iota
	elevationPrepared
	elevationAcknowledged
)

// The GUI snapshots the session after consent. The outgoing daemon retains
// proxy restoration responsibility through shutdown, even for older clients
// which acknowledge the child process before its listener exists.
func (h *Coordinator) prepareElevation(ctx context.Context, owner string, next elevationPhase) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.proxyMu.Lock()
	defer h.proxyMu.Unlock()
	e := &h.engine
	if err := ctx.Err(); err != nil {
		return err
	}
	if next == elevationIdle && h.elevation == elevationIdle {
		return nil
	}
	if h.closed || h.transition != nil || h.proxyClosing || e.epoch != owner || e.proxy.restorePending {
		return conflict("desktop session changed during elevation")
	}
	if next == elevationAcknowledged {
		if h.elevation != elevationPrepared {
			return conflict("no prepared desktop handoff")
		}
		h.elevation = next
		return nil
	}
	var session *elevationSession
	if next == elevationPrepared && e.in != nil {
		address, err := netip.ParseAddrPort(e.in.listener.Address())
		if err != nil || !address.Addr().IsLoopback() || owner == "" {
			return conflict("desktop listener unavailable")
		}
		profiles, err := appservice.DefaultService().ListProfiles(ctx)
		if err != nil {
			return err
		}
		if profiles.ActiveProfileID != e.profile {
			return conflict("the active profile changed during elevation")
		}
		session = &elevationSession{Profile: e.profile, Port: int(address.Port()), SystemProxy: e.options.SystemProxy, SmartRouting: e.applied.SmartRouting}
		if session.SystemProxy {
			if present, err := e.proxy.handoffJournal(session.Port); err != nil {
				return err
			} else if !present {
				return errProxyRecoverySetting
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	previous := h.state.ElevationHandoff
	h.state.ElevationHandoff = session
	if err := h.save(); err != nil {
		h.state.ElevationHandoff = previous
		return err
	}
	h.elevation = next
	return nil
}

func (p systemProxy) handoffJournal(port int) (bool, error) {
	changes, err := p.recoveryChanges()
	if err != nil || changes == nil {
		return false, err
	}
	applied := p.backend.settings(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if len(changes) != len(applied) || len(applied) == 0 {
		return false, errProxyRecoverySetting
	}
	for i, c := range changes {
		expected, err := p.appliedSetting(c.Before, applied[i])
		if err != nil || c.Applied != expected {
			return false, errProxyRecoverySetting
		}
	}
	return true, nil
}

// load binds the saved port before enabling the account proxy again. The GUI
// requests TUN separately so a driver failure retains the working listener.
func (h *Coordinator) resumeElevation(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	session := h.state.ElevationHandoff
	epoch := fmt.Sprintf("rm1:%s:%d", randomHex(16), h.state.SessionGeneration+1)
	if err := h.load(ctx, session.Profile, session.SmartRouting, "", epoch); err != nil {
		return err
	}
	h.advanceCursor()
	h.state.SessionActive = true
	h.state.ElevationHandoff = nil
	if err := h.save(); err != nil {
		h.state.ElevationHandoff = session
		return errors.Join(err, h.stop(ctx))
	}
	h.elevation = elevationIdle
	return nil
}

// CheckElevationReadiness probes the bundled driver without opening the
// profile store or claiming the current process's proxy or listener.
func CheckElevationReadiness() error {
	capability := (nativeTun{}).Readiness()
	if !capability.TUNAvailable {
		return errors.New(capability.TUNReason)
	}
	return nil
}

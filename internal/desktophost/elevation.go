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

// The GUI calls this only after the launched child proves readiness. Compare
// the displayed session again, since it could change while consent was open.
func (h *Coordinator) prepareElevation(ctx context.Context, owner string, commit bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.proxyMu.Lock()
	defer h.proxyMu.Unlock()
	e := &h.engine
	if err := ctx.Err(); err != nil {
		return err
	}
	if !commit && !h.handoffProxy {
		return nil
	}
	if h.closed || h.proxyClosing || e.epoch != owner || e.proxy.restorePending {
		return conflict("desktop session changed during elevation")
	}
	var session *elevationSession
	if commit && e.in != nil {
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
			if err := e.proxy.checkHandoffJournal(session.Port); err != nil {
				return err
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
	h.handoffProxy = commit
	return nil
}

func (p systemProxy) checkHandoffJournal(port int) error {
	changes, err := p.recoveryChanges()
	if err != nil {
		return err
	}
	applied := p.backend.settings(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if len(changes) != len(applied) || len(applied) == 0 {
		return errProxyRecoverySetting
	}
	for i, c := range changes {
		if c.Applied != applied[i] {
			return errProxyRecoverySetting
		}
	}
	return nil
}

// The old listener and the replacement use the same port. Until the new
// mixed listener is ready, leave the OS pointing at that loopback endpoint.
// The GUI requests TUN separately so a driver failure retains the proxy.
func (h *Coordinator) resumeElevation(ctx context.Context) error {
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
		return errors.Join(err, h.retireSession(ctx))
	}
	h.handoffProxy = false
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

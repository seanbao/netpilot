//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Each platform preserves the native representation, including absent values.
type proxyValue struct {
	Key     string
	Value   string
	Kind    uint32
	Present bool
}

type proxyBackend interface {
	read(context.Context, string) (proxyValue, error)
	write(context.Context, proxyValue) error
	settings(*net.TCPAddr) []proxyValue
	notify() error
}

type proxyChange struct{ Before, Applied proxyValue }

type systemProxy struct {
	backend proxyBackend
	journal string
}

// The OS proxy belongs to the login account, even when two daemons use
// different SQLite databases. Only the holder of this lock may change it.
func (p *systemProxy) recoverOrClaim(enable bool) (*os.File, error) {
	dir, err := systemProxyDir()
	if err != nil {
		if !enable {
			return nil, nil
		}
		return nil, err
	}
	path := filepath.Join(dir, "system-proxy.json")
	if !enable {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
	}
	if err = privateDirectory(dir); err != nil {
		return nil, err
	}
	lock, err := lockDirectory(dir)
	if err != nil {
		if !enable && lockBusy(err) {
			return nil, nil // A live daemon owns these settings.
		}
		return nil, err
	}
	p.journal = path
	if err := p.restore(); err != nil || !enable {
		p.journal = ""
		closeErr := lock.Close()
		return nil, errors.Join(err, closeErr)
	}
	return lock, nil
}

func (p systemProxy) enable(ctx context.Context, address *net.TCPAddr) error {
	if p.journal == "" {
		return errors.New("no system proxy ownership")
	}
	if err := p.restore(); err != nil {
		return err
	}
	var changes []proxyChange
	for _, v := range p.backend.settings(address) {
		before, err := p.backend.read(ctx, v.Key)
		if err != nil {
			return err
		}
		changes = append(changes, proxyChange{before, v})
	}
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if err := atomicPrivateWrite(p.journal, data); err != nil {
		return err
	}
	for _, change := range changes {
		if err := p.backend.write(ctx, change.Applied); err != nil {
			return errors.Join(err, p.restore())
		}
	}
	if err := p.backend.notify(); err != nil {
		return errors.Join(err, p.restore())
	}
	return nil
}

func (p systemProxy) restore() error {
	if p.journal == "" {
		return nil
	}
	data, err := readPrivateFile(p.journal, 64<<10)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var changes []proxyChange
	if err := json.Unmarshal(data, &changes); err != nil {
		return err
	}
	// Validate the complete record before writing any account setting. Recovery
	// may only restore keys that this backend would have changed, in that order.
	keys := p.backend.settings(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1})
	if len(keys) != len(changes) {
		return errors.New("incomplete system proxy recovery record")
	}
	for i, change := range changes {
		if change.Applied.Key != keys[i].Key || change.Before.Key != change.Applied.Key ||
			!change.Applied.Present || change.Applied.Kind != keys[i].Kind {
			return errors.New("invalid system proxy recovery setting")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Disable manual proxy first. Preserve settings the user changed during the session.
	for i := len(changes) - 1; i >= 0; i-- {
		item := changes[i]
		current, err := p.backend.read(ctx, item.Applied.Key)
		if err != nil {
			return err
		}
		if current == item.Applied && current != item.Before {
			if err := p.backend.write(ctx, item.Before); err != nil {
				return err
			}
		}
	}
	if err := p.backend.notify(); err != nil {
		return err
	}
	if err := os.Remove(p.journal); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(p.journal))
}

// Apply a user toggle only to the same native session shown in the tile.
// All OS writes use the existing per-user ownership and restoration journal.
func (h *Coordinator) setSystemProxy(ctx context.Context, owner string, enabled bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := &h.engine
	if h.closed || !h.canProxy || e.in == nil || e.epoch != owner {
		return conflict("system proxy session unavailable")
	}
	if enabled == e.options.SystemProxy {
		return nil
	}
	if enabled {
		addr, err := net.ResolveTCPAddr("tcp4", e.in.listener.Address())
		if err != nil {
			return err
		}
		if h.proxyLock == nil {
			h.proxyLock, err = e.proxy.recoverOrClaim(true)
			if err != nil {
				return err
			}
		}
		if err := e.proxy.enable(ctx, addr); err != nil {
			return err
		}
	} else {
		if err := e.proxy.restore(); err != nil {
			return err
		}
		if h.proxyLock != nil {
			h.proxyLock.Close()
			h.proxyLock = nil
			e.proxy.journal = ""
		}
	}
	e.options.SystemProxy = enabled
	h.signal()
	return nil
}

//go:build (linux && !android) || windows

package desktophost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

const (
	maxProxyJournalBytes = 64 << 10
	// Older hosts admitted unbounded OS strings. Allow recovery of multi-MiB
	// records, while bounding both input bytes and the number of decoded keys.
	maxLegacyProxyJournalBytes = 8 << 20
)

var errProxyJournalTooLarge = errors.New("system proxy settings exceed the recovery journal limit")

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
	lock, err := p.claim(enable)
	if err != nil || lock == nil {
		return nil, err
	}
	if err := p.restore(); err != nil || !enable {
		p.journal = ""
		return nil, errors.Join(err, lock.Close())
	}
	return lock, nil
}

func (p *systemProxy) claim(enable bool) (*os.File, error) {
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
	return lock, nil
}

func (p systemProxy) enable(ctx context.Context, address *net.TCPAddr) error {
	if p.journal == "" {
		return errors.New("no system proxy ownership")
	}
	previous, err := p.recoveryChanges()
	if err != nil {
		return err
	}
	var changes []proxyChange
	for i, v := range p.backend.settings(address) {
		before, err := p.backend.read(ctx, v.Key)
		if err != nil {
			return err
		}
		// Size the new journal against the settings an owned recovery would
		// restore. An oversized re-enable must leave that journal and the OS intact.
		if previous != nil && before == previous[i].Applied {
			before = previous[i].Before
		}
		changes = append(changes, proxyChange{before, v})
	}
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	if len(data) > maxProxyJournalBytes {
		return errProxyJournalTooLarge
	}
	if err := p.restoreChanges(previous); err != nil {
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
	changes, err := p.recoveryChanges()
	if err != nil {
		return err
	}
	return p.restoreChanges(changes)
}

func (p systemProxy) recoveryChanges() ([]proxyChange, error) {
	if p.journal == "" {
		return nil, nil
	}
	data, err := readPrivateFile(p.journal, maxLegacyProxyJournalBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Validate the complete record before writing any account setting. Recovery
	// may only restore keys that this backend would have changed, in that order.
	keys := p.backend.settings(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1})
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('[') {
		return nil, errors.New("invalid system proxy recovery record")
	}
	changes := make([]proxyChange, len(keys))
	for i := range changes {
		if err := decoder.Decode(&changes[i]); err != nil {
			return nil, err
		}
		change := changes[i]
		if change.Applied.Key != keys[i].Key || change.Before.Key != change.Applied.Key ||
			!change.Applied.Present || change.Applied.Kind != keys[i].Kind {
			return nil, errors.New("invalid system proxy recovery setting")
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim(']') {
		return nil, errors.New("unexpected system proxy recovery settings")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("trailing system proxy recovery data")
	}
	return changes, nil
}

func (p systemProxy) restoreChanges(changes []proxyChange) error {
	if changes == nil {
		return nil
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
		claimed := h.proxyLock == nil
		if claimed {
			h.proxyLock, err = e.proxy.claim(true)
			if err != nil {
				return err
			}
		}
		if err := e.proxy.enable(ctx, addr); err != nil {
			if claimed && errors.Is(err, errProxyJournalTooLarge) {
				h.proxyLock.Close()
				h.proxyLock = nil
				e.proxy.journal = ""
			}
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

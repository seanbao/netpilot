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
var errProxyRecoverySetting = errors.New("invalid system proxy recovery setting")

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
	backend        proxyBackend
	journal        string
	restorePending bool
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
	previousProxy, previous, err := p.recoveryJournal()
	if err != nil {
		return err
	}
	var changes []proxyChange
	for _, v := range p.backend.settings(address) {
		before, err := p.backend.read(ctx, v.Key)
		if err != nil {
			return err
		}
		// Size the new journal against the settings an owned recovery would
		// restore. An oversized re-enable must leave that journal and the OS intact.
		for _, old := range previous {
			if before == old.Applied {
				before = old.Before
				break
			}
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
	if err := previousProxy.restoreChanges(previous); err != nil {
		return err
	}
	if err := atomicPrivateWrite(p.journal, data); err != nil {
		return err
	}
	for _, change := range changes {
		if err := p.writeVerified(ctx, change.Applied); err != nil {
			return errors.Join(err, p.restore())
		}
	}
	if err := p.backend.notify(); err != nil {
		return errors.Join(err, p.restore())
	}
	return nil
}

func (p systemProxy) writeVerified(ctx context.Context, value proxyValue) error {
	if err := p.backend.write(ctx, value); err != nil {
		return err
	}
	actual, err := p.backend.read(ctx, value.Key)
	if err == nil && actual != value {
		return errors.New("system proxy setting did not match the requested value")
	}
	return err
}

func (p systemProxy) restore() error {
	previousProxy, changes, err := p.recoveryJournal()
	if err != nil {
		return err
	}
	return previousProxy.restoreChanges(changes)
}

// A login can switch desktops after a crash. Match the entire legacy or KDE
// key sequence before restoring with its original backend under the same lock.
func (p systemProxy) recoveryJournal() (systemProxy, []proxyChange, error) {
	changes, err := p.recoveryChanges()
	if other, ok := p.backend.(interface{ alternateDesktop() proxyBackend }); ok && errors.Is(err, errProxyRecoverySetting) {
		p.backend = other.alternateDesktop()
		changes, err = p.recoveryChanges()
	}
	return p, changes, err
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
	changes := make([]proxyChange, 0, len(keys))
	for i := 0; i < len(keys); i++ {
		// Windows journals created before PAC support end after ProxyEnable.
		if i == len(keys)-1 && keys[i].Key == "AutoConfigURL" && !decoder.More() {
			break
		}
		var change proxyChange
		if err := decoder.Decode(&change); err != nil {
			return nil, err
		}
		// KDE hosts predating exception reversal wrote ProxyType directly
		// after NoProxyFor. They never owned ReversedException.
		if keys[i].Key == "ReversedException" && change.Applied.Key == "ProxyType" {
			i++
		}
		if change.Applied.Key != keys[i].Key || change.Before.Key != change.Applied.Key ||
			change.Applied.Present != keys[i].Present || change.Applied.Kind != keys[i].Kind ||
			(!change.Applied.Present && change.Applied != keys[i]) {
			return nil, errProxyRecoverySetting
		}
		changes = append(changes, change)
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
			if err := p.writeVerified(ctx, item.Before); err != nil {
				return err
			}
		}
	}
	if err := p.backend.notify(); err != nil {
		return err
	}
	return removePrivateRecord(p.journal)
}

func (h *Coordinator) releaseProxyLock() error {
	if h.proxyLock == nil {
		return nil
	}
	err := h.proxyLock.Close()
	h.proxyLock = nil
	h.engine.proxy.journal = ""
	return err
}

// Apply a user toggle only to the same native session shown in the tile.
// All OS writes use the existing per-user ownership and restoration journal.
func (h *Coordinator) setSystemProxy(ctx context.Context, owner string, enabled bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := &h.engine
	if h.closed || !h.canProxy || e.epoch != owner || (e.in == nil && (enabled || !e.proxy.restorePending)) {
		return conflict("system proxy session unavailable")
	}
	if enabled == e.options.SystemProxy && !e.proxy.restorePending {
		return nil
	}
	if enabled {
		if e.proxy.restorePending {
			return conflict("restore the previous system proxy settings first")
		}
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
			// A journal survives a partial apply or an uncertain rollback.
			// An absent journal means no mutation or a completed restoration.
			_, statErr := os.Lstat(e.proxy.journal)
			e.proxy.restorePending = !errors.Is(statErr, os.ErrNotExist)
			if e.proxy.restorePending {
				h.signal()
			} else if claimed {
				return errors.Join(err, h.releaseProxyLock())
			}
			return err
		}
	} else {
		if err := e.proxy.restore(); err != nil {
			e.proxy.restorePending = true
			h.signal()
			return err
		}
		e.proxy.restorePending = false
		e.options.SystemProxy = false
		h.signal()
		return h.releaseProxyLock()
	}
	e.options.SystemProxy = enabled
	h.signal()
	return nil
}

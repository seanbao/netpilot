package resource

import (
	"errors"
	"path/filepath"
	"sync/atomic"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	P "github.com/metacubex/mihomo/constant/provider"
)

var ErrCandidateEffectsChanged = errors.New("provider resource effects owner or accepted content changed")

// CandidateEffectsContext is bound to an exact canonical provider object. The
// accepted-content generation is separate from its activation generation.
// Its payload below is protected by Fetcher.loadBufMutex; validation reads the
// generation atomically and never waits for HTTP or parsing inside ControlWriter.
type CandidateEffectsContext struct {
	owner            *ruleauthority.ProviderOwner
	change           ruleauthority.Change
	activation       uint64
	generation       atomic.Uint64
	subscriptionName string
	onAccepted       func(*HTTPReceipt)
	target           PublicationTarget
	hasTarget, write bool
	data             []byte
	receipts         []*HTTPReceipt
}

func (f *Fetcher[V]) BindEffects(owner *ruleauthority.ProviderOwner, change ruleauthority.Change, subscriptionName string, onAccepted func(*HTTPReceipt)) {
	f.effects = &CandidateEffectsContext{owner: owner, change: change, activation: owner.Activation(), subscriptionName: subscriptionName, onAccepted: onAccepted}
}

// PrepareEffects joins only this provider's accepted private effects to the
// configuration's one file/KV plan. The original read versions are retained.
func (f *Fetcher[V]) PrepareEffects(files *Publication, batch *cachefile.ResourceEffectsBatch) (validate func() error, hasMetadata bool, err error) {
	f.loadBufMutex.Lock()
	defer f.loadBufMutex.Unlock()
	e := f.effects
	if e == nil || e.owner.Published(e.change) {
		return func() error { return nil }, false, nil
	}
	activation, generation := e.activation, e.generation.Load()
	if e.hasTarget {
		if e.write {
			data := e.data
			if data == nil && e.target.Exists() {
				// A 304 after a warm read can request a timestamp update.
				// Prepare still fences these bytes against the original target.
				var captured PublicationTarget
				captured, data, err = f.readEffectsTarget()
				if err != nil {
					return nil, false, err
				}
				if captured.Path() != e.target.Path() || !captured.fileVersion().same(e.target.fileVersion()) {
					return nil, false, ErrPublicationTargetChanged
				}
			}
			err = files.Prepare(e.target, data, fileMode)
		} else {
			err = files.Observe(e.target)
		}
		if err != nil {
			return nil, false, err
		}
	}
	for _, receipt := range e.receipts {
		if err = StageHTTPReceipt(batch, receipt); err != nil {
			return nil, false, err
		}
		hasMetadata = hasMetadata || receipt.HasEffects()
	}
	return func() error {
		f.lifecycleMu.Lock()
		closed := f.closed
		f.lifecycleMu.Unlock()
		if closed {
			return ErrCandidateEffectsChanged
		}
		if e.hasTarget && f.vehicle.Type() == P.File {
			resolved, err := filepath.EvalSymlinks(f.vehicle.Path())
			if err != nil || resolved != e.target.Path() {
				return ErrPublicationTargetChanged
			}
		}
		if !e.owner.ActivationMatches(activation) || e.generation.Load() != generation || e.owner.Published(e.change) {
			return ErrCandidateEffectsChanged
		}
		return nil
	}, hasMetadata, nil
}

func (f *Fetcher[V]) readEffectsTarget() (PublicationTarget, []byte, error) {
	path := f.vehicle.Path()
	if f.vehicle.Type() == P.File {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			path = resolved
		}
	}
	return ReadPublicationTargetWithParents(path)
}

// StartPublished starts background producers only after the source has ended
// and the control writer has been released. Repeated calls are harmless.
func (f *Fetcher[V]) StartPublished() error {
	f.loadBufMutex.Lock()
	if e := f.effects; e != nil && e.owner.Published(e.change) {
		e.data, e.receipts = nil, nil
		e.hasTarget, e.write = false, false
	}
	f.loadBufMutex.Unlock()
	return f.startPullLoop(false)
}

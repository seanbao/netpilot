package mihomo

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

const (
	// Matches Core's bounded current confirmed-grant collection. A collection
	// is prepared on the control lane, never rebuilt by the flow selector.
	MaxScopedEnhancementCollectionSessions = 64
	scopedEnhancementCollectionBudget      = 2 * time.Second
)

var ErrScopedEnhancementCollectionConflict = errors.New("scoped enhancement: installed collection changed")

// This opaque process-local handle is an exact registry replacement token,
// not JSON, consent or a snapshot which can reproduce execution authority.
// Copies share one retirement state. Planning and the complete lease cohort
// come only from Core's independently issued opaque confirmed collection.
type ScopedEnhancementExecutionCollection struct {
	private *scopedEnhancementExecutionCollection
}

type scopedEnhancementExecutionCollection struct {
	core      *appservice.RuntimeEnhancementExecutionCollection
	binding   appservice.RuntimeEnhancementExecutionCollectionBinding
	set       *installedScopedEnhancementSet
	deadline  int64
	handoffs  scopedTCPHandoffs
	renewing  atomic.Pointer[scopedTCPRenewal]
	installed atomic.Bool
	retired   atomic.Bool
	expired   atomic.Bool // Observed shared deadline never revives on clock rollback.
}

func (ScopedEnhancementExecutionCollection) MarshalJSON() ([]byte, error) {
	return nil, ErrScopedEnhancementUnavailable
}

func (*ScopedEnhancementExecutionCollection) UnmarshalJSON([]byte) error {
	return ErrScopedEnhancementUnavailable
}

func (c *ScopedEnhancementExecutionCollection) Len() int {
	if c == nil || c.private == nil || c.private.set == nil {
		return 0
	}
	return len(c.private.set.sessions)
}

func (c *ScopedEnhancementExecutionCollection) ValidUntilUnixMS() int64 {
	if c == nil || c.private == nil {
		return 0
	}
	return c.private.deadline
}

// Installed describes only the exact registry relation. It does not assert
// that a lease, current source or a particular flow remains executable.
func (c *ScopedEnhancementExecutionCollection) Installed() bool {
	return c != nil && c.private != nil && c.private.installed.Load() && !c.private.retired.Load() &&
		installedScopedEnhancements.Load() == c.private.set
}

// PreparedWith checks the exact three handles, not names or descriptive
// bindings. Current on the native collection also validates its Core and
// therefore the same learner's owner. This predicate alone grants nothing.
func (c *ScopedEnhancementExecutionCollection) PreparedWith(core *appservice.RuntimeEnhancementExecutionCollection, learner *appservice.RuntimeEnhancementTargetLearner) bool {
	if c == nil || c.private == nil || c.private.core != core || !learner.BelongsTo(core) ||
		c.private.set == nil || len(c.private.set.sessions) == 0 {
		return false
	}
	for _, s := range c.private.set.sessions {
		if s == nil || s.collection != core || s.selectionLearner() != learner {
			return false
		}
	}
	return true
}

// RegistryEmpty is read-only recovery metadata after Stop/source lifecycle
// clearing. Initial installation still rechecks under the install mutex, so
// observing empty cannot clobber a raced unrelated explicit installation.
func ScopedEnhancementExecutionRegistryEmpty() bool {
	set := installedScopedEnhancements.Load()
	return set == nil || len(set.sessions) == 0
}

// Current is a control-lane check, not a per-flow collection traversal. The
// actual selected actor independently checks its own opaque lease/native/DNS
// fences. The aggregate deadline is cooperative; native locks and trusted
// validators are not claimed to be preemptible hard-latency boundaries.
func (c *ScopedEnhancementExecutionCollection) Current() bool {
	if c == nil || c.private == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), scopedEnhancementCollectionBudget)
	defer cancel()
	return validateScopedEnhancementCollection(ctx, c.private) == nil
}

// Only an observed failure to acquire a shared control resource is
// retryable. An expired grant, a different publication and bad evidence
// never become contention simply because the machine is busy.
var errScopedControlBusy = errors.Join(ErrScopedEnhancementUnavailable, appservice.ErrRuntimeEnhancementControlBusy)

func checkScopedControlCore(ctx context.Context, core *appservice.RuntimeEnhancementExecutionCollection) error {
	current, reason := core.CurrentWithReason()
	if ctx.Err() != nil {
		return ErrScopedEnhancementUnavailable
	}
	if !current {
		if reason == "scoped_cohort_current_validator_busy" {
			return errScopedControlBusy
		}
		return ErrScopedEnhancementUnavailable
	}
	return nil
}

func validateScopedEnhancementCollection(ctx context.Context, p *scopedEnhancementExecutionCollection) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrScopedEnhancementUnavailable
		}
	}()
	if ctx == nil || ctx.Err() != nil || p == nil || p.core == nil || p.set == nil || p.retired.Load() ||
		p.expired.Load() ||
		len(p.set.sessions) == 0 || len(p.set.sessions) > MaxScopedEnhancementCollectionSessions ||
		p.installed.Load() && installedScopedEnhancements.Load() != p.set {
		return ErrScopedEnhancementUnavailable
	}
	// The immutable cohort validates all exact leases and one shared source
	// after the mobile checks. No successful check survives this call.
	for _, session := range p.set.sessions {
		if ctx.Err() != nil || session == nil || session.collection != p.core ||
			!p.core.ContainsLease(session.lease) {
			return ErrScopedEnhancementUnavailable
		}
		var reason string
		if !session.nativeCurrent(&reason) {
			if reason == "scoped_current_operations_busy" || reason == "scoped_current_state_busy" {
				return errScopedControlBusy
			}
			return ErrScopedEnhancementUnavailable
		}
	}
	if err := checkScopedControlCore(ctx, p.core); err != nil {
		return err
	}
	for _, session := range p.set.sessions {
		if !session.finalCurrent(nil) {
			return ErrScopedEnhancementUnavailable
		}
	}
	if ctx.Err() != nil || p.retired.Load() {
		return ErrScopedEnhancementUnavailable
	}
	return nil
}

// Final constant-size fence shared by every actor. Expiry does not surrender
// registry ownership: the controller may still replace this exact expired
// token, but clock rollback cannot revive its old actors.
func scopedEnhancementInstallationCurrent(p *scopedEnhancementExecutionCollection, now int64) bool {
	if p == nil {
		return true // The independent singleton lane keeps its existing fences.
	}
	if p.retired.Load() || p.expired.Load() || p.installed.Load() && installedScopedEnhancements.Load() != p.set {
		return false
	}
	if p.deadline <= 0 || now >= p.deadline {
		p.expired.Store(true)
		return false
	}
	return true
}

// Prepare is all-or-nothing. It does not accept caller-selected record IDs,
// renew a prior actor, discard an unsupported declaration, or publish a
// partial cohort. Empty confirmed collections require the explicit clear API.
func PrepareScopedEnhancementExecutionCollection(parent context.Context, core *appservice.RuntimeEnhancementExecutionCollection, health *ScopedEnhancementLearnerHealthHandle) (collection *ScopedEnhancementExecutionCollection, err error) {
	if health == nil {
		return prepareScopedEnhancementExecutionCollection(parent, core, nil)
	}
	if !health.learner.BelongsTo(core) {
		return nil, ErrScopedEnhancementUnavailable
	}
	// Do not keep a caller-owned wrapper which could be reassigned.
	return prepareScopedEnhancementExecutionCollection(parent, core, ScopedEnhancementLearnerHealth(health.learner))
}

// Only package-local host fixtures can supply a structural test reader. The
// public composition accepts the concrete opaque Core learner handle only.
func prepareScopedEnhancementExecutionCollection(parent context.Context, core *appservice.RuntimeEnhancementExecutionCollection, health scopedEnhancementHealthReader) (collection *ScopedEnhancementExecutionCollection, err error) {
	defer func() {
		if recover() != nil {
			collection, err = nil, ErrScopedEnhancementUnavailable
		}
	}()
	if parent == nil || parent.Err() != nil || core == nil {
		return nil, ErrScopedEnhancementUnavailable
	}
	ctx, cancel := context.WithTimeout(parent, scopedEnhancementCollectionBudget)
	defer cancel()
	if err := checkScopedControlCore(ctx, core); err != nil {
		return nil, err
	}
	leases, binding, input := core.Leases(), core.Binding(), core.Planning()
	if len(leases) == 0 || len(leases) > MaxScopedEnhancementCollectionSessions {
		return nil, ErrScopedEnhancementUnavailable
	}
	planning := ScopedEnhancementPlanningContext{Profile: input.Profile, Generation: input.Generation,
		Behavior: input.Behavior, Network: input.Network, health: health}
	if !operations.TryRLock() {
		return nil, errScopedControlBusy
	}
	native := currentRouteNativeInspection
	operations.RUnlock()
	projection, err := projectScopedEnhancementNative(ctx, native)
	if err != nil {
		return nil, err
	}
	// Core's canonical ranking context is network:<hash>; Android's captured
	// DNS provenance has its independently defined generation/epoch vocabulary.
	// Derive the expected DNS IDs only from this opaque Core cohort's observed
	// scalar context, never from caller names or replacement permission facts.
	projection.core = core
	projection.dnsNetworkContextID = fmt.Sprintf("dns-network-v1:%d:%d", input.Network.AndroidNetworkGeneration, input.Network.Generation)
	projection.dnsContextID = fmt.Sprintf("%s:dns:%d", projection.dnsNetworkContextID, input.Network.DNSEpoch)
	p := &scopedEnhancementExecutionCollection{core: core, binding: binding, deadline: binding.ValidUntilUnixMS}
	p.set = &installedScopedEnhancementSet{collection: p, sessions: make([]*ScopedEnhancementExecution, 0, len(leases))}
	records, scopes := make(map[string]bool, len(leases)), make(map[string]bool, len(leases))
	for _, lease := range leases {
		if ctx.Err() != nil || lease == nil {
			return nil, ErrScopedEnhancementUnavailable
		}
		b := lease.Binding()
		if b.RecordID == "" || records[b.RecordID] || b.ScopeSHA256 == "" || scopes[b.ScopeSHA256] ||
			b.ProfileID != binding.ProfileID || b.ProfileContentSHA256 != binding.ProfileContentSHA256 ||
			b.ConfigurationRevision != binding.ConfigurationRevision || b.CatalogIdentitySHA256 != binding.CatalogIdentitySHA256 ||
			b.CollectionRevision != binding.CollectionRevision || b.Publication != binding.Publication ||
			b.CaptureID != binding.CaptureID || b.CatalogCaptureID != binding.CatalogCaptureID || b.IssuedAtUnixMS != binding.IssuedAtUnixMS {
			return nil, ErrScopedEnhancementUnavailable
		}
		records[b.RecordID], scopes[b.ScopeSHA256] = true, true
		session, err := prepareScopedEnhancementExecution(ctx, lease, planning, projection)
		if err != nil {
			return nil, err
		}
		// Individual sockets must not continue a partial old cohort after a
		// sibling's confirmed authority expires or changes. This opaque Core
		// check is scalar/source-only and is always outside operations.
		session.collection = core
		session.installation = p
		if len(p.set.sessions) != 0 {
			first := p.set.sessions[0]
			if session.native != first.native || session.dns != first.dns || session.owner != first.owner || session.facts.Source != first.facts.Source {
				return nil, ErrScopedEnhancementUnavailable
			}
		}
		if session.binding.ValidUntilUnixMS < p.deadline {
			p.deadline = session.binding.ValidUntilUnixMS
		}
		p.set.sessions = append(p.set.sessions, session)
	}
	if err := validateScopedEnhancementCollection(ctx, p); err != nil {
		return nil, err
	}
	return &ScopedEnhancementExecutionCollection{private: p}, nil
}

func scopedEnhancementCollectionExpected(prior *installedScopedEnhancementSet, expected *ScopedEnhancementExecutionCollection) bool {
	if expected == nil {
		return prior == nil || len(prior.sessions) == 0
	}
	return expected.private != nil && expected.private.installed.Load() && prior == expected.private.set &&
		prior != nil && prior.collection == expected.private
}

// Install atomically replaces exactly the caller's previous owned collection.
// A failed preparation/current check/CAS leaves the prior registry and actors
// untouched. No unknown or empty collection silently clears singleton scopes.
func InstallScopedEnhancementExecutionCollection(parent context.Context, next, expected *ScopedEnhancementExecutionCollection) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrScopedEnhancementUnavailable
		}
	}()
	if parent == nil || parent.Err() != nil || next == nil || next.private == nil || next.private.installed.Load() || next.private.retired.Load() {
		return ErrScopedEnhancementUnavailable
	}
	ctx, cancel := context.WithTimeout(parent, scopedEnhancementCollectionBudget)
	defer cancel()
	if !scopedEnhancementInstallMu.TryLock() {
		return errScopedControlBusy
	}
	defer scopedEnhancementInstallMu.Unlock()
	// Recheck one-shot state after acquiring custody: another concurrent
	// installer may have published this same private token since the precheck.
	if next.private.installed.Load() || next.private.retired.Load() {
		return ErrScopedEnhancementUnavailable
	}
	prior := installedScopedEnhancements.Load()
	if !scopedEnhancementCollectionExpected(prior, expected) {
		return ErrScopedEnhancementCollectionConflict
	}
	if err := validateScopedEnhancementCollection(ctx, next.private); err != nil {
		return err
	}
	if prior != nil {
		for _, session := range next.private.set.sessions {
			for _, old := range prior.sessions {
				if !inheritScopedChainGuards(session, old) {
					return errScopedControlBusy
				}
			}
		}
	}
	next.private.installed.Store(true)
	installedScopedEnhancements.Store(next.private.set)
	releaseUnderlayStarts(scopedListener(next.private.set))
	retireScopedEnhancementCollectionHandle(prior)
	if prior != nil {
		for _, session := range prior.sessions {
			session.retired.Store(true)
		}
	}
	return nil
}

// Clear requires Core's current, coherent empty collection and the exact old
// native installation token. Literal/nil/unknown collections cannot clear
// unrelated explicit routing operations. Lifecycle Stop uses its separate
// unconditional internal clear, not this desired-state API.
func ClearScopedEnhancementExecutionCollection(parent context.Context, empty *appservice.RuntimeEnhancementExecutionCollection, expected *ScopedEnhancementExecutionCollection) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrScopedEnhancementUnavailable
		}
	}()
	if parent == nil || parent.Err() != nil || empty == nil || expected == nil || expected.private == nil {
		return ErrScopedEnhancementUnavailable
	}
	ctx, cancel := context.WithTimeout(parent, scopedEnhancementCollectionBudget)
	defer cancel()
	if !scopedEnhancementInstallMu.TryLock() {
		return errScopedControlBusy
	}
	defer scopedEnhancementInstallMu.Unlock()
	prior := installedScopedEnhancements.Load()
	if !scopedEnhancementCollectionExpected(prior, expected) {
		return ErrScopedEnhancementCollectionConflict
	}
	if err := checkScopedControlCore(ctx, empty); err != nil {
		return err
	}
	if len(empty.Leases()) != 0 || ctx.Err() != nil || empty.Binding().ProfileID != expected.private.binding.ProfileID {
		return ErrScopedEnhancementUnavailable
	}
	installedScopedEnhancements.Store(nil)
	retireScopedEnhancementCollectionHandle(prior)
	for _, session := range prior.sessions {
		session.retired.Store(true)
	}
	return nil
}

// Registry mutations invalidate the collection CAS handle even when a legacy
// singleton operation retains some individual sessions. Only actors actually
// removed by the mutation are retired by that mutation's owner.
func retireScopedEnhancementCollectionHandle(prior *installedScopedEnhancementSet) {
	if prior != nil && prior.collection != nil {
		prior.collection.retired.Store(true)
	}
}

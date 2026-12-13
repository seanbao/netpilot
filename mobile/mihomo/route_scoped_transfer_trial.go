package mihomo

import (
	"context"
	"sync"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// This registry belongs to the actual native owner, not a replaceable read
// capture or published selection. Rebinding the same owner uses its original
// registry, so neither repeated reads nor repeated plans replenish credits.
type scopedEnhancementTransferTrialBudget struct {
	registry     *nativeTransferTrialRegistry
	metadata     appservice.RuntimeEnhancementTransferTrialMetadata
	used, active uint32
	retired      bool
	trial        *appservice.RuntimeEnhancementTransferTrial
	session      *ScopedEnhancementExecution
	target       routing.TargetIdentity
}

type scopedEnhancementTransferTrialAdmission struct {
	successorTicket  *appservice.RuntimeEnhancementTargetSelectionTicket
	fallbackIdentity string
	session          *ScopedEnhancementExecution
	trial            *appservice.RuntimeEnhancementTransferTrial
	budget           *scopedEnhancementTransferTrialBudget
}

func prepareScopedEnhancementTransferTrial(s *ScopedEnhancementExecution, trial *appservice.RuntimeEnhancementTransferTrial, target routing.TargetIdentity) *scopedEnhancementTransferTrialAdmission {
	return prepareScopedEnhancementTransferTrialWithContext(context.Background(), s, trial, target)
}

func prepareScopedEnhancementTransferTrialWithContext(ctx context.Context, s *ScopedEnhancementExecution, trial *appservice.RuntimeEnhancementTransferTrial, target routing.TargetIdentity) *scopedEnhancementTransferTrialAdmission {
	if ctx == nil || ctx.Err() != nil || s == nil || trial == nil || s.owner == nil || s.owner.transferTrials == nil || !trial.CurrentWithContext(ctx) {
		return nil
	}
	current := false
	if _, bounded := ctx.Deadline(); bounded {
		current, _ = s.CurrentWithContextFor(ctx, s)
	} else {
		current = s.Current()
	}
	if !current {
		return nil
	}
	m := trial.Metadata()
	now := time.Now().UnixMilli()
	if m.IdentitySHA256 == "" || m.BaselineIdentity == "" || m.CandidateIdentity == "" || m.BaselineIdentity == m.CandidateIdentity ||
		now < m.IssuedAtUnixMS || now >= m.ValidUntilUnixMS || m.MaxNewConnections == 0 || m.MaxNewConnections > 8 ||
		m.MaxConcurrentConnections != 1 || m.MaxConcurrentConnections > m.MaxNewConnections || m.DialTimeoutMS < 100 || m.DialTimeoutMS > 5000 {
		return nil
	}
	r := s.owner.transferTrials
	if !r.mu.TryLock() {
		return nil
	}
	defer r.mu.Unlock()
	if now < r.clock {
		return nil
	}
	r.clock = now
	budget := r.scopedEntries[m.IdentitySHA256]
	if budget != nil && (budget.metadata != m || budget.trial != trial || budget.target != target || budget.session == nil || budget.session.owner != s.owner) {
		return nil
	}
	if budget == nil {
		if !r.makeTrialRoomLocked(now) {
			return nil
		}
		if r.scopedEntries == nil {
			r.scopedEntries = make(map[string]*scopedEnhancementTransferTrialBudget)
		}
		budget = &scopedEnhancementTransferTrialBudget{registry: r, metadata: m, trial: trial, session: s, target: target}
		r.scopedEntries[m.IdentitySHA256] = budget
	}
	return &scopedEnhancementTransferTrialAdmission{session: s, trial: trial, budget: budget}
}

func (a *scopedEnhancementTransferTrialAdmission) Current() bool {
	return a != nil && a.session != nil && a.trial != nil && a.budget != nil && a.trial.Current() && a.session.Current() && (a.successorTicket == nil || a.successorFallbackCurrent(context.Background(), a.fallbackIdentity))
}
func (a *scopedEnhancementTransferTrialAdmission) CurrentWithContext(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil || a == nil || a.session == nil || a.trial == nil || a.budget == nil || !a.trial.CurrentWithContext(ctx) {
		return false
	}
	if a.successorTicket != nil && !a.successorFallbackCurrent(ctx, a.fallbackIdentity) {
		return false
	}
	if _, bounded := ctx.Deadline(); !bounded {
		return a.session.Current()
	}
	current, _ := a.session.CurrentWithContextFor(ctx, a.session)
	return current && ctx.Err() == nil
}
func (a *scopedEnhancementTransferTrialAdmission) CurrentWithContextFor(ctx context.Context, original interface{ Current() bool }) bool {
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	if original != a {
		return original.Current()
	}
	return a.CurrentWithContext(ctx)
}
func (a *scopedEnhancementTransferTrialAdmission) FallbackIdentity() string {
	return a.fallbackIdentity
}

func (a *scopedEnhancementTransferTrialAdmission) successorFallbackCurrent(ctx context.Context, id string) bool {
	return a != nil && a.successorTicket != nil && id != "" && id == a.fallbackIdentity && a.successorTicket.SuccessorTransferFallbackCurrent(ctx, a.trial, id)
}

func (a *scopedEnhancementTransferTrialAdmission) CandidateIdentity() string {
	if a == nil || a.budget == nil {
		return ""
	}
	return a.budget.metadata.CandidateIdentity
}
func (a *scopedEnhancementTransferTrialAdmission) BaselineIdentity() string {
	if a == nil || a.budget == nil {
		return ""
	}
	return a.budget.metadata.BaselineIdentity
}
func (a *scopedEnhancementTransferTrialAdmission) DialTimeoutMS() uint32 {
	if a == nil || a.budget == nil {
		return 0
	}
	return a.budget.metadata.DialTimeoutMS
}
func (a *scopedEnhancementTransferTrialAdmission) Reserve() (func(), bool) {
	return a.ReserveWithContext(context.Background())
}
func (a *scopedEnhancementTransferTrialAdmission) ReserveWithContext(ctx context.Context) (func(), bool) {
	if !a.CurrentWithContext(ctx) {
		return nil, false
	}
	b := a.budget
	r := b.registry
	now := time.Now().UnixMilli()
	if !r.mu.TryLock() {
		return nil, false
	}
	if now < r.clock || b.retired || r.scopedEntries[b.metadata.IdentitySHA256] != b || now < b.metadata.IssuedAtUnixMS || now >= b.metadata.ValidUntilUnixMS ||
		b.used >= b.metadata.MaxNewConnections || b.active >= b.metadata.MaxConcurrentConnections {
		r.mu.Unlock()
		return nil, false
	}
	r.clock = now
	b.used++
	b.active++
	r.mu.Unlock()
	var once sync.Once
	release := func() { once.Do(func() { r.mu.Lock(); b.active--; r.mu.Unlock() }) }
	if !a.CurrentWithContext(ctx) {
		release()
		return nil, false
	}
	return release, true
}

func (a *scopedEnhancementTransferTrialAdmission) ReserveWithContextFor(ctx context.Context, original interface{ Reserve() (func(), bool) }) (func(), bool) {
	if ctx == nil || ctx.Err() != nil {
		return nil, false
	}
	if original != a {
		return original.Reserve()
	}
	return a.ReserveWithContext(ctx)
}

func (a *scopedEnhancementTransferTrialAdmission) Retire() {
	if a == nil || a.budget == nil {
		return
	}
	r := a.budget.registry
	r.mu.Lock()
	a.budget.retired = true
	r.mu.Unlock()
}

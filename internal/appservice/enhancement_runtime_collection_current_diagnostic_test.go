package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// These tests use a cohort issued by the existing Core fixture. The deliberately
// changed private scalar fences below are negative unit-port models, not proof
// of a real Android/native source occurrence or a new way to issue authority.
func enhancementCollectionDiagnosticFixture(t *testing.T) (*RuntimeEnhancementExecutionCollection, *enhancementExecutionTestReader, time.Time) {
	t.Helper()
	svc, q, reader, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 861100)
	currentTime := now.Add(2 * time.Millisecond)
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return currentTime })
	if len(c.private.leases) != 1 || len(c.private.store.enhancementGrantCommitted) != 1 {
		t.Fatal("diagnostic controls require a real committed Core cohort")
	}
	return c, reader, currentTime
}

func TestEnhancementExecutionParentContextClampsCollectionAndLease(t *testing.T) {
	for _, target := range []string{"collection", "lease"} {
		t.Run(target, func(t *testing.T) {
			c, reader, _ := enhancementCollectionDiagnosticFixture(t)
			parent, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
			defer cancel()
			deadline, _ := parent.Deadline()
			reader.onSource = func(ctx context.Context) {
				actual, bounded := ctx.Deadline()
				if !bounded || !actual.Equal(deadline) || !RuntimeEnhancementExecutionSourceMayWait(ctx) {
					t.Fatal("source wait renewed the original caller deadline", actual, deadline)
				}
				cancel()
				<-ctx.Done()
			}
			calls := reader.sourceCalls.Load()
			current := false
			if target == "collection" {
				current, _ = c.CurrentWithContext(parent)
			} else {
				current = c.private.leases[0].CurrentWithContext(parent)
			}
			if current || reader.sourceCalls.Load()-calls != 1 || c.private.retired.Load() || c.private.leases[0].private.retired.Load() {
				t.Fatal("parent cancellation waited/retried or consumed authority", current, reader.sourceCalls.Load()-calls)
			}
			reader.onSource = nil
			reader.onSource = func(ctx context.Context) {
				if RuntimeEnhancementExecutionSourceMayWait(ctx) {
					t.Fatal("ordinary Current acquired source-wait intent from its synthetic Core deadline")
				}
			}
			if !c.Current() || !c.private.leases[0].Current() {
				t.Fatal("caller cancellation retired the original committed authority")
			}
		})
	}
}

// Frozen original bool-only predicate sequence from the pre-edit source
// 61f966d1d9946a24a46ed2a70f2031eca1e46697df5d7a45472baee0eb8ad2fc.
// Test only: this cannot be called by Mobile and does not issue a cohort.
func enhancementCollectionOriginalCurrentDiagnosticOracle(c *RuntimeEnhancementExecutionCollection) bool {
	if c == nil || c.private == nil {
		return false
	}
	p := c.private
	if p.retired.Load() || p.store == nil || p.clock == nil || p.validator == nil || !p.store.mu.TryLock() {
		return false
	}
	defer p.store.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), runtimeEnhancementExecutionCheckBudget)
	defer cancel()
	reject := func() bool { p.retired.Store(true); return false }
	now, store := p.clock(), p.store
	if now.UnixMilli() < store.enhancementRuntimeClockUnixMS || store.state.EnhancementGrants != nil && now.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		store.enhancementGrantCommitted = nil
		return reject()
	}
	version := store.versionLocked()
	if now.Before(p.issued) || !now.Before(p.deadline) || now.UnixMilli() >= p.binding.ValidUntilUnixMS ||
		store.lifecycle != stateLifecycleOpen || store.durabilityUncertain || store.state.EnhancementGrants == nil ||
		version.Lineage != p.binding.SourceStateVersion.Lineage || version.Generation < p.lastGeneration.Load() ||
		store.state.EnhancementGrants.Epoch != p.collectionEpoch || len(p.leases) > maxEnhancementGrantCurrent ||
		len(store.state.EnhancementGrants.Slots) > maxEnhancementGrantCurrent+maxEnhancementGrantTerminal || len(store.enhancementGrantCommitted) > maxEnhancementGrantCurrent ||
		store.runtimeCatalogAccepted != p.catalog || p.catalog == nil || p.catalog.Publication != p.binding.Publication ||
		p.catalog.CaptureID != p.binding.CatalogCaptureID || p.catalog.Catalog.IdentitySHA256 != p.binding.CatalogIdentitySHA256 {
		return reject()
	}
	profile, ok := store.state.Profiles[p.binding.ProfileID]
	if !ok || profile.Profile == nil || profile.Profile.ContentSHA256 != p.binding.ProfileContentSHA256 || profile.ContentRef.ContentSHA256 != p.binding.ProfileContentSHA256 {
		return reject()
	}
	for _, lease := range p.leases {
		if ctx.Err() != nil {
			return false
		}
		if lease == nil || lease.private == nil || lease.private.retired.Load() || !runtimeEnhancementExecutionCoreCurrentLocked(lease.private, now) {
			return reject()
		}
	}
	if err := p.validator.ValidateRuntimeEnhancementExecutionSource(ctx, p.source); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return false
		}
		return reject()
	}
	after := p.clock()
	if after.Before(now) || after.UnixMilli() < store.enhancementRuntimeClockUnixMS || !after.Before(p.deadline) || after.UnixMilli() >= p.binding.ValidUntilUnixMS {
		return reject()
	}
	store.enhancementRuntimeClockUnixMS = after.UnixMilli()
	p.lastGeneration.Store(version.Generation)
	for _, lease := range p.leases {
		lease.private.lastGeneration.Store(version.Generation)
	}
	return ctx.Err() == nil && !p.retired.Load()
}

func TestEnhancementExecutionCollectionCurrentDiagnosticSuccessSingleCheck(t *testing.T) {
	for _, mode := range []string{"original_oracle", "current", "diagnostic"} {
		t.Run(mode, func(t *testing.T) {
			c, r, now := enhancementCollectionDiagnosticFixture(t)
			store := c.private.store
			before, version := cloneStateFile(store.state), store.versionLocked()
			reads, refreshes, calls := r.graphReads, r.refreshes, r.sourceCalls.Load()
			clockCalls := 0
			c.private.clock = func() time.Time {
				clockCalls++
				if clockCalls == 2 {
					return now.Add(time.Millisecond)
				}
				return now
			}
			c.private.lastGeneration.Store(c.private.lastGeneration.Load() - 1)
			c.private.leases[0].private.lastGeneration.Store(c.private.leases[0].private.lastGeneration.Load() - 1)
			var current bool
			if mode == "diagnostic" {
				var reason string
				current, reason = c.CurrentWithReason()
				if reason != "scoped_cohort_current_current" {
					t.Fatal("unexpected success reason", reason)
				}
			} else if mode == "original_oracle" {
				current = enhancementCollectionOriginalCurrentDiagnosticOracle(c)
			} else {
				current = c.Current()
			}
			observedFloor := store.enhancementRuntimeClockUnixMS
			if mode != "original_oracle" {
				observedFloor = store.runtimeAuthority.clockFloor.Load()
			}
			if !current || clockCalls != 2 || r.sourceCalls.Load()-calls != 1 || !r.bounded.Load() ||
				r.graphReads != reads || r.refreshes != refreshes || c.private.retired.Load() ||
				observedFloor != now.Add(time.Millisecond).UnixMilli() ||
				c.private.lastGeneration.Load() != version.Generation || c.private.leases[0].private.lastGeneration.Load() != version.Generation ||
				store.versionLocked() != version || !reflect.DeepEqual(before, store.state) {
				t.Fatal("diagnostic changed original successful current check or its compact side effects")
			}
			if !store.mu.TryLock() {
				t.Fatal("current did not release original Core lock")
			}
			store.mu.Unlock()
		})
	}
}

func TestEnhancementExecutionCollectionCurrentDiagnosticFirstPredicateEquivalent(t *testing.T) {
	controls := []string{
		"retired", "store_nil", "clock_nil", "validator_nil", "store_busy", "runtime_clock_rollback", "grant_clock_rollback",
		"before_issued", "deadline", "binding_deadline", "lifecycle", "durability", "collection_nil", "lineage", "generation",
		"collection_epoch", "lease_capacity", "slot_capacity", "committed_capacity", "catalog_pointer", "catalog_nil", "publication",
		"catalog_capture", "catalog_identity", "profile_missing", "profile_nil", "profile_hash", "profile_ref_hash",
		"lease_context", "lease_nil", "lease_private_nil", "lease_retired", "lease_core_current", "validator_context",
		"validator_transient", "validator_source", "after_clock_rollback", "after_runtime_clock_rollback", "after_deadline",
		"after_binding_deadline", "final_context", "final_retired",
	}
	for _, control := range controls {
		t.Run(control, func(t *testing.T) {
			for _, mode := range []string{"original_oracle", "current", "diagnostic"} {
				t.Run(mode, func(t *testing.T) {
					c, r, now := enhancementCollectionDiagnosticFixture(t)
					p, store := c.private, c.private.store
					clockCalls := 0
					first, after := now, now
					var finalContext context.Context
					p.clock = func() time.Time {
						clockCalls++
						if control == "lease_context" && clockCalls == 1 {
							time.Sleep(runtimeEnhancementExecutionCheckBudget + 2*time.Millisecond)
						}
						if clockCalls == 2 {
							if control == "final_context" {
								<-finalContext.Done()
							}
							return after
						}
						return first
					}
					transient, beforeClock, afterClock := false, false, false
					switch control {
					case "retired":
						p.retired.Store(true)
						p.store = nil // Original short-circuit must report retired first.
						beforeClock = true
					case "store_nil":
						p.store = nil
						beforeClock, transient = true, true
					case "clock_nil":
						p.clock = nil
						beforeClock, transient = true, true
					case "validator_nil":
						p.validator = nil
						beforeClock, transient = true, true
					case "store_busy":
						store.mu.Lock()
						defer store.mu.Unlock()
						beforeClock, transient = true, true
					case "runtime_clock_rollback":
						store.enhancementRuntimeClockUnixMS = now.Add(time.Millisecond).UnixMilli()
						store.state.EnhancementGrants.ClockUnixMS = now.Add(time.Millisecond).UnixMilli()
					case "grant_clock_rollback":
						store.state.EnhancementGrants.ClockUnixMS = now.Add(time.Millisecond).UnixMilli()
					case "before_issued":
						p.issued = now.Add(time.Millisecond)
					case "deadline":
						p.deadline = now
					case "binding_deadline":
						p.binding.ValidUntilUnixMS = now.UnixMilli()
					case "lifecycle":
						store.lifecycle = stateLifecycleClosed
					case "durability":
						store.durabilityUncertain = true
					case "collection_nil":
						store.state.EnhancementGrants = nil
					case "lineage":
						p.binding.SourceStateVersion.Lineage += "-other"
					case "generation":
						p.lastGeneration.Store(store.versionLocked().Generation + 1)
					case "collection_epoch":
						p.collectionEpoch++
					case "lease_capacity":
						p.leases = make([]*RuntimeEnhancementExecutionLease, maxEnhancementGrantCurrent+1)
					case "slot_capacity":
						store.state.EnhancementGrants.Slots = make([]model.EnhancementGrantSlot, maxEnhancementGrantCurrent+maxEnhancementGrantTerminal+1)
					case "committed_capacity":
						for i := 0; len(store.enhancementGrantCommitted) <= maxEnhancementGrantCurrent; i++ {
							store.enhancementGrantCommitted[fmt.Sprint(i)] = enhancementGrantCommittedAnchor{}
						}
					case "catalog_pointer":
						copyCatalog := *p.catalog
						store.runtimeCatalogAccepted = &copyCatalog
					case "catalog_nil":
						p.catalog, store.runtimeCatalogAccepted = nil, nil
					case "publication":
						p.binding.Publication.NativeEpoch++
					case "catalog_capture":
						p.binding.CatalogCaptureID += "-other"
					case "catalog_identity":
						p.binding.CatalogIdentitySHA256 += "-other"
					case "profile_missing":
						delete(store.state.Profiles, p.binding.ProfileID)
					case "profile_nil":
						profile := store.state.Profiles[p.binding.ProfileID]
						profile.Profile = nil
						store.state.Profiles[p.binding.ProfileID] = profile
					case "profile_hash":
						store.state.Profiles[p.binding.ProfileID].Profile.ContentSHA256 += "-other"
					case "profile_ref_hash":
						profile := store.state.Profiles[p.binding.ProfileID]
						profile.ContentRef.ContentSHA256 += "-other"
						store.state.Profiles[p.binding.ProfileID] = profile
					case "lease_context":
						transient = true
					case "lease_nil":
						p.leases[0] = nil
					case "lease_private_nil":
						p.leases[0] = &RuntimeEnhancementExecutionLease{}
					case "lease_retired":
						p.leases[0].private.retired.Store(true)
					case "lease_core_current":
						delete(store.enhancementGrantCommitted, p.leases[0].Binding().RecordID)
					case "validator_context":
						r.onSource = func(ctx context.Context) { <-ctx.Done() }
						transient = true
					case "validator_transient":
						r.sourceErr = fmt.Errorf("wrapped: %w", context.DeadlineExceeded)
						transient = true
					case "validator_source":
						r.sourceErr = errors.New("private source error must not become a diagnostic string")
					case "after_clock_rollback":
						after = now.Add(-time.Millisecond)
						afterClock = true
					case "after_runtime_clock_rollback":
						r.onSource = func(context.Context) { store.enhancementRuntimeClockUnixMS = now.Add(time.Millisecond).UnixMilli() }
						afterClock = true
					case "after_deadline":
						after = p.deadline
						afterClock = true
					case "after_binding_deadline":
						p.binding.ValidUntilUnixMS = now.Add(time.Millisecond).UnixMilli()
						after = now.Add(time.Millisecond)
						afterClock = true
					case "final_context":
						r.onSource = func(ctx context.Context) { finalContext = ctx }
						afterClock, transient = true, true
					case "final_retired":
						r.onSource = func(context.Context) { p.retired.Store(true) }
						afterClock = true
					}
					if mode != "original_oracle" && control != "store_busy" {
						store.mu.Lock()
						publishRuntimeEnhancementAuthorityLocked(store)
						store.mu.Unlock()
					}
					if mode != "original_oracle" && control == "store_busy" {
						current, reason := c.CurrentWithReason()
						if !current || reason != "scoped_cohort_current_current" || p.retired.Load() {
							t.Fatal("unrelated telemetry lock blocked exact committed cohort", current, reason)
						}
						return
					}
					if mode != "original_oracle" && control == "after_runtime_clock_rollback" {
						// A separate valid reader advancing the shared floor after
						// this call sampled is not this call's clock rollback.
						r.onSource = func(context.Context) {
							runtimeEnhancementAuthorityRaiseClock(store.runtimeAuthority, now.Add(time.Millisecond).UnixMilli())
						}
						current, reason := c.CurrentWithReason()
						if !current || reason != "scoped_cohort_current_current" || p.retired.Load() {
							t.Fatal("concurrent valid clock floor advance falsely poisoned cohort", current, reason)
						}
						return
					}
					beforeState, version := cloneStateFile(store.state), store.versionLocked()
					beforeCommitted := len(store.enhancementGrantCommitted)
					calls, reads, refreshes := r.sourceCalls.Load(), r.graphReads, r.refreshes
					var current bool
					if mode == "diagnostic" {
						var reason string
						current, reason = c.CurrentWithReason()
						if reason != "scoped_cohort_current_"+control {
							t.Fatalf("first predicate = %q, want %q", reason, control)
						}
					} else if mode == "original_oracle" {
						current = enhancementCollectionOriginalCurrentDiagnosticOracle(c)
					} else {
						current = c.Current()
					}
					wantClocks, wantCalls := 1, int64(0)
					if beforeClock {
						wantClocks = 0
					}
					if afterClock {
						wantClocks, wantCalls = 2, 1
					}
					if control == "validator_context" || control == "validator_transient" || control == "validator_source" {
						wantCalls = 1
					}
					if current || clockCalls != wantClocks || r.sourceCalls.Load()-calls != wantCalls ||
						r.graphReads != reads || r.refreshes != refreshes || p.retired.Load() == transient ||
						store.versionLocked() != version || !reflect.DeepEqual(beforeState, store.state) {
						t.Fatalf("original predicate effects changed: current=%v clocks=%d/%d source=%d/%d retired=%v", current, clockCalls, wantClocks, r.sourceCalls.Load()-calls, wantCalls, p.retired.Load())
					}
					if control == "runtime_clock_rollback" || control == "grant_clock_rollback" {
						if mode != "original_oracle" {
							store.mu.Lock()
							reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
							store.mu.Unlock()
						}
						if store.enhancementGrantCommitted != nil {
							t.Fatal("clock rejection failed to clear committed custody")
						}
					} else if len(store.enhancementGrantCommitted) != beforeCommitted {
						t.Fatal("diagnostic changed committed custody")
					}
					if control != "store_busy" {
						if !store.mu.TryLock() {
							t.Fatal("current did not release original Core lock")
						}
						store.mu.Unlock()
					}
				})
			}
		})
	}
}

func TestEnhancementExecutionCollectionCurrentDiagnosticNilCannotMint(t *testing.T) {
	for _, c := range []*RuntimeEnhancementExecutionCollection{nil, {}} {
		current, reason := c.CurrentWithReason()
		if current || c.Current() || reason != "scoped_cohort_current_nil" {
			t.Fatal("detached reason minted a cohort or changed nil check", reason)
		}
	}
}

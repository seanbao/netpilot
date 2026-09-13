package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const MaxRuntimeTargetListPageSize uint32 = 8
const MaxRuntimeTargetDetailPageSize uint32 = 2

var ErrRuntimeTargetPageRequest = errors.New("target evidence page selector is invalid")
var ErrRuntimeTargetPageToken = errors.New("target evidence continuation is invalid or expired")
var ErrRuntimeTargetPageCapacity = errors.New("target evidence frozen pagination capacity is exhausted")
var ErrRuntimeTargetPageMinimumVersion = errors.New("target evidence snapshot does not cover minimum version")

type RuntimeTargetPageFirst struct {
	ProfileID           string
	Target              *routing.TargetIdentity
	Address             *routing.TargetAddressFilter
	PageSize            uint32
	MinimumStateVersion *model.StateVersion
	NetworkContext      *model.RuntimeNetworkContextObservation
}
type RuntimeTargetPageRequest struct {
	First     *RuntimeTargetPageFirst
	PageToken string
}
type RuntimeTargetRetention struct {
	TargetLimit, TargetPathLimit, EventsPerTargetPathLimit, RawEventLimit       uint32
	CapacitySaturated, HistoryTrimmed, RawRetentionSaturated, RetainedScopeOnly bool
}
type RuntimeTargetPageItem struct {
	ObservationOnly                         bool
	ObservationSourceSHA256                 string
	TransferPaused                          bool
	Lease                                   routing.TargetEvidenceLease
	RetainedRecordCount, RetainedEventCount uint32
	RecentResult                            *RuntimeTargetRecentResult
	Record                                  *routing.TargetEvidenceRecord
	Observation                             *routing.TargetObservation
	RawEvent                                *RuntimeTargetEvent
	Transfer                                *RuntimeTargetTransferEvidence
}
type RuntimeTargetEvidencePage struct {
	ObservationOnly            bool
	ObservationSourceSHA256    string
	TransferControl            *RuntimeTargetTransferControl
	ProfileID                  string
	SourceStateVersion         model.StateVersion
	ConfigurationRevision      string
	Scope                      *routing.RoutePlanLearningScope
	ScopeObservedAtUnixMS      int64
	ScopeStatus                string
	CurrentNetworkVerified     bool
	Retention                  RuntimeTargetRetention
	SelectedTarget             *routing.TargetIdentity
	SelectedAddress            *routing.TargetAddressFilter `json:",omitempty"`
	TargetFound                bool
	Items                      []RuntimeTargetPageItem
	SnapshotID                 string
	SnapshotUnixMS             int64
	Offset, TotalRetainedItems uint32
	NextPageToken              string
	Complete                   bool
}

var runtimeTargetPageSpec = runtimePageStoreSpec{kind: runtimePageKindTargetEvidence, snapshotPrefix: "rts1_", cursorPrefix: "rtc1_",
	tokenError: ErrRuntimeTargetPageToken, capacityError: ErrRuntimeTargetPageCapacity, tooLargeError: ErrRuntimeTargetPageCapacity}

// ListRuntimeTargetEvidencePage freezes a bounded typed read model. Without a
// current Host network observation, the UI receives retained-scope facts only.
// This operation neither registers targets nor issues executable plans.
func (s *Service) ListRuntimeTargetEvidencePage(ctx context.Context, req RuntimeTargetPageRequest, now time.Time) (*RuntimeTargetEvidencePage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	if (req.First == nil) == (req.PageToken == "") || now.UnixMilli() <= 0 {
		return nil, ErrRuntimeTargetPageRequest
	}
	if req.PageToken != "" {
		window, err := s.runtimePages.continuationPage(runtimeTargetPageSpec, req.PageToken, now)
		if err != nil {
			return nil, err
		}
		if now.UnixMilli() < window.snapshot.snapshotUnixMS {
			return nil, ErrRuntimeTargetPageToken
		}
		return runtimeTargetPageFromWindow(window)
	}
	first := req.First
	if first.ProfileID == "" || first.Target != nil && routing.ValidateTargetIdentity(*first.Target) != nil ||
		first.Address != nil && (first.Target != nil || first.Address.Validate() != nil) {
		return nil, ErrRuntimeTargetPageRequest
	}
	limit := MaxRuntimeTargetListPageSize
	if first.Target != nil {
		limit = MaxRuntimeTargetDetailPageSize
	}
	pageSize := first.PageSize
	if pageSize == 0 {
		pageSize = limit
	}
	if pageSize > limit {
		return nil, ErrRuntimeTargetPageRequest
	}
	if first.MinimumStateVersion != nil && first.MinimumStateVersion.ValidateCommitted() != nil {
		return nil, ErrRuntimeTargetPageRequest
	}
	store := s.stateStore()
	store.mu.Lock()
	config, err := runtimeTargetConfigLocked(store, first.ProfileID, now.UnixMilli())
	// Import only native control facts before freezing this read. A failed
	// durable retirement must not leave the page claiming a current comparison.
	var transferSourceUnavailable bool
	if err == nil && store.runtimeCatalogAccepted != nil {
		retirementErr := commitRuntimeTransferPathRetirementsLocked(ctx, store, store.runtimeCatalogAccepted, now.UnixMilli())
		if errors.Is(retirementErr, ErrRuntimeCatalogSource) {
			transferSourceUnavailable = true // offline history remains readable
		} else if retirementErr != nil {
			store.mu.Unlock()
			return nil, retirementErr
		}
		config, err = runtimeTargetConfigLocked(store, first.ProfileID, now.UnixMilli())
	}
	learning := cloneRuntimeTargetLearning(runtimeTargetCommittedLearning(store))
	var control *RuntimeTargetTransferControl
	pausedTargets := map[routing.TargetIdentity]bool{}
	// The exact target includes protocol, including when its first page is empty.
	if first.Target != nil {
		value := runtimeCommittedTransferControl(store, first.ProfileID, *first.Target)
		control = &value
	}
	if learning != nil && learning.Snapshot != nil {
		for _, lease := range learning.Snapshot.Leases {
			pausedTargets[lease.Target] = runtimeCommittedTransferControl(store, first.ProfileID, lease.Target).Paused
		}
	}
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if first.MinimumStateVersion != nil && !config.StateVersion.Covers(*first.MinimumStateVersion) {
		return nil, ErrRuntimeTargetPageMinimumVersion
	}
	page := RuntimeTargetEvidencePage{TransferControl: control, ProfileID: config.ProfileID, SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision,
		ScopeStatus: "uninitialized", Items: []RuntimeTargetPageItem{}, Retention: RuntimeTargetRetention{TargetLimit: 256, TargetPathLimit: 256,
			EventsPerTargetPathLimit: 16, RawEventLimit: runtimeTargetRecentLimit, RetainedScopeOnly: true}}
	if first.Target != nil {
		target := *first.Target
		page.SelectedTarget = &target
	}
	if first.Address != nil {
		address := *first.Address
		page.SelectedAddress = &address
	}
	if learning != nil && learning.ObservationOnly {
		page.ObservationOnly, page.ScopeStatus = true, "native_observation"
		page.ObservationSourceSHA256 = ordinaryObservationSubject(learning, config.ProfileID, first.Target)
	} else if !config.RuntimePolicy.Enabled {
		page.ScopeStatus = "disabled"
	} else if learning != nil && learning.Snapshot != nil && learning.Snapshot.Scope.Profile.ID == config.ProfileID {
		snapshot := learning.Snapshot
		if snapshot.Scope.ConfigurationRevision != config.ConfigurationRevision {
			page.ScopeStatus = "stale_configuration"
		} else {
			view, err := routing.ReduceTargetEvidence(routing.ReduceTargetEvidenceInput{Previous: *snapshot, Scope: snapshot.Scope, ScopeEpoch: snapshot.ScopeEpoch, NowUnixMS: now.UnixMilli()})
			if err != nil {
				return nil, err
			}
			page.Scope, err = routing.NewRoutePlanLearningScope(view.Scope, view.ScopeEpoch)
			if err != nil {
				return nil, err
			}
			page.ScopeObservedAtUnixMS, page.ScopeStatus = snapshot.ObservedAtUnixMS, "retained"
			if first.NetworkContext != nil {
				network, err := runtimeRankNetworkContext(config, view.Scope.PolicySHA256, first.NetworkContext)
				if err != nil {
					return nil, ErrRuntimeTargetPageRequest
				}
				page.CurrentNetworkVerified = !transferSourceUnavailable && network.OpaqueID == view.Scope.NetworkContextID && routing.RoutePlanDNSContextID(network.OpaqueID, network.DNSEpoch) == view.Scope.DNSContextID
				if page.CurrentNetworkVerified {
					page.ScopeStatus = "current"
				} else if !transferSourceUnavailable {
					page.ScopeStatus = "network_changed"
				}
			}
			page.Retention.TargetLimit, page.Retention.TargetPathLimit = uint32(view.Limits.MaxEntries), uint32(view.Limits.MaxEntries)
			page.Retention.EventsPerTargetPathLimit = uint32(view.Limits.EventsPerEntry)
			pairs := map[struct {
				target routing.TargetIdentity
				path   routing.BoundPathRef
			}]bool{}
			for _, record := range view.Records {
				pairs[struct {
					target routing.TargetIdentity
					path   routing.BoundPathRef
				}{record.Key.Target, record.Key.Path}] = true
				if record.DiscardThroughUnixMS > 0 {
					page.Retention.HistoryTrimmed = true
				}
			}
			page.Retention.CapacitySaturated = len(view.Leases) >= int(view.Limits.MaxEntries) || len(pairs) >= int(view.Limits.MaxEntries)
			page.Retention.RawRetentionSaturated = len(learning.RecentEvents) >= runtimeTargetRecentLimit
			sort.Slice(view.Leases, func(i, j int) bool {
				a, _ := routing.TargetIdentityKey(view.Leases[i].Target)
				b, _ := routing.TargetIdentityKey(view.Leases[j].Target)
				return a < b
			})
			rawByAttempt := map[string]RuntimeTargetEvent{}
			for _, raw := range learning.RecentEvents {
				if raw.OrdinaryObservation != nil {
					continue
				}
				rawByAttempt[raw.AttemptID] = raw
			}
			for _, lease := range view.Leases {
				if first.Target != nil && lease.Target != *first.Target ||
					first.Address != nil && !first.Address.Matches(lease.Target) {
					continue
				}
				if first.Target != nil {
					page.TargetFound = true
				}
				item := RuntimeTargetPageItem{Lease: lease, TransferPaused: pausedTargets[lease.Target]}
				pairEventCounts := map[routing.BoundPathRef]int{}
				for _, record := range view.Records {
					if record.Key.Target == lease.Target {
						item.RetainedRecordCount++
						item.RetainedEventCount += uint32(len(record.Events))
						pairEventCounts[record.Key.Path] += len(record.Events)
						for _, event := range record.Events {
							item.RecentResult = runtimeTargetRecentResult(item.RecentResult, event, now.UnixMilli())
						}
					}
				}
				if first.Target == nil {
					page.Items = append(page.Items, item)
					continue
				}
				// Put the compact transfer explanation first. It has its own rows
				// and pagination budget, not an unbounded repeated page header.
				for _, transfer := range runtimeTargetTransferEvidence(learning, lease, page.Scope.IdentitySHA256, now.UnixMilli()) {
					row := item
					row.Transfer = transfer
					page.Items = append(page.Items, row)
				}
				for _, record := range view.Records {
					if record.Key.Target != lease.Target {
						continue
					}
					summary := record
					summary.Events = nil
					detail := item
					detail.Record = &summary
					firstRow := len(page.Items)
					seen := map[string]bool{}
					for _, event := range record.Events {
						seen[event.AttemptID] = true
						row := detail
						fact := event
						row.Observation = &fact
						if raw, ok := rawByAttempt[event.AttemptID]; ok {
							rawCopy := raw
							row.RawEvent = &rawCopy
						}
						page.Items = append(page.Items, row)
					}
					// DNS expiry removes reachability from learning, not the fact
					// that an admitted attempt occurred. Keep bounded receipts for
					// original and alternative paths without recreating an observation
					// or extending its DNS lease, summary, or target plan.
					if record.Key.Level == routing.TargetEvidenceDial {
						for i := len(learning.RecentEvents) - 1; i >= 0; i-- {
							raw := learning.RecentEvents[i]
							if seen[raw.AttemptID] || pairEventCounts[record.Key.Path] >= int(view.Limits.EventsPerEntry) ||
								runtimeTargetPathName(record.Key.Path) != raw.CandidateAdapter {
								continue
							}
							ref := RuntimeTemporaryTargetRouteObservationRef{ScopeIdentitySHA256: page.Scope.IdentitySHA256,
								ScopeEpoch: view.ScopeEpoch, Target: lease.Target, TargetEpoch: lease.Epoch, AttemptID: raw.AttemptID, Stage: "settled"}
							retained, _, err := runtimeTemporaryTargetObservedPair(learning, ref, now.UnixMilli())
							if err != nil || retained.Stage != raw.Stage {
								continue
							}
							row := detail
							row.RawEvent = &retained
							page.Items = append(page.Items, row)
							pairEventCounts[record.Key.Path]++
							seen[raw.AttemptID] = true
						}
					}
					if len(page.Items) == firstRow {
						page.Items = append(page.Items, detail)
					}
				}
			}
		}
	}
	appendOrdinaryTargetPage(&page, learning, first.Target, now.UnixMilli())
	// Continuation rows include bounded current and historical path groups.
	// Freeze a smaller page rather than returning a valid maximum row set that
	// exceeds the negotiated protobuf envelope. The caller's size is a ceiling.
	for _, row := range page.Items {
		if row.Transfer != nil && row.Transfer.ReviewContinuation != nil {
			pageSize = 1
			break
		}
	}
	payload, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	window, err := s.runtimePages.firstPage(runtimeTargetPageSpec, &runtimePageSnapshot{kind: runtimePageKindTargetEvidence, pageSize: int(pageSize),
		recordCount: len(page.Items), retainedBytes: len(payload), payload: &page}, now)
	if err != nil {
		return nil, err
	}
	return runtimeTargetPageFromWindow(window)
}

func runtimeTargetPageFromWindow(window runtimePageWindow) (*RuntimeTargetEvidencePage, error) {
	frozen, ok := window.snapshot.payload.(*RuntimeTargetEvidencePage)
	if !ok {
		return nil, ErrRuntimeTargetPageToken
	}
	page := *frozen
	page.Items = frozen.Items[window.start:window.end]
	page.SnapshotID, page.SnapshotUnixMS = window.snapshot.id, window.snapshot.snapshotUnixMS
	page.Offset, page.TotalRetainedItems, page.NextPageToken = uint32(window.start), uint32(window.snapshot.recordCount), window.nextPageToken
	page.Complete = window.nextPageToken == ""
	// Return no mutable aliases into the frozen capability.
	payload, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	var detached RuntimeTargetEvidencePage
	if err := json.Unmarshal(payload, &detached); err != nil {
		return nil, err
	}
	return &detached, nil
}

package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/seanbao/netpilot/internal/dnsevidence"
	"sort"
	"time"
)

var ErrRuntimeDNSPageToken = errors.New("DNS evidence page token is invalid or expired")
var ErrRuntimeDNSPageCapacity = errors.New("DNS evidence page capacity exhausted")
var ErrRuntimeDNSMinimumVersion = errors.New("DNS evidence snapshot does not cover requested version")
var runtimeDNSPageSpec = runtimePageStoreSpec{kind: runtimePageKindDNSEvidence, snapshotPrefix: "dns1_", cursorPrefix: "dnc1_", tokenError: ErrRuntimeDNSPageToken, capacityError: ErrRuntimeDNSPageCapacity, tooLargeError: ErrRuntimeDNSPageCapacity}

func (s *Service) ListRuntimeDNSEvidencePage(ctx context.Context, req RuntimeDNSPageRequest, now time.Time) (*RuntimeDNSEvidencePage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	if now.UnixMilli() <= 0 || (req.First == nil) == (req.PageToken == "") {
		return nil, ErrRuntimeDNSRequest
	}
	if req.PageToken != "" {
		window, err := s.runtimePages.continuationPage(runtimeDNSPageSpec, req.PageToken, now)
		if err != nil {
			return nil, err
		}
		if now.UnixMilli() < window.snapshot.snapshotUnixMS {
			return nil, ErrRuntimeDNSPageToken
		}
		return runtimeDNSPageFromWindow(window)
	}
	first := req.First
	size := first.PageSize
	if size == 0 {
		size = MaxRuntimeDNSPageSize
	}
	if first.ProfileID == "" || size > MaxRuntimeDNSPageSize || first.MinimumStateVersion != nil && first.MinimumStateVersion.ValidateCommitted() != nil {
		return nil, ErrRuntimeDNSRequest
	}
	store := s.stateStore()
	if err := store.expediteDNS(ctx); err != nil {
		return nil, err
	}
	if err := store.mu.lockContext(ctx); err != nil {
		return nil, err
	}
	if now.UnixMilli() < store.runtimeDNSClockUnixMS {
		store.mu.Unlock()
		return nil, dnsevidence.ErrClock
	}
	config, err := runtimeTargetConfigLocked(store, first.ProfileID, now.UnixMilli())
	value := cloneRuntimeDNSEvidence(runtimeDNSCommittedState(store))
	if err == nil {
		store.runtimeDNSClockUnixMS = now.UnixMilli()
	}
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if first.MinimumStateVersion != nil && !config.StateVersion.Covers(*first.MinimumStateVersion) {
		return nil, ErrRuntimeDNSMinimumVersion
	}
	page := RuntimeDNSEvidencePage{ProfileID: config.ProfileID, SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision, Records: []RuntimeDNSRetainedRecord{}, BufferSnapshots: []RuntimeDNSRetainedBufferSnapshot{}}
	if value != nil {
		page.RetentionSaturated = len(value.Snapshot.Records) >= dnsevidence.MaxRecords
		for i, record := range value.Snapshot.Records {
			if record.ReportScope.ProfileID == config.ProfileID && record.Event.ObservedUnixNS/1_000_000 >= now.UnixMilli()-dnsevidence.RetentionMS {
				page.Records = append(page.Records, RuntimeDNSRetainedRecord{Record: record, Source: value.Sources[i]})
			}
		}
		for _, buffer := range value.Buffers {
			if buffer.ReportScope.ProfileID == config.ProfileID && buffer.RetainedAtUnixMS >= now.UnixMilli()-dnsevidence.RetentionMS {
				if len(page.BufferSnapshots) < runtimeDNSReadBufferLimit {
					page.BufferSnapshots = append(page.BufferSnapshots, buffer)
				} else {
					page.BufferSnapshotsPartial = true
				}
			}
		}
	}
	sort.Slice(page.Records, func(i, j int) bool {
		a, b := page.Records[i].Record.Event, page.Records[j].Record.Event
		if a.ObservedUnixNS != b.ObservedUnixNS {
			return a.ObservedUnixNS > b.ObservedUnixNS
		}
		return a.OperationID < b.OperationID
	})
	payload, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	window, err := s.runtimePages.firstPage(runtimeDNSPageSpec, &runtimePageSnapshot{kind: runtimePageKindDNSEvidence, pageSize: int(size), recordCount: len(page.Records), retainedBytes: len(payload), payload: &page}, now)
	if err != nil {
		return nil, err
	}
	return runtimeDNSPageFromWindow(window)
}
func runtimeDNSPageFromWindow(window runtimePageWindow) (*RuntimeDNSEvidencePage, error) {
	frozen, ok := window.snapshot.payload.(*RuntimeDNSEvidencePage)
	if !ok {
		return nil, ErrRuntimeDNSPageToken
	}
	page := *frozen
	page.Records = frozen.Records[window.start:window.end]
	page.SnapshotID, page.SnapshotUnixMS = window.snapshot.id, window.snapshot.snapshotUnixMS
	page.Offset, page.TotalRetainedRecords = uint32(window.start), uint32(window.snapshot.recordCount)
	page.NextPageToken, page.Complete = window.nextPageToken, window.nextPageToken == ""
	payload, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	var clone RuntimeDNSEvidencePage
	if err := json.Unmarshal(payload, &clone); err != nil {
		return nil, err
	}
	return &clone, nil
}

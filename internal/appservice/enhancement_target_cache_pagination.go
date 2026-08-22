package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const (
	MaxRuntimeEnhancementTargetCacheListPageSize   uint32 = 8
	MaxRuntimeEnhancementTargetCacheDetailPageSize uint32 = 2
	MaxRuntimeEnhancementTargetCacheSnapshotBytes         = 2 * 1024 * 1024
)

var (
	ErrRuntimeEnhancementTargetCachePageRequest        = errors.New("scoped target cache page selector is invalid")
	ErrRuntimeEnhancementTargetCachePageToken          = errors.New("scoped target cache continuation is invalid or expired")
	ErrRuntimeEnhancementTargetCachePageCapacity       = errors.New("scoped target cache frozen pagination capacity is exhausted")
	ErrRuntimeEnhancementTargetCachePageMinimumVersion = errors.New("scoped target cache snapshot does not cover minimum version")
)

type RuntimeEnhancementTargetCachePageFirst struct {
	ProfileID           string
	Target              *routing.TargetIdentity
	Address             *routing.TargetAddressFilter
	PageSize            uint32
	MinimumStateVersion *model.StateVersion
}

type RuntimeEnhancementTargetCachePageRequest struct {
	First     *RuntimeEnhancementTargetCachePageFirst
	PageToken string
}

// Read is the original detached scoped result captured once at SnapshotUnixMS.
// Its optional Current facets describe that captured read time, NOT authority
// or a fresh observation when an old continuation is read after clear/change.
// Neither this read cursor nor serialized source/trial metadata can execute.
type RuntimeEnhancementTargetCachePageResult struct {
	ProfileID                    string
	SelectedTarget               *routing.TargetIdentity
	SelectedAddress              *routing.TargetAddressFilter `json:",omitempty"`
	Read                         RuntimeEnhancementTargetCacheReadResult
	SnapshotID                   string
	SnapshotUnixMS               int64
	Offset, TotalRetainedEntries uint32
	NextPageToken                string
	Complete                     bool
}

var runtimeEnhancementTargetCachePageSpec = runtimePageStoreSpec{
	kind: runtimePageKindEnhancementTargetCache, snapshotPrefix: "recps1_", cursorPrefix: "recpc1_",
	tokenError: ErrRuntimeEnhancementTargetCachePageToken, capacityError: ErrRuntimeEnhancementTargetCachePageCapacity,
	tooLargeError: ErrRuntimeEnhancementTargetCachePageCapacity,
}

// ListRuntimeEnhancementTargetCachePage freezes the whole original scoped read,
// then pages its entries with the shared process-local snapshot budget. Core's
// source read lock is released BEFORE taking the page-store lock. Continuation
// reads never re-read current state, refresh native facts, Rank or persist.
func (s *Service) ListRuntimeEnhancementTargetCachePage(ctx context.Context, req RuntimeEnhancementTargetCachePageRequest, now time.Time) (*RuntimeEnhancementTargetCachePageResult, error) {
	if ctx == nil {
		return nil, ErrRuntimeEnhancementTargetCachePageRequest
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	if (req.First == nil) == (req.PageToken == "") || now.UnixMilli() <= 0 {
		return nil, ErrRuntimeEnhancementTargetCachePageRequest
	}
	if req.PageToken != "" {
		window, err := s.runtimePages.continuationPage(runtimeEnhancementTargetCachePageSpec, req.PageToken, now)
		if err != nil {
			return nil, err
		}
		if now.UnixMilli() < window.snapshot.snapshotUnixMS {
			return nil, ErrRuntimeEnhancementTargetCachePageToken
		}
		return runtimeEnhancementTargetCachePageFromWindow(window)
	}
	first := req.First
	limit := MaxRuntimeEnhancementTargetCacheListPageSize
	if first.Target != nil {
		limit = MaxRuntimeEnhancementTargetCacheDetailPageSize
	}
	size := first.PageSize
	if size == 0 {
		size = limit
	}
	if size > limit || first.MinimumStateVersion != nil && first.MinimumStateVersion.ValidateCommitted() != nil {
		return nil, ErrRuntimeEnhancementTargetCachePageRequest
	}
	read, err := s.ReadRuntimeEnhancementTargetCache(ctx, RuntimeEnhancementTargetCacheRequest{
		ProfileID: first.ProfileID, Target: first.Target, Address: first.Address, NowUnixMS: now.UnixMilli(),
	})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if first.MinimumStateVersion != nil && !read.SourceStateVersion.Covers(*first.MinimumStateVersion) {
		return nil, ErrRuntimeEnhancementTargetCachePageMinimumVersion
	}
	page := RuntimeEnhancementTargetCachePageResult{ProfileID: first.ProfileID, Read: read}
	if first.Target != nil {
		target := *first.Target
		page.SelectedTarget = &target
	}
	if first.Address != nil {
		address := *first.Address
		page.SelectedAddress = &address
	}
	return s.freezeRuntimeEnhancementTargetCachePage(page, size, now)
}

// This pure read-model retention boundary accepts no lease/actor and creates
// only a process-local READ cursor, never execution or durable permission.
func (s *Service) freezeRuntimeEnhancementTargetCachePage(page RuntimeEnhancementTargetCachePageResult, size uint32, now time.Time) (*RuntimeEnhancementTargetCachePageResult, error) {
	payload, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	// This new per-scoped-snapshot ceiling is additional to, and does not
	// enlarge, the shared 32 snapshots / 32MiB /4096 rows /2min defaults.
	if len(payload) > MaxRuntimeEnhancementTargetCacheSnapshotBytes {
		return nil, ErrRuntimeEnhancementTargetCachePageCapacity
	}
	window, err := s.runtimePages.firstPage(runtimeEnhancementTargetCachePageSpec, &runtimePageSnapshot{
		kind: runtimePageKindEnhancementTargetCache, pageSize: int(size), recordCount: len(page.Read.Entries), retainedBytes: len(payload), payload: &page,
	}, now)
	if err != nil {
		return nil, err
	}
	return runtimeEnhancementTargetCachePageFromWindow(window)
}

func runtimeEnhancementTargetCachePageFromWindow(window runtimePageWindow) (*RuntimeEnhancementTargetCachePageResult, error) {
	frozen, ok := window.snapshot.payload.(*RuntimeEnhancementTargetCachePageResult)
	if !ok {
		return nil, ErrRuntimeEnhancementTargetCachePageToken
	}
	page := *frozen
	page.Read.Entries = frozen.Read.Entries[window.start:window.end]
	page.SnapshotID, page.SnapshotUnixMS = window.snapshot.id, window.snapshot.snapshotUnixMS
	page.Offset, page.TotalRetainedEntries, page.NextPageToken = uint32(window.start), uint32(window.snapshot.recordCount), window.nextPageToken
	page.Complete = window.nextPageToken == ""
	payload, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	var detached RuntimeEnhancementTargetCachePageResult
	if err := json.Unmarshal(payload, &detached); err != nil {
		return nil, err
	}
	return &detached, nil
}

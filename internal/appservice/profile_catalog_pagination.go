package appservice

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	// Zero page_size selects this bounded default.
	DefaultProfileCatalogPageSize   uint32 = 64
	MaxProfileCatalogPageSize       uint32 = maxProfiles
	MaxProfileCatalogPageTokenBytes        = 256

	defaultProfileCatalogSnapshotCapacity = 32
	defaultProfileCatalogRecordCapacity   = 4096
	defaultProfileCatalogSnapshotTTL      = 2 * time.Minute
	profileCatalogOpaqueTokenBytes        = 24
	profileCatalogTokenGenerationAttempts = 16

	maxProfileSummaryIDBytes         = 256
	maxProfileSummaryEngineBytes     = 128
	maxProfileSummaryConfigHashBytes = 512
	maxProfileSummaryItems           = 4096
)

var (
	ErrProfileCatalogPageSize = errors.New(
		"profile catalogue page size exceeds the supported maximum",
	)
	ErrProfileCatalogPageToken = errors.New(
		"profile catalogue continuation token is invalid or expired",
	)
	ErrProfileCatalogMinimumStateVersion = errors.New(
		"profile catalogue snapshot does not cover the minimum state version",
	)
	ErrProfileCatalogSnapshotInvalid = errors.New(
		"profile catalogue snapshot is inconsistent",
	)
	ErrProfileCatalogSnapshotCapacity = errors.New(
		"profile catalogue snapshot capacity is exhausted",
	)
)

type profileCatalogSnapshot struct {
	id              string
	createdAt       time.Time
	expiresAt       time.Time
	activeProfileID string
	profiles        []model.ProfileSummary
	stateVersion    model.StateVersion
	minimumVersion  *model.StateVersion
	pageSize        int
	tokensByOffset  map[int]string
}

type profileCatalogCursor struct {
	snapshotID string
	offset     int
	pageSize   int
}

// profileCatalogSnapshotStore owns process-local continuation capabilities.
// It is deliberately outside durable state: a Core restart invalidates every
// token and forces clients to restart from an authoritative first page.
type profileCatalogSnapshotStore struct {
	mu        sync.Mutex
	snapshots map[string]*profileCatalogSnapshot
	cursors   map[string]profileCatalogCursor

	// Tests may lower these bounds. Zero selects the production defaults.
	capacity int
	// recordCapacity independently bounds the aggregate records retained by
	// all live snapshots, even when many small-page clients overlap.
	recordCapacity int
	ttl            time.Duration
	totalRecords   int
}

// ListProfileCatalogPage returns one page from an immutable, capacity- and
// TTL-bounded catalogue snapshot. The first request captures durable profile
// state exactly once; continuation requests never re-read mutable Core state.
func (s *Service) ListProfileCatalogPage(
	ctx context.Context,
	request model.ProfileCatalogPageRequest,
	now time.Time,
) (*model.ProfileCatalogPage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if request.PageSize > MaxProfileCatalogPageSize {
		return nil, ErrProfileCatalogPageSize
	}
	if request.MinimumStateVersion != nil {
		if err := request.MinimumStateVersion.Validate(); err != nil {
			return nil, fmt.Errorf(
				"%w: %v",
				ErrProfileCatalogMinimumStateVersion,
				err,
			)
		}
	}
	if now.IsZero() {
		now = time.Now()
	}

	if request.PageToken != "" {
		return s.profileCatalogSnapshots.continuationPage(ctx, request, now)
	}

	catalog, err := s.ListProfiles(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateProfileCatalogSnapshot(catalog); err != nil {
		return nil, err
	}
	if request.MinimumStateVersion != nil &&
		!catalog.StateVersion.Covers(*request.MinimumStateVersion) {
		return nil, ErrProfileCatalogMinimumStateVersion
	}
	pageSize := int(request.PageSize)
	if pageSize == 0 {
		pageSize = int(DefaultProfileCatalogPageSize)
	}
	return s.profileCatalogSnapshots.firstPage(
		ctx,
		catalog,
		pageSize,
		request.MinimumStateVersion,
		now,
	)
}

func validateProfileCatalogSnapshot(catalog *model.ProfileList) error {
	if catalog == nil || len(catalog.Profiles) > maxProfiles {
		return ErrProfileCatalogSnapshotInvalid
	}
	if err := catalog.StateVersion.Validate(); err != nil {
		return fmt.Errorf("%w: state version: %v", ErrProfileCatalogSnapshotInvalid, err)
	}
	if catalog.ActiveProfileID != "" &&
		!validProfileSummaryText(
			catalog.ActiveProfileID,
			maxProfileSummaryIDBytes,
			false,
		) {
		return fmt.Errorf(
			"%w: active profile identity is malformed",
			ErrProfileCatalogSnapshotInvalid,
		)
	}
	profileIDs := make(map[string]struct{}, len(catalog.Profiles))
	activeCount := 0
	for index := range catalog.Profiles {
		summary := &catalog.Profiles[index]
		if !validProfileSummaryText(
			summary.ID,
			maxProfileSummaryIDBytes,
			false,
		) || validateCanonicalProfileSourceName(summary.SourceName) != nil ||
			!validProfileSummaryText(
				summary.Engine,
				maxProfileSummaryEngineBytes,
				false,
			) || !validProfileSummaryText(
			summary.ConfigHash,
			maxProfileSummaryConfigHashBytes,
			true,
		) ||
			summary.ImportedAt < 0 || summary.UpdatedAt < 0 ||
			summary.ContentSizeBytes == 0 ||
			summary.ContentSizeBytes > MaxProfileContentBytes ||
			!validCanonicalProfileContentSHA256(summary.ContentSHA256) ||
			summary.NodeCount > maxProfileSummaryItems ||
			summary.ProxyGroupCount > maxProfileSummaryItems ||
			summary.RuleCount > model.MaxProfileRuleItems ||
			summary.WarningCount > maxProfileSummaryItems {
			return fmt.Errorf(
				"%w: profile %d omitted required summary metadata",
				ErrProfileCatalogSnapshotInvalid,
				index,
			)
		}
		if _, duplicate := profileIDs[summary.ID]; duplicate {
			return fmt.Errorf(
				"%w: duplicate profile identity %q",
				ErrProfileCatalogSnapshotInvalid,
				summary.ID,
			)
		}
		profileIDs[summary.ID] = struct{}{}
		if summary.Active {
			activeCount++
			if summary.ID != catalog.ActiveProfileID {
				return fmt.Errorf(
					"%w: active marker does not match active profile identity",
					ErrProfileCatalogSnapshotInvalid,
				)
			}
		}
	}
	if catalog.ActiveProfileID == "" {
		if activeCount != 0 {
			return fmt.Errorf(
				"%w: empty active identity has an active marker",
				ErrProfileCatalogSnapshotInvalid,
			)
		}
		return nil
	}
	if _, exists := profileIDs[catalog.ActiveProfileID]; !exists || activeCount != 1 {
		return fmt.Errorf(
			"%w: active profile identity is absent or ambiguous",
			ErrProfileCatalogSnapshotInvalid,
		)
	}
	return nil
}

// ConfigHash is allowed to be empty for migrated profiles that predate that
// derived value. Every non-empty authority string must still be canonical and
// bounded before it is retained in an immutable pagination snapshot.
func validProfileSummaryText(value string, maxBytes int, allowEmpty bool) bool {
	if value == "" {
		return allowEmpty
	}
	if len(value) > maxBytes || !utf8.ValidString(value) ||
		strings.TrimSpace(value) != value {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return false
		}
	}
	return true
}

func (store *profileCatalogSnapshotStore) firstPage(
	ctx context.Context,
	catalog *model.ProfileList,
	pageSize int,
	minimumVersion *model.StateVersion,
	now time.Time,
) (*model.ProfileCatalogPage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	snapshot := &profileCatalogSnapshot{
		createdAt:       now,
		activeProfileID: catalog.ActiveProfileID,
		profiles:        cloneProfileCatalogSummaries(catalog.Profiles),
		stateVersion:    catalog.StateVersion,
		minimumVersion:  cloneProfileCatalogMinimum(minimumVersion),
		pageSize:        pageSize,
		tokensByOffset:  make(map[int]string),
	}
	end := min(pageSize, len(snapshot.profiles))
	if end == len(snapshot.profiles) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return profileCatalogPageFromSnapshot(snapshot, 0, end, ""), nil
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.initializeLocked()
	store.pruneExpiredLocked(now)
	if !store.evictForCapacityLocked(len(snapshot.profiles)) {
		return nil, ErrProfileCatalogSnapshotCapacity
	}

	snapshotID, err := store.newUniqueTokenLocked("lps1_")
	if err != nil {
		return nil, err
	}
	snapshot.id = snapshotID
	snapshot.expiresAt = now.Add(store.effectiveTTLLocked())
	store.snapshots[snapshot.id] = snapshot
	store.totalRecords += len(snapshot.profiles)

	nextToken, err := store.tokenForOffsetLocked(snapshot, end)
	if err != nil {
		store.removeSnapshotLocked(snapshot.id)
		return nil, err
	}
	return profileCatalogPageFromSnapshot(snapshot, 0, end, nextToken), nil
}

func (store *profileCatalogSnapshotStore) continuationPage(
	ctx context.Context,
	request model.ProfileCatalogPageRequest,
	now time.Time,
) (*model.ProfileCatalogPage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(request.PageToken) > MaxProfileCatalogPageTokenBytes {
		return nil, ErrProfileCatalogPageToken
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.initializeLocked()
	store.pruneExpiredLocked(now)

	cursor, exists := store.cursors[request.PageToken]
	if !exists {
		return nil, ErrProfileCatalogPageToken
	}
	snapshot := store.snapshots[cursor.snapshotID]
	if snapshot == nil ||
		cursor.pageSize != snapshot.pageSize ||
		cursor.offset <= 0 ||
		cursor.offset >= len(snapshot.profiles) ||
		cursor.offset%snapshot.pageSize != 0 {
		return nil, ErrProfileCatalogPageToken
	}
	if request.PageSize != 0 && int(request.PageSize) != cursor.pageSize {
		return nil, ErrProfileCatalogPageToken
	}
	if request.MinimumStateVersion != nil &&
		(snapshot.minimumVersion == nil ||
			*snapshot.minimumVersion != *request.MinimumStateVersion) {
		return nil, ErrProfileCatalogMinimumStateVersion
	}

	end := min(cursor.offset+snapshot.pageSize, len(snapshot.profiles))
	nextToken := ""
	if end < len(snapshot.profiles) {
		var err error
		nextToken, err = store.tokenForOffsetLocked(snapshot, end)
		if err != nil {
			return nil, err
		}
	}
	return profileCatalogPageFromSnapshot(snapshot, cursor.offset, end, nextToken), nil
}

func (store *profileCatalogSnapshotStore) initializeLocked() {
	if store.snapshots == nil {
		store.snapshots = make(map[string]*profileCatalogSnapshot)
	}
	if store.cursors == nil {
		store.cursors = make(map[string]profileCatalogCursor)
	}
}

func (store *profileCatalogSnapshotStore) effectiveCapacityLocked() int {
	if store.capacity > 0 {
		return store.capacity
	}
	return defaultProfileCatalogSnapshotCapacity
}

func (store *profileCatalogSnapshotStore) effectiveTTLLocked() time.Duration {
	if store.ttl > 0 {
		return store.ttl
	}
	return defaultProfileCatalogSnapshotTTL
}

func (store *profileCatalogSnapshotStore) effectiveRecordCapacityLocked() int {
	if store.recordCapacity > 0 {
		return store.recordCapacity
	}
	return defaultProfileCatalogRecordCapacity
}

func (store *profileCatalogSnapshotStore) pruneExpiredLocked(now time.Time) {
	for id, snapshot := range store.snapshots {
		if !now.Before(snapshot.expiresAt) {
			store.removeSnapshotLocked(id)
		}
	}
}

func (store *profileCatalogSnapshotStore) evictForCapacityLocked(
	incomingRecords int,
) bool {
	capacity := store.effectiveCapacityLocked()
	recordCapacity := store.effectiveRecordCapacityLocked()
	if incomingRecords > recordCapacity {
		return false
	}
	for len(store.snapshots) >= capacity ||
		store.totalRecords+incomingRecords > recordCapacity {
		oldestID := ""
		var oldestCreatedAt time.Time
		for id, snapshot := range store.snapshots {
			if oldestID == "" ||
				snapshot.createdAt.Before(oldestCreatedAt) ||
				snapshot.createdAt.Equal(oldestCreatedAt) && id < oldestID {
				oldestID = id
				oldestCreatedAt = snapshot.createdAt
			}
		}
		if oldestID == "" {
			return false
		}
		store.removeSnapshotLocked(oldestID)
	}
	return true
}

func (store *profileCatalogSnapshotStore) tokenForOffsetLocked(
	snapshot *profileCatalogSnapshot,
	offset int,
) (string, error) {
	if token := snapshot.tokensByOffset[offset]; token != "" {
		return token, nil
	}
	token, err := store.newUniqueTokenLocked("lpc1_")
	if err != nil {
		return "", err
	}
	snapshot.tokensByOffset[offset] = token
	store.cursors[token] = profileCatalogCursor{
		snapshotID: snapshot.id,
		offset:     offset,
		pageSize:   snapshot.pageSize,
	}
	return token, nil
}

func (store *profileCatalogSnapshotStore) newUniqueTokenLocked(prefix string) (string, error) {
	for attempt := 0; attempt < profileCatalogTokenGenerationAttempts; attempt++ {
		token, err := newProfileCatalogOpaqueToken(prefix)
		if err != nil {
			return "", fmt.Errorf("generate profile catalogue continuation: %w", err)
		}
		if _, exists := store.snapshots[token]; exists {
			continue
		}
		if _, exists := store.cursors[token]; !exists {
			return token, nil
		}
	}
	return "", errors.New("generate profile catalogue continuation: repeated identity collisions")
}

func newProfileCatalogOpaqueToken(prefix string) (string, error) {
	random := make([]byte, profileCatalogOpaqueTokenBytes)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(random), nil
}

func (store *profileCatalogSnapshotStore) removeSnapshotLocked(snapshotID string) {
	snapshot := store.snapshots[snapshotID]
	if snapshot == nil {
		return
	}
	for _, token := range snapshot.tokensByOffset {
		delete(store.cursors, token)
	}
	store.totalRecords -= len(snapshot.profiles)
	if store.totalRecords < 0 {
		store.totalRecords = 0
	}
	delete(store.snapshots, snapshotID)
}

func (store *profileCatalogSnapshotStore) clear() {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.snapshots = nil
	store.cursors = nil
	store.totalRecords = 0
}

func profileCatalogPageFromSnapshot(
	snapshot *profileCatalogSnapshot,
	start int,
	end int,
	nextPageToken string,
) *model.ProfileCatalogPage {
	return &model.ProfileCatalogPage{
		ActiveProfileID: snapshot.activeProfileID,
		Profiles:        cloneProfileCatalogSummaries(snapshot.profiles[start:end]),
		NextPageToken:   nextPageToken,
		StateVersion:    snapshot.stateVersion,
	}
}

func cloneProfileCatalogSummaries(
	summaries []model.ProfileSummary,
) []model.ProfileSummary {
	if summaries == nil {
		return nil
	}
	cloned := make([]model.ProfileSummary, len(summaries))
	copy(cloned, summaries)
	return cloned
}

func cloneProfileCatalogMinimum(
	version *model.StateVersion,
) *model.StateVersion {
	if version == nil {
		return nil
	}
	cloned := *version
	return &cloned
}

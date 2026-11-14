package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestProfileCatalogPageCarriesOnlyLightweightSummaries(t *testing.T) {
	service := New()
	saved := saveProfileCatalogFixtures(t, service, 2)
	page, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{PageSize: 1},
		time.Unix(1_735_689_600, 0).UTC(),
	)
	if err != nil {
		t.Fatalf("list profile summary page: %v", err)
	}
	if len(page.Profiles) != 1 || page.NextPageToken == "" {
		t.Fatalf("profile summary page = %#v", page)
	}

	encoded, err := json.Marshal(page.Profiles[0])
	if err != nil {
		t.Fatalf("marshal profile summary: %v", err)
	}
	var summary map[string]any
	if err := json.Unmarshal(encoded, &summary); err != nil {
		t.Fatalf("decode profile summary: %v", err)
	}
	for _, forbidden := range []string{
		"profile",
		"nodes",
		"proxy_groups",
		"rules",
		"warnings",
		"compile_summary",
	} {
		if _, exists := summary[forbidden]; exists {
			t.Fatalf("profile catalogue leaked %q in %s", forbidden, encoded)
		}
	}
	for _, required := range []string{
		"id",
		"source_name",
		"engine",
		"config_hash",
		"imported_at",
		"updated_at",
		"content_size_bytes",
		"content_sha256",
		"node_count",
		"proxy_group_count",
		"rule_count",
		"warning_count",
		"active",
	} {
		if _, exists := summary[required]; !exists {
			t.Fatalf("profile catalogue omitted %q in %s", required, encoded)
		}
	}
	if summary["id"] != saved[1].ID && summary["id"] != saved[0].ID {
		t.Fatalf("profile catalogue returned an unknown identity: %s", encoded)
	}
}

func TestProfileCatalogPaginationUsesImmutableExactSnapshot(t *testing.T) {
	service := New()
	saved := saveProfileCatalogFixtures(t, service, 5)
	catalog, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profile catalogue baseline: %v", err)
	}
	minimum := catalog.StateVersion
	now := time.Unix(1_735_689_600, 0).UTC()

	first, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{
			PageSize:            2,
			MinimumStateVersion: &minimum,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list first profile page: %v", err)
	}
	if len(first.Profiles) != 2 || first.NextPageToken == "" ||
		first.StateVersion != catalog.StateVersion ||
		first.ActiveProfileID != catalog.ActiveProfileID {
		t.Fatalf("first profile page = %#v", first)
	}

	// Mutate durable state after the first page. Continuations must remain on
	// the exact captured catalogue and must not expose this new identity.
	late := saveProfileCatalogFixtures(t, service, 1)[0]
	secondRequest := model.ProfileCatalogPageRequest{
		PageSize:            2,
		PageToken:           first.NextPageToken,
		MinimumStateVersion: &minimum,
	}
	second, err := service.ListProfileCatalogPage(
		context.Background(),
		secondRequest,
		now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("list second profile page: %v", err)
	}
	repeated, err := service.ListProfileCatalogPage(
		context.Background(),
		secondRequest,
		now.Add(2*time.Second),
	)
	if err != nil {
		t.Fatalf("repeat second profile page: %v", err)
	}
	if !reflect.DeepEqual(second, repeated) {
		t.Fatalf("repeated continuation changed: first=%#v repeated=%#v", second, repeated)
	}
	if len(second.Profiles) != 2 || second.NextPageToken == "" ||
		second.StateVersion != first.StateVersion ||
		second.ActiveProfileID != first.ActiveProfileID {
		t.Fatalf("second profile page = %#v", second)
	}

	// Returned projections are defensive copies, not references into the
	// retained snapshot.
	second.Profiles[0].SourceName = "caller-mutated.yaml"
	secondAgain, err := service.ListProfileCatalogPage(
		context.Background(),
		secondRequest,
		now.Add(3*time.Second),
	)
	if err != nil {
		t.Fatalf("repeat second profile page after caller mutation: %v", err)
	}
	if secondAgain.Profiles[0].SourceName == "caller-mutated.yaml" {
		t.Fatal("caller mutated retained profile catalogue snapshot")
	}

	third, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{
			PageSize:  2,
			PageToken: secondAgain.NextPageToken,
		},
		now.Add(4*time.Second),
	)
	if err != nil {
		t.Fatalf("list terminal profile page: %v", err)
	}
	if len(third.Profiles) != 1 || third.NextPageToken != "" ||
		third.StateVersion != first.StateVersion ||
		third.ActiveProfileID != first.ActiveProfileID {
		t.Fatalf("terminal profile page = %#v", third)
	}

	allPages := append(
		append(
			append([]model.ProfileSummary(nil), first.Profiles...),
			secondAgain.Profiles...,
		),
		third.Profiles...,
	)
	ids := make(map[string]struct{}, len(allPages))
	activeCount := 0
	for _, summary := range allPages {
		if summary.ID == late.ID {
			t.Fatalf("immutable snapshot leaked later profile %q", late.ID)
		}
		if _, duplicate := ids[summary.ID]; duplicate {
			t.Fatalf("profile %q repeated across pages", summary.ID)
		}
		ids[summary.ID] = struct{}{}
		if summary.Active {
			activeCount++
		}
	}
	if len(ids) != len(saved) || activeCount != 1 {
		t.Fatalf("drained catalogue = %d unique / %d active, want %d / 1", len(ids), activeCount, len(saved))
	}
}

func TestProfileCatalogContinuationRejectsExpiryRestartAndFenceInjection(t *testing.T) {
	service := New()
	saveProfileCatalogFixtures(t, service, 3)
	catalog, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profile catalogue baseline: %v", err)
	}
	minimum := model.StateVersion{
		Lineage:    catalog.StateVersion.Lineage,
		Generation: catalog.StateVersion.Generation - 1,
	}
	now := time.Unix(1_735_689_600, 0).UTC()
	service.profileCatalogSnapshots.ttl = time.Second

	first, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{
			PageSize:            1,
			MinimumStateVersion: &minimum,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list fenced first page: %v", err)
	}

	if _, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{
			PageSize:  2,
			PageToken: first.NextPageToken,
		},
		now,
	); !errors.Is(err, ErrProfileCatalogPageToken) {
		t.Fatalf("cross-page-size token error = %v, want page-token conflict", err)
	}
	injected := catalog.StateVersion
	if _, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{
			PageSize:            1,
			PageToken:           first.NextPageToken,
			MinimumStateVersion: &injected,
		},
		now,
	); !errors.Is(err, ErrProfileCatalogMinimumStateVersion) {
		t.Fatalf("injected continuation fence error = %v, want minimum conflict", err)
	}
	if _, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{
			PageSize:  1,
			PageToken: first.NextPageToken,
		},
		now.Add(time.Second),
	); !errors.Is(err, ErrProfileCatalogPageToken) {
		t.Fatalf("expired continuation error = %v, want page-token conflict", err)
	}

	fresh, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{PageSize: 1},
		now.Add(2*time.Second),
	)
	if err != nil {
		t.Fatalf("list fresh first page: %v", err)
	}
	if _, err := New().ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{
			PageSize:  1,
			PageToken: fresh.NextPageToken,
		},
		now.Add(2*time.Second),
	); !errors.Is(err, ErrProfileCatalogPageToken) {
		t.Fatalf("cross-Service continuation error = %v, want page-token conflict", err)
	}
}

func TestProfileCatalogMinimumVersionFailsClosed(t *testing.T) {
	service := New()
	saveProfileCatalogFixtures(t, service, 2)
	catalog, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profile catalogue baseline: %v", err)
	}
	future := model.StateVersion{
		Lineage:    catalog.StateVersion.Lineage,
		Generation: catalog.StateVersion.Generation + 1,
	}
	otherLineage := model.StateVersion{
		Lineage:    "s1:ffffffffffffffffffffffffffffffff",
		Generation: catalog.StateVersion.Generation,
	}
	for _, minimum := range []model.StateVersion{future, otherLineage} {
		if _, err := service.ListProfileCatalogPage(
			context.Background(),
			model.ProfileCatalogPageRequest{
				PageSize:            1,
				MinimumStateVersion: &minimum,
			},
			time.Now(),
		); !errors.Is(err, ErrProfileCatalogMinimumStateVersion) {
			t.Fatalf("minimum %#v error = %v, want fail-closed conflict", minimum, err)
		}
	}
}

func TestListProfilesRechecksCancellationAfterStateLockWait(t *testing.T) {
	service := New()
	store := service.stateStore()
	store.mu.Lock()
	locked := true
	t.Cleanup(func() {
		if locked {
			store.mu.Unlock()
		}
	})

	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	probe := newContextErrProbe(base, 1)
	type outcome struct {
		page *model.ProfileList
		err  error
	}
	result := make(chan outcome, 1)
	go func() {
		page, err := service.ListProfiles(probe)
		result <- outcome{page: page, err: err}
	}()

	waitForContextErrProbe(t, probe)
	assertProfileReadStillBlocked(t, result)
	cancel()
	store.mu.Unlock()
	locked = false

	select {
	case got := <-result:
		if !errors.Is(got.err, context.Canceled) || got.page != nil {
			t.Fatalf("cancelled ListProfiles = page %#v error %v", got.page, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for cancelled ListProfiles")
	}
}

func TestProfileCatalogFirstPageRechecksCancellationAfterSnapshotLockWait(t *testing.T) {
	service := New()
	saveProfileCatalogFixtures(t, service, 3)
	catalog, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list catalogue fixture: %v", err)
	}
	store := &service.profileCatalogSnapshots
	store.mu.Lock()
	locked := true
	t.Cleanup(func() {
		if locked {
			store.mu.Unlock()
		}
	})

	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	probe := newContextErrProbe(base, 1)
	type outcome struct {
		page *model.ProfileCatalogPage
		err  error
	}
	result := make(chan outcome, 1)
	go func() {
		page, err := store.firstPage(
			probe,
			catalog,
			1,
			nil,
			time.Unix(1_735_689_600, 0).UTC(),
		)
		result <- outcome{page: page, err: err}
	}()

	waitForContextErrProbe(t, probe)
	assertProfileReadStillBlocked(t, result)
	cancel()
	store.mu.Unlock()
	locked = false

	select {
	case got := <-result:
		if !errors.Is(got.err, context.Canceled) || got.page != nil {
			t.Fatalf("cancelled first page = page %#v error %v", got.page, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for cancelled profile catalogue first page")
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.snapshots) != 0 || len(store.cursors) != 0 || store.totalRecords != 0 {
		t.Fatalf(
			"cancelled first page retained %d snapshots, %d cursors, %d records",
			len(store.snapshots),
			len(store.cursors),
			store.totalRecords,
		)
	}
}

type contextErrProbe struct {
	context.Context
	target  int32
	calls   atomic.Int32
	reached chan struct{}
	once    sync.Once
}

func newContextErrProbe(parent context.Context, target int32) *contextErrProbe {
	return &contextErrProbe{
		Context: parent,
		target:  target,
		reached: make(chan struct{}),
	}
}

func (probe *contextErrProbe) Err() error {
	err := probe.Context.Err()
	if probe.calls.Add(1) == probe.target {
		probe.once.Do(func() { close(probe.reached) })
	}
	return err
}

func waitForContextErrProbe(t *testing.T, probe *contextErrProbe) {
	t.Helper()
	select {
	case <-probe.reached:
	case <-time.After(time.Second):
		t.Fatalf(
			"timed out waiting for context check %d; observed %d",
			probe.target,
			probe.calls.Load(),
		)
	}
}

func assertProfileReadStillBlocked[T any](t *testing.T, result <-chan T) {
	t.Helper()
	select {
	case got := <-result:
		t.Fatalf("profile read completed while its lock remained held: %#v", got)
	case <-time.After(25 * time.Millisecond):
	}
}

func TestProfileCatalogSnapshotStoreBoundsSnapshotsAndAggregateRecords(t *testing.T) {
	service := New()
	saveProfileCatalogFixtures(t, service, 4)
	service.profileCatalogSnapshots.capacity = 2
	service.profileCatalogSnapshots.recordCapacity = 4
	now := time.Unix(1_735_689_600, 0).UTC()

	first, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{PageSize: 1},
		now,
	)
	if err != nil {
		t.Fatalf("list first bounded snapshot: %v", err)
	}
	second, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{PageSize: 1},
		now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("list second bounded snapshot: %v", err)
	}
	if first.NextPageToken == second.NextPageToken {
		t.Fatal("independent snapshots reused an opaque continuation")
	}
	if _, err := service.ListProfileCatalogPage(
		context.Background(),
		model.ProfileCatalogPageRequest{
			PageSize:  1,
			PageToken: first.NextPageToken,
		},
		now.Add(time.Second),
	); !errors.Is(err, ErrProfileCatalogPageToken) {
		t.Fatalf("evicted snapshot token error = %v, want page-token conflict", err)
	}

	service.profileCatalogSnapshots.mu.Lock()
	defer service.profileCatalogSnapshots.mu.Unlock()
	if len(service.profileCatalogSnapshots.snapshots) > 2 ||
		service.profileCatalogSnapshots.totalRecords > 4 {
		t.Fatalf(
			"snapshot bounds = %d snapshots / %d records",
			len(service.profileCatalogSnapshots.snapshots),
			service.profileCatalogSnapshots.totalRecords,
		)
	}
}

func TestValidateProfileCatalogSnapshotRejectsDuplicateIdentity(t *testing.T) {
	version := mustNewStateVersion()
	contentHash := "sha256:" + strings.Repeat("1", 64)
	catalog := &model.ProfileList{
		Profiles: []model.ProfileSummary{
			{
				ID:               "profile-duplicate",
				SourceName:       "duplicate.yaml",
				Engine:           "mihomo",
				ConfigHash:       "config-hash",
				ContentSizeBytes: 1,
				ContentSHA256:    contentHash,
			},
			{
				ID:               "profile-duplicate",
				SourceName:       "duplicate.yaml",
				Engine:           "mihomo",
				ConfigHash:       "config-hash",
				ContentSizeBytes: 1,
				ContentSHA256:    contentHash,
			},
		},
		StateVersion: version,
	}
	if err := validateProfileCatalogSnapshot(catalog); !errors.Is(
		err,
		ErrProfileCatalogSnapshotInvalid,
	) {
		t.Fatalf("duplicate profile catalogue error = %v", err)
	}
}

func TestValidateProfileCatalogSnapshotAllowsEmptyLegacyConfigHash(t *testing.T) {
	summary := validProfileCatalogSummaryForTest()
	summary.ConfigHash = ""
	catalog := &model.ProfileList{
		ActiveProfileID: summary.ID,
		Profiles:        []model.ProfileSummary{summary},
		StateVersion:    mustNewStateVersion(),
	}

	if err := validateProfileCatalogSnapshot(catalog); err != nil {
		t.Fatalf("legacy catalogue with empty config hash = %v, want valid", err)
	}
}

func TestValidateProfileCatalogSnapshotRejectsMalformedAuthorityFields(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*model.ProfileList)
	}{
		{
			name: "padded profile ID",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ID = " profile-summary"
				catalog.ActiveProfileID = catalog.Profiles[0].ID
			},
		},
		{
			name: "oversized profile ID",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ID = strings.Repeat("i", 257)
				catalog.ActiveProfileID = catalog.Profiles[0].ID
			},
		},
		{
			name: "padded source name",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].SourceName = "summary.yaml "
			},
		},
		{
			name: "source name control character",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].SourceName = "summary\n.yaml"
			},
		},
		{
			name: "oversized source name",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].SourceName = strings.Repeat("s", 513)
			},
		},
		{
			name: "padded engine",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].Engine = " mihomo"
			},
		},
		{
			name: "oversized engine",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].Engine = strings.Repeat("e", 129)
			},
		},
		{
			name: "padded config hash",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ConfigHash = " config-hash"
			},
		},
		{
			name: "config hash control character",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ConfigHash = "config\x00hash"
			},
		},
		{
			name: "oversized config hash",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ConfigHash = strings.Repeat("c", 513)
			},
		},
		{
			name: "negative import time",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ImportedAt = -1
			},
		},
		{
			name: "negative update time",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].UpdatedAt = -1
			},
		},
		{
			name: "empty content",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ContentSizeBytes = 0
			},
		},
		{
			name: "oversized content",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ContentSizeBytes = MaxProfileContentBytes + 1
			},
		},
		{
			name: "non-canonical content hash",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ContentSHA256 = "sha256:" + strings.Repeat("A", 64)
			},
		},
		{
			name: "node count overflow",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].NodeCount = 4097
			},
		},
		{
			name: "proxy group count overflow",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].ProxyGroupCount = 4097
			},
		},
		{
			name: "rule count overflow",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].RuleCount = model.MaxProfileRuleItems + 1
			},
		},
		{
			name: "warning count overflow",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].WarningCount = 4097
			},
		},
		{
			name: "active marker missing",
			mutate: func(catalog *model.ProfileList) {
				catalog.Profiles[0].Active = false
			},
		},
		{
			name: "active identity missing",
			mutate: func(catalog *model.ProfileList) {
				catalog.ActiveProfileID = ""
			},
		},
		{
			name: "active identity padded",
			mutate: func(catalog *model.ProfileList) {
				catalog.ActiveProfileID = " profile-summary"
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			summary := validProfileCatalogSummaryForTest()
			catalog := &model.ProfileList{
				ActiveProfileID: summary.ID,
				Profiles:        []model.ProfileSummary{summary},
				StateVersion:    mustNewStateVersion(),
			}
			test.mutate(catalog)
			if err := validateProfileCatalogSnapshot(catalog); !errors.Is(
				err,
				ErrProfileCatalogSnapshotInvalid,
			) {
				t.Fatalf("malformed catalogue error = %v, want snapshot-invalid", err)
			}
		})
	}
}

func validProfileCatalogSummaryForTest() model.ProfileSummary {
	return model.ProfileSummary{
		ID:               "profile-summary",
		SourceName:       "summary.yaml",
		Engine:           "mihomo",
		ConfigHash:       "config-hash",
		ImportedAt:       1,
		UpdatedAt:        2,
		ContentSizeBytes: 1,
		ContentSHA256:    "sha256:" + strings.Repeat("1", 64),
		NodeCount:        1,
		ProxyGroupCount:  2,
		RuleCount:        3,
		WarningCount:     4,
		Active:           true,
	}
}

func saveProfileCatalogFixtures(
	t *testing.T,
	service *Service,
	count int,
) []*model.Profile {
	t.Helper()
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read profile fixture: %v", err)
	}
	saved := make([]*model.Profile, 0, count)
	for index := 0; index < count; index++ {
		profile, saveErr := service.SaveProfile(
			context.Background(),
			model.ImportProfileRequest{
				SourceName: "catalogue-" + time.Unix(int64(index), 0).UTC().Format("150405") + ".yaml",
				Content:    string(content),
			},
		)
		if saveErr != nil {
			t.Fatalf("save profile catalogue fixture %d: %v", index, saveErr)
		}
		saved = append(saved, profile)
	}
	return saved
}

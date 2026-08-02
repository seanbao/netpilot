package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRuntimeObservationPageFiltersExactOwnerBeforePaging(t *testing.T) {
	service, profileID, version, owner, now := runtimeObservationPageFixture(t)

	exact := []model.RuntimeObservation{
		runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerConnectionMonitor,
			1,
			"shared-owner-id",
			now.Unix()-4,
		),
		runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerAutomaticProbe,
			2,
			"shared-owner-id",
			now.Unix()-3,
		),
		runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerManualProbe,
			3,
			"shared-owner-id",
			now.Unix()-2,
		),
		runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerStartupSelfTest,
			4,
			"shared-owner-id",
			now.Unix()-1,
		),
		runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerConnectionMonitor,
			5,
			"old-exact-owner",
			now.Unix()-1000,
		),
	}

	mismatched := runtimeObservationOwnerMismatchRecords(owner, now)
	// This record is deliberately non-canonical. It must be discarded by the
	// exact-owner predicate before snapshot-record validation is attempted.
	nonCanonical := runtimeObservationPageRecord(
		owner,
		model.RuntimeEvidenceProducerConnectionMonitor,
		90,
		"unmatched-noncanonical",
		now.Unix()+90,
	)
	nonCanonical.Provenance.TunnelSession.Revision++
	nonCanonical.State = "CLOSED"
	mismatched = append(mismatched, nonCanonical)

	source := append(append([]model.RuntimeObservation(nil), mismatched...), exact...)
	setRuntimeObservationPageSource(t, service, profileID, source)

	first, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &owner,
			PageSize: 2,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list first exact-owner page: %v", err)
	}
	pages := drainRuntimeObservationPages(t, service, first, now)
	if first.SourceTotal != len(source) ||
		first.MatchedTotal != len(exact) ||
		len(pages) != len(exact) {
		t.Fatalf(
			"exact-owner totals = source %d / matched %d / drained %d, want %d / %d / %d",
			first.SourceTotal,
			first.MatchedTotal,
			len(pages),
			len(source),
			len(exact),
			len(exact),
		)
	}
	if first.StateVersion != version || first.Owner != owner {
		t.Fatalf(
			"exact-owner snapshot metadata = owner %#v / version %#v, want %#v / %#v",
			first.Owner,
			first.StateVersion,
			owner,
			version,
		)
	}

	identities := make(map[string]struct{}, len(pages))
	producers := make(map[model.RuntimeEvidenceProducerKind]struct{})
	for _, observation := range pages {
		if !runtimeEvidenceMatchesOwner(observation.Provenance, owner) {
			t.Fatalf("page leaked a different owner: %#v", observation)
		}
		identity := runtimeEvidenceIdentityKey(
			observation.Provenance,
			observation.ID,
		)
		if _, duplicate := identities[identity]; duplicate {
			t.Fatalf("page repeated exact evidence identity %q", identity)
		}
		identities[identity] = struct{}{}
		producers[observation.Provenance.Producer.Kind] = struct{}{}
	}
	if len(identities) != len(exact) {
		t.Fatalf("drained %d unique identities, want %d", len(identities), len(exact))
	}
	for _, kind := range []model.RuntimeEvidenceProducerKind{
		model.RuntimeEvidenceProducerConnectionMonitor,
		model.RuntimeEvidenceProducerAutomaticProbe,
		model.RuntimeEvidenceProducerManualProbe,
		model.RuntimeEvidenceProducerStartupSelfTest,
	} {
		if _, exists := producers[kind]; !exists {
			t.Fatalf("exact owner omitted producer kind %q", kind)
		}
	}
}

func TestRuntimeObservationPageFreezesCrossPageSourceWithoutRepeatsOrOmissions(
	t *testing.T,
) {
	service, profileID, _, owner, now := runtimeObservationPageFixture(t)
	source := make([]model.RuntimeObservation, 0, 7)
	want := make(map[string]struct{}, 7)
	for index := 0; index < 7; index++ {
		id := fmt.Sprintf("frozen-%02d", index)
		observation := runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerConnectionMonitor,
			index+1,
			id,
			now.Unix()+int64(index),
		)
		observation.Chain = []string{"ORIGINAL", id}
		source = append(source, observation)
		want[runtimeEvidenceIdentityKey(observation.Provenance, id)] = struct{}{}
	}
	setRuntimeObservationPageSource(t, service, profileID, source)

	first, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &owner,
			PageSize: 3,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list first frozen page: %v", err)
	}
	if len(first.Observations) != 3 || first.NextPageToken == "" {
		t.Fatalf("first frozen page = %#v", first)
	}

	// Change both durable content and its state version after linearization.
	// Continuations must never observe either mutation.
	late := runtimeObservationPageRecord(
		owner,
		model.RuntimeEvidenceProducerConnectionMonitor,
		99,
		"late-after-first-page",
		now.Unix()+99,
	)
	store := service.stateStore()
	store.mu.Lock()
	store.state.Observations[profileID][0].Chain[0] = "MUTATED"
	store.state.Observations[profileID] = append(
		store.state.Observations[profileID],
		late,
	)
	store.version.Generation++
	store.mu.Unlock()

	secondRequest := model.RuntimeObservationPageRequest{
		PageToken: first.NextPageToken,
	}
	second, err := service.ListRuntimeObservationPage(
		context.Background(),
		secondRequest,
		now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("list second frozen page: %v", err)
	}
	repeated, err := service.ListRuntimeObservationPage(
		context.Background(),
		secondRequest,
		now.Add(2*time.Second),
	)
	if err != nil {
		t.Fatalf("repeat second frozen page: %v", err)
	}
	if !reflect.DeepEqual(second, repeated) {
		t.Fatalf("repeated continuation changed: first=%#v repeated=%#v", second, repeated)
	}

	// Mutating a returned page must not mutate the retained snapshot.
	second.Observations[0].Chain[0] = "CALLER-MUTATED"
	second.Observations[0].Provenance.Producer.OpaqueID =
		"rm1:ffffffffffffffffffffffffffffffff"
	secondAgain, err := service.ListRuntimeObservationPage(
		context.Background(),
		secondRequest,
		now.Add(3*time.Second),
	)
	if err != nil {
		t.Fatalf("repeat second page after caller mutation: %v", err)
	}
	if secondAgain.Observations[0].Chain[0] != "ORIGINAL" ||
		secondAgain.Observations[0].Provenance.Producer.OpaqueID ==
			"rm1:ffffffffffffffffffffffffffffffff" {
		t.Fatalf("caller mutated retained observation snapshot: %#v", secondAgain)
	}

	drained := append([]model.RuntimeObservation(nil), first.Observations...)
	drained = append(drained, secondAgain.Observations...)
	token := secondAgain.NextPageToken
	for token != "" {
		page, pageErr := service.ListRuntimeObservationPage(
			context.Background(),
			model.RuntimeObservationPageRequest{PageToken: token},
			now.Add(4*time.Second),
		)
		if pageErr != nil {
			t.Fatalf("drain frozen continuation: %v", pageErr)
		}
		assertRuntimeObservationSnapshotMetadata(t, first, page)
		drained = append(drained, page.Observations...)
		token = page.NextPageToken
	}

	got := make(map[string]struct{}, len(drained))
	for _, observation := range drained {
		if observation.ID == late.ID {
			t.Fatalf("frozen snapshot leaked later observation %q", late.ID)
		}
		if len(observation.Chain) == 0 || observation.Chain[0] != "ORIGINAL" {
			t.Fatalf("frozen snapshot leaked source mutation: %#v", observation)
		}
		identity := runtimeEvidenceIdentityKey(
			observation.Provenance,
			observation.ID,
		)
		if _, duplicate := got[identity]; duplicate {
			t.Fatalf("cross-page snapshot repeated identity %q", identity)
		}
		got[identity] = struct{}{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cross-page identities = %#v, want %#v", got, want)
	}
}

func TestRuntimeObservationPageTokenLifecycleFailsClosed(t *testing.T) {
	service, profileID, _, owner, now := runtimeObservationPageFixture(t)
	setRuntimeObservationPageSource(
		t,
		service,
		profileID,
		runtimeObservationPageRecords(owner, now, 3),
	)
	service.runtimePages.ttl = time.Second

	first, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &owner,
			PageSize: 1,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list expiring first page: %v", err)
	}
	if first.NextPageToken == "" {
		t.Fatalf("first page has no continuation: %#v", first)
	}

	for name, request := range map[string]model.RuntimeObservationPageRequest{
		"owner injection": {
			Owner:     &owner,
			PageToken: first.NextPageToken,
		},
		"page-size injection": {
			PageSize:  1,
			PageToken: first.NextPageToken,
		},
		"minimum-version injection": {
			PageToken:           first.NextPageToken,
			MinimumStateVersion: &first.StateVersion,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, listErr := service.ListRuntimeObservationPage(
				context.Background(),
				request,
				now,
			); !errors.Is(listErr, ErrRuntimeObservationPageRequest) {
				t.Fatalf(
					"continuation selector injection error = %v, want request error",
					listErr,
				)
			}
		})
	}

	for name, token := range map[string]string{
		"forged": "roc1_forged",
		"oversized": strings.Repeat(
			"x",
			MaxRuntimeObservationPageTokenBytes+1,
		),
	} {
		t.Run(name, func(t *testing.T) {
			if _, listErr := service.ListRuntimeObservationPage(
				context.Background(),
				model.RuntimeObservationPageRequest{PageToken: token},
				now,
			); !errors.Is(listErr, ErrRuntimeObservationPageToken) {
				t.Fatalf("invalid token error = %v, want page-token error", listErr)
			}
		})
	}

	if _, err := New().ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			PageToken: first.NextPageToken,
		},
		now,
	); !errors.Is(err, ErrRuntimeObservationPageToken) {
		t.Fatalf("cross-Service token error = %v, want page-token error", err)
	}
	if _, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			PageToken: first.NextPageToken,
		},
		now.Add(time.Second),
	); !errors.Is(err, ErrRuntimeObservationPageToken) {
		t.Fatalf("expired token error = %v, want page-token error", err)
	}

	fresh, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &owner,
			PageSize: 1,
		},
		now.Add(2*time.Second),
	)
	if err != nil {
		t.Fatalf("list fresh page before close: %v", err)
	}
	if err := service.Close(); err != nil {
		t.Fatalf("close service: %v", err)
	}
	if _, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			PageToken: fresh.NextPageToken,
		},
		now.Add(2*time.Second),
	); !errors.Is(err, ErrRuntimeObservationPageToken) {
		t.Fatalf("post-close token error = %v, want page-token error", err)
	}
}

func TestRuntimeObservationPageMinimumStateVersionFailsClosed(t *testing.T) {
	service, profileID, version, owner, now := runtimeObservationPageFixture(t)
	setRuntimeObservationPageSource(
		t,
		service,
		profileID,
		runtimeObservationPageRecords(owner, now, 2),
	)

	first, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:               &owner,
			PageSize:            1,
			MinimumStateVersion: &version,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list page with covered minimum: %v", err)
	}
	if first.StateVersion != version {
		t.Fatalf("snapshot version = %#v, want %#v", first.StateVersion, version)
	}

	future := version
	future.Generation++
	otherLineage := model.StateVersion{
		Lineage:    "s1:ffffffffffffffffffffffffffffffff",
		Generation: version.Generation,
	}
	invalid := model.StateVersion{}
	for name, minimum := range map[string]model.StateVersion{
		"future generation": future,
		"other lineage":     otherLineage,
		"invalid":           invalid,
	} {
		t.Run(name, func(t *testing.T) {
			if _, listErr := service.ListRuntimeObservationPage(
				context.Background(),
				model.RuntimeObservationPageRequest{
					Owner:               &owner,
					PageSize:            1,
					MinimumStateVersion: &minimum,
				},
				now,
			); !errors.Is(
				listErr,
				ErrRuntimeObservationMinimumStateVersion,
			) {
				t.Fatalf(
					"minimum version %#v error = %v, want minimum-version error",
					minimum,
					listErr,
				)
			}
		})
	}
}

func TestRuntimeObservationSnapshotStoreEnforcesCapacityAndEvictsOldest(
	t *testing.T,
) {
	service, profileID, _, owner, now := runtimeObservationPageFixture(t)
	setRuntimeObservationPageSource(
		t,
		service,
		profileID,
		runtimeObservationPageRecords(owner, now, 3),
	)
	service.runtimePages.capacity = 1
	service.runtimePages.recordCapacity = 6

	first, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &owner,
			PageSize: 1,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list first bounded snapshot: %v", err)
	}
	second, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &owner,
			PageSize: 1,
		},
		now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("list second bounded snapshot: %v", err)
	}
	if first.NextPageToken == second.NextPageToken {
		t.Fatal("independent snapshots reused a continuation capability")
	}
	if _, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			PageToken: first.NextPageToken,
		},
		now.Add(time.Second),
	); !errors.Is(err, ErrRuntimeObservationPageToken) {
		t.Fatalf("evicted token error = %v, want page-token error", err)
	}

	service.runtimePages.mu.Lock()
	snapshotCount := len(service.runtimePages.snapshots)
	totalRecords := service.runtimePages.totalRecords
	totalBytes := service.runtimePages.totalBytes
	service.runtimePages.mu.Unlock()
	if snapshotCount != 1 || totalRecords != 3 || totalBytes <= 0 {
		t.Fatalf(
			"bounded store = %d snapshots / %d records / %d bytes, want 1 / 3 / positive",
			snapshotCount,
			totalRecords,
			totalBytes,
		)
	}

	tooSmallRecords, _, _, tooSmallOwner, tooSmallNow :=
		runtimeObservationPageFixture(t)
	setRuntimeObservationPageSource(
		t,
		tooSmallRecords,
		tooSmallOwner.ProfileID,
		runtimeObservationPageRecords(tooSmallOwner, tooSmallNow, 3),
	)
	tooSmallRecords.runtimePages.recordCapacity = 2
	if _, err := tooSmallRecords.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &tooSmallOwner,
			PageSize: 1,
		},
		tooSmallNow,
	); !errors.Is(err, ErrRuntimeObservationSnapshotTooLarge) {
		t.Fatalf("record-capacity error = %v, want snapshot-too-large", err)
	}

	tooSmallBytes, _, _, tooSmallByteOwner, tooSmallByteNow :=
		runtimeObservationPageFixture(t)
	setRuntimeObservationPageSource(
		t,
		tooSmallBytes,
		tooSmallByteOwner.ProfileID,
		runtimeObservationPageRecords(tooSmallByteOwner, tooSmallByteNow, 3),
	)
	tooSmallBytes.runtimePages.byteCapacity = 1
	if _, err := tooSmallBytes.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &tooSmallByteOwner,
			PageSize: 1,
		},
		tooSmallByteNow,
	); !errors.Is(err, ErrRuntimeObservationSnapshotTooLarge) {
		t.Fatalf("byte-capacity error = %v, want snapshot-too-large", err)
	}
}

func TestRuntimeObservationPageMarksSaturatedSourceRetention(t *testing.T) {
	service, profileID, _, owner, now := runtimeObservationPageFixture(t)
	source := runtimeObservationPageRecords(owner, now, maxObservations)
	setRuntimeObservationPageSource(t, service, profileID, source)

	first, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &owner,
			PageSize: MaxRuntimeObservationPageSize,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list saturated source page: %v", err)
	}
	if !first.SourceRetentionSaturated ||
		first.SourceTotal != maxObservations ||
		first.MatchedTotal != maxObservations ||
		len(first.Observations) != int(MaxRuntimeObservationPageSize) ||
		first.NextPageToken == "" {
		t.Fatalf("saturated source page = %#v", first)
	}
}

func TestRuntimeObservationPageConcurrentContinuationsReturnDetachedPages(
	t *testing.T,
) {
	service, profileID, _, owner, now := runtimeObservationPageFixture(t)
	const recordCount = 73
	setRuntimeObservationPageSource(
		t,
		service,
		profileID,
		runtimeObservationPageRecords(owner, now, recordCount),
	)
	first, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			Owner:    &owner,
			PageSize: 7,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list first concurrent page: %v", err)
	}

	const workers = 24
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wait sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			<-start
			seen := make(map[string]struct{}, recordCount)
			for _, observation := range first.Observations {
				seen[runtimeEvidenceIdentityKey(
					observation.Provenance,
					observation.ID,
				)] = struct{}{}
			}
			token := first.NextPageToken
			for token != "" {
				page, pageErr := service.ListRuntimeObservationPage(
					context.Background(),
					model.RuntimeObservationPageRequest{PageToken: token},
					now.Add(time.Duration(worker+1)*time.Millisecond),
				)
				if pageErr != nil {
					errs <- fmt.Errorf("worker %d continuation: %w", worker, pageErr)
					return
				}
				if page.SnapshotID != first.SnapshotID ||
					page.StateVersion != first.StateVersion ||
					page.SnapshotUnixMS != first.SnapshotUnixMS ||
					page.MatchedTotal != first.MatchedTotal ||
					page.SourceTotal != first.SourceTotal ||
					page.Owner != first.Owner {
					errs <- fmt.Errorf(
						"worker %d metadata drift: %#v",
						worker,
						page,
					)
					return
				}
				for index := range page.Observations {
					observation := &page.Observations[index]
					identity := runtimeEvidenceIdentityKey(
						observation.Provenance,
						observation.ID,
					)
					if _, duplicate := seen[identity]; duplicate {
						errs <- fmt.Errorf(
							"worker %d repeated identity %q",
							worker,
							identity,
						)
						return
					}
					seen[identity] = struct{}{}
					observation.Chain[0] =
						fmt.Sprintf("CALLER-%02d", worker)
					observation.Provenance.Producer.Generation++
				}
				token = page.NextPageToken
			}
			if len(seen) != recordCount {
				errs <- fmt.Errorf(
					"worker %d drained %d records, want %d",
					worker,
					len(seen),
					recordCount,
				)
			}
		}(worker)
	}
	close(start)
	wait.Wait()
	close(errs)
	for workerErr := range errs {
		t.Error(workerErr)
	}

	repeated, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			PageToken: first.NextPageToken,
		},
		now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("repeat continuation after concurrent callers: %v", err)
	}
	for _, observation := range repeated.Observations {
		if len(observation.Chain) == 0 || observation.Chain[0] != "CHAIN" ||
			observation.Provenance.Producer.Generation != 1 {
			t.Fatalf("concurrent caller mutated retained snapshot: %#v", observation)
		}
	}
}

func runtimeObservationPageFixture(
	t *testing.T,
) (
	*Service,
	string,
	model.StateVersion,
	model.RuntimeEvidenceOwner,
	time.Time,
) {
	t.Helper()
	service, profileID := runtimeEvidenceServiceForTest(t)
	store := service.stateStore()
	store.mu.Lock()
	version := store.versionLocked()
	store.mu.Unlock()
	owner := model.RuntimeEvidenceOwner{
		ProfileID: profileID,
		TunnelSession: model.RuntimeEvidenceTunnelSession{
			OpaqueID:      runtimeEvidenceSessionIDForTest,
			Generation:    7,
			Revision:      11,
			UpdatedUnixMS: 1_735_689_600_123,
		},
		TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{
			ConfigSHA256:       runtimeEvidenceArtifactForTest,
			SourceStateVersion: version,
			SmartRouting:       true,
		},
	}
	return service, profileID, version, owner,
		time.Unix(1_735_689_600, 0).UTC()
}

func runtimeObservationPageRecords(
	owner model.RuntimeEvidenceOwner,
	now time.Time,
	count int,
) []model.RuntimeObservation {
	records := make([]model.RuntimeObservation, 0, count)
	for index := 0; index < count; index++ {
		records = append(
			records,
			runtimeObservationPageRecord(
				owner,
				model.RuntimeEvidenceProducerConnectionMonitor,
				index+1,
				fmt.Sprintf("page-observation-%04d", index),
				now.Unix()+int64(index),
			),
		)
	}
	return records
}

func runtimeObservationPageRecord(
	owner model.RuntimeEvidenceOwner,
	producerKind model.RuntimeEvidenceProducerKind,
	producerIdentity int,
	id string,
	observedAt int64,
) model.RuntimeObservation {
	prefix := map[model.RuntimeEvidenceProducerKind]string{
		model.RuntimeEvidenceProducerConnectionMonitor: "rm1",
		model.RuntimeEvidenceProducerAutomaticProbe:    "ap1",
		model.RuntimeEvidenceProducerManualProbe:       "mp1",
		model.RuntimeEvidenceProducerStartupSelfTest:   "sp1",
	}[producerKind]
	return model.RuntimeObservation{
		ID:            id,
		ProfileID:     owner.ProfileID,
		State:         "closed",
		Host:          id + ".example",
		Destination:   "203.0.113.1:443",
		Rule:          "MATCH",
		Outbound:      "DIRECT",
		OutboundType:  "direct",
		Chain:         []string{"CHAIN", id},
		UploadBytes:   int64(producerIdentity),
		DownloadBytes: int64(producerIdentity + 1),
		CreatedAt:     observedAt,
		ObservedAt:    observedAt,
		ClosedAt:      observedAt,
		Suspect:       true,
		Reason:        "pagination fixture",
		Provenance: &model.RuntimeEvidenceProvenance{
			ProfileID:      owner.ProfileID,
			TunnelSession:  owner.TunnelSession,
			TunnelArtifact: owner.TunnelArtifact,
			Producer: model.RuntimeEvidenceProducerRef{
				OpaqueID: fmt.Sprintf(
					"%s:%032x",
					prefix,
					producerIdentity,
				),
				Generation: 1,
				Kind:       producerKind,
			},
		},
	}
}

func runtimeObservationOwnerMismatchRecords(
	owner model.RuntimeEvidenceOwner,
	now time.Time,
) []model.RuntimeObservation {
	type ownerMutation struct {
		name   string
		mutate func(*model.RuntimeEvidenceProvenance)
	}
	mutations := []ownerMutation{
		{
			name: "profile",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.ProfileID = "different-profile"
			},
		},
		{
			name: "session opaque id",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.TunnelSession.OpaqueID =
					strings.Repeat("a", 64)
			},
		},
		{
			name: "session generation",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.TunnelSession.Generation++
			},
		},
		{
			name: "session revision",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.TunnelSession.Revision++
			},
		},
		{
			name: "session update time",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.TunnelSession.UpdatedUnixMS++
			},
		},
		{
			name: "artifact hash",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.TunnelArtifact.ConfigSHA256 =
					strings.Repeat("b", 64)
			},
		},
		{
			name: "artifact source lineage",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.TunnelArtifact.SourceStateVersion.Lineage =
					"s1:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
			},
		},
		{
			name: "artifact source generation",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.TunnelArtifact.SourceStateVersion.Generation++
			},
		},
		{
			name: "artifact smart routing",
			mutate: func(provenance *model.RuntimeEvidenceProvenance) {
				provenance.TunnelArtifact.SmartRouting =
					!provenance.TunnelArtifact.SmartRouting
			},
		},
	}
	records := make([]model.RuntimeObservation, 0, len(mutations))
	for index, mutation := range mutations {
		record := runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerConnectionMonitor,
			100+index,
			"owner-mismatch-"+strings.ReplaceAll(mutation.name, " ", "-"),
			now.Unix()+int64(100+index),
		)
		mutation.mutate(record.Provenance)
		records = append(records, record)
	}
	return records
}

func setRuntimeObservationPageSource(
	t *testing.T,
	service *Service,
	profileID string,
	observations []model.RuntimeObservation,
) {
	t.Helper()
	store := service.stateStore()
	store.mu.Lock()
	store.state.Observations[profileID] =
		cloneRuntimeObservations(observations)
	store.mu.Unlock()
}

func drainRuntimeObservationPages(
	t *testing.T,
	service *Service,
	first *model.RuntimeObservationPage,
	now time.Time,
) []model.RuntimeObservation {
	t.Helper()
	drained := append([]model.RuntimeObservation(nil), first.Observations...)
	token := first.NextPageToken
	pageNumber := 1
	for token != "" {
		page, err := service.ListRuntimeObservationPage(
			context.Background(),
			model.RuntimeObservationPageRequest{PageToken: token},
			now.Add(time.Duration(pageNumber)*time.Second),
		)
		if err != nil {
			t.Fatalf("list runtime observation page %d: %v", pageNumber+1, err)
		}
		assertRuntimeObservationSnapshotMetadata(t, first, page)
		drained = append(drained, page.Observations...)
		token = page.NextPageToken
		pageNumber++
	}
	return drained
}

func assertRuntimeObservationSnapshotMetadata(
	t *testing.T,
	first *model.RuntimeObservationPage,
	next *model.RuntimeObservationPage,
) {
	t.Helper()
	if next.Owner != first.Owner ||
		next.SourceTotal != first.SourceTotal ||
		next.MatchedTotal != first.MatchedTotal ||
		next.StateVersion != first.StateVersion ||
		next.SnapshotID != first.SnapshotID ||
		next.SnapshotUnixMS != first.SnapshotUnixMS ||
		next.SourceRetentionSaturated != first.SourceRetentionSaturated {
		t.Fatalf("continuation metadata drifted: first=%#v next=%#v", first, next)
	}
}

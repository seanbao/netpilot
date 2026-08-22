package appservice

import (
	"encoding/json"
	"reflect"

	"github.com/seanbao/netpilot/internal/routing"
)

func temporaryStoredProfileID(r RuntimeTemporaryTargetRouteStoredRecord) string {
	if r.Scoped != nil {
		return r.Scoped.ProfileID
	}
	return r.Record.Authority.Source.Profile.ID
}
func temporaryStoredTarget(r RuntimeTemporaryTargetRouteStoredRecord) routing.TargetIdentity {
	if r.Scoped != nil {
		return r.Scoped.Source.Source.Target.Identity
	}
	return r.SourceObservation.Target
}
func temporaryStoredRecordID(r RuntimeTemporaryTargetRouteStoredRecord) string {
	if r.Scoped != nil {
		return r.Scoped.RecordID
	}
	return r.Record.RecordID
}
func temporaryStoredRecordRevision(r RuntimeTemporaryTargetRouteStoredRecord) uint64 {
	if r.Scoped != nil {
		return r.Scoped.Revision
	}
	return r.Record.Revision
}
func temporaryStoredRecordDigest(r RuntimeTemporaryTargetRouteStoredRecord) string {
	if r.Scoped != nil {
		return r.Scoped.IdentitySHA256
	}
	return r.Record.IdentitySHA256
}
func temporaryStoredCreatedAt(r RuntimeTemporaryTargetRouteStoredRecord) int64 {
	if r.Scoped != nil {
		return r.Scoped.CreatedAtUnixMS
	}
	return r.Record.CreatedAtUnixMS
}
func temporaryStoredExpiresAt(r RuntimeTemporaryTargetRouteStoredRecord) int64 {
	if r.Scoped != nil {
		return r.Scoped.ExpiresAtUnixMS
	}
	return r.Record.ExpiresAtUnixMS
}
func temporaryStoredConfigurationRevision(r RuntimeTemporaryTargetRouteStoredRecord) string {
	if r.Scoped != nil {
		return r.Scoped.Source.Grant.ConfigurationRevision
	}
	return r.Record.Authority.Source.ConfigurationRevision
}

func temporaryScopedRecordDigest(r RuntimeTemporaryTargetScopedRecord) string {
	r.IdentitySHA256 = ""
	b, _ := json.Marshal(r)
	return "sha256:" + sha256Hex(b)
}

func validateTemporaryScopedStoredRecord(r RuntimeTemporaryTargetRouteStoredRecord) error {
	s := r.Scoped
	if s == nil || !reflect.DeepEqual(r.Record, routing.TemporaryTargetRouteRecord{}) || r.SourceObservation != (RuntimeTemporaryTargetRouteObservationRef{}) ||
		len(r.RecentUses) != 0 || s.SchemaVersion != 1 || !validRuntimeTemporaryTargetID(s.RecordID, "ttr1:") || s.Revision == 0 ||
		!validConfigurationRevision(s.IdentitySHA256) || temporaryScopedRecordDigest(*s) != s.IdentitySHA256 ||
		!runtimeCatalogBoundedText(s.ProfileID, 128) || s.CreatedAtUnixMS <= 0 ||
		s.ExpiresAtUnixMS <= s.CreatedAtUnixMS || s.Source.SelectedCandidate == nil ||
		s.Source.Grant.ProfileID != s.ProfileID || !validRuntimeTemporaryTargetID(s.Source.Grant.RecordID, "egr1:") ||
		s.Source.Grant.RecordRevision == 0 || !validConfigurationRevision(s.Source.Grant.RecordSHA256) ||
		!validConfigurationRevision(s.Source.Grant.SlotRevision) || !validConfigurationRevision(s.Source.Grant.ConfigurationRevision) ||
		!validConfigurationRevision(s.Source.Grant.CatalogIdentitySHA256) ||
		s.Source.Source.Publication != s.Source.Grant.Publication || s.Source.Source.Target.Identity.Port == 0 ||
		routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: &s.Source.Source.Target.Identity}) != nil ||
		len(s.Source.Candidates) != 1 || len(s.Source.Source.Candidates) != 1 || len(s.Source.VerifiedAddresses) > 1 ||
		!reflect.DeepEqual(s.Source.Candidates[0], *s.Source.SelectedCandidate) || !reflect.DeepEqual(s.Source.Source.Candidates[0], *s.Source.SelectedCandidate) ||
		!temporaryScopedCandidateAllowed(s.Source.Grant, s.Source.Source, *s.Source.SelectedCandidate) {
		return ErrRuntimeTemporaryTargetRouteObservation
	}
	lifetime := s.ExpiresAtUnixMS - s.CreatedAtUnixMS
	if lifetime != 300_000 && lifetime != 900_000 && lifetime != 1_800_000 {
		return ErrRuntimeTemporaryTargetRouteObservation
	}
	for _, address := range s.Source.VerifiedAddresses {
		if s.Source.Source.Target.Identity.Kind != routing.TargetDomain || s.Source.Source.Target.Identity.Protocol != routing.TargetTCP ||
			address.Address != s.Source.Source.Observation.DestinationIP || !validConfigurationRevision(address.VerificationIdentitySHA256) ||
			address.VerifiedAtUnixMS < s.Source.Source.Observation.SettledAtUnixMS || address.ValidUntilUnixMS <= address.VerifiedAtUnixMS ||
			address.ValidUntilUnixMS-address.VerifiedAtUnixMS > 120_000 || s.CreatedAtUnixMS >= address.ValidUntilUnixMS {
			return ErrRuntimeTemporaryTargetRouteObservation
		}
	}
	return nil
}

// Durable desired grant metadata can narrow/retire a directive, never grant
// execution. Private anchors and actual Native custody are still required for
// every executable preparation, including after process replacement.
func temporaryScopedDesiredGrantCurrentLocked(store *stateStore, r RuntimeTemporaryTargetScopedRecord, now int64) bool {
	b := r.Source.Grant
	slot, found := enhancementRuntimeSlotLocked(store, r.ProfileID, b.RecordID)
	if !found || slot.Record.Revision != b.RecordRevision || slot.Record.IdentitySHA256 != b.RecordSHA256 || slot.ScopeSHA256 != b.ScopeSHA256 ||
		slot.Record.ExpiresAtUnixMS != 0 && now >= slot.Record.ExpiresAtUnixMS ||
		enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, r.ProfileID, slot.ScopeSHA256) != b.SlotRevision {
		return false
	}
	return temporaryScopedSoleGrantOwnerLocked(store, b, r.Source.Source)
}

func reconcileRuntimeTemporaryTargetScopedGrantStateLocked(store *stateStore, now int64) error {
	value := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	if value == nil {
		return nil
	}
	changed := false
	for i, stored := range value.Records {
		if stored.Scoped == nil || stored.State != RuntimeTemporaryTargetActive {
			continue
		}
		revision, err := profileConfigurationRevision(store.state, stored.Scoped.ProfileID, store.version.Lineage)
		// Comparison validity bounds NEW review/confirmation. Once explicitly
		// committed, the directive has its own immutable expiry. Future actors
		// still need a fresh opaque grant, original private native custody and
		// current DNS/target checks; readable evidence alone grants no socket.
		if err == nil && revision == stored.Scoped.Source.Grant.ConfigurationRevision && temporaryScopedDesiredGrantCurrentLocked(store, *stored.Scoped, now) {
			continue
		}
		if err := terminateRuntimeTemporaryTargetRecord(value, i, RuntimeTemporaryTargetInvalidated, now); err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	pruneRuntimeTemporaryTargetHistory(value)
	return store.mutateAndSaveLocked(func() { store.state.RuntimeTemporaryTargetRoutes = value })
}

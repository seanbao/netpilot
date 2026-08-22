package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

type persistentStatusReader struct {
	value                RuntimePersistentRepairExecutionPublication
	readErr, validateErr error
	validated            bool
	onValidate           func()
}

func (r *persistentStatusReader) ReadRuntimePersistentRepairExecution(context.Context) (RuntimePersistentRepairExecutionPublication, error) {
	b, _ := json.Marshal(r.value)
	var v RuntimePersistentRepairExecutionPublication
	_ = json.Unmarshal(b, &v)
	return v, r.readErr
}
func (r *persistentStatusReader) ValidateRuntimePersistentRepairExecution(context.Context, RuntimePersistentRepairExecutionPublication) error {
	r.validated = true
	if r.onValidate != nil {
		r.onValidate()
	}
	return r.validateErr
}
func persistentStatusFixture(t *testing.T) (temporaryTargetAuthorityFixture, *persistentStatusReader, *RuntimePersistentRepairMutationResult) {
	t.Helper()
	f, _, saved := persistentProjectionFixture(t)
	_ = temporaryProjectionBuild(t, f, f.now+1)
	v := f.svc.stateStore().runtimePersistentRepairIssued
	ticket := v[len(v)-1]
	a := f.reader.native
	a.SnapshotGeneration, a.SnapshotIdentitySHA256 = ticket.Generation, ticket.SnapshotIdentitySHA256
	return f, &persistentStatusReader{value: RuntimePersistentRepairExecutionPublication{Authority: a, Collection: ticket.Collection, LiveRecordIDs: []string{saved.RecordID}, ObservedAtUnixMS: f.now + 12}}, saved
}
func readPersistentStatus(t *testing.T, f temporaryTargetAuthorityFixture, r RuntimePersistentRepairExecutionReader) RuntimePersistentRepairReadResult {
	t.Helper()
	v, err := f.svc.readRuntimePersistentRepairsWithExecution(context.Background(), f.request.ProfileID, func() time.Time { return time.UnixMilli(f.now + 12) }, r)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPersistentStatusRequiresNativeIssuedValidatedMembership(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20880)
	c := f.execution(t)
	w := &currentPersistentInstallation{collection: c, current: true}
	before, version := cloneStateFile(f.svc.stateStore().state), f.svc.stateStore().version
	r := f.status(t, w)
	item := r.Records[0]
	s := r.ExecutionStatuses[item.RecordID()]
	if s.State != "confirmed_active" || s.RecordSHA256 != item.RecordSHA256() || s.CollectionEpoch != c.Binding().Epoch || !reflect.DeepEqual(before, f.svc.stateStore().state) || version != f.svc.stateStore().version {
		t.Fatal("exact current opaque membership/read-only source", s)
	}
	w.installed = func([]*RuntimePersistentRepairScopedExecutionLease) []*RuntimePersistentRepairScopedExecutionLease {
		return nil
	}
	if s := f.status(t, w).ExecutionStatuses[item.RecordID()]; s.State == "confirmed_active" {
		t.Fatal("desired membership implied installation", s)
	}
	w.err = errors.New("Native unavailable")
	if s := f.status(t, w).ExecutionStatuses[item.RecordID()]; s.State != "unavailable" {
		t.Fatal("outage implied active", s)
	}
}
func TestPersistentStatusRejectsStaleOrForgedPublication(t *testing.T) {
	for _, name := range []string{"source outage", "changed validation", "snapshot", "generation", "owner", "DNS", "collection", "unknown live", "duplicate live", "future", "stale", "literal actor", "foreign actor"} {
		t.Run(name, func(t *testing.T) {
			f := currentPersistent(t, nil)
			f.apply(t, 20881)
			c := f.execution(t)
			id := f.read(t).Records[0].RecordID()
			w := &currentPersistentInstallation{collection: c, current: true}
			w.facts = func(v RuntimePersistentRepairScopedInstallationFacts) RuntimePersistentRepairScopedInstallationFacts {
				switch name {
				case "snapshot":
					v.CatalogIdentitySHA256 = "sha256:" + strings.Repeat("f", 64)
				case "generation":
					v.Publication.NativeEpoch++
				case "owner":
					v.Publication.OwnerEpoch = "other-owner"
				case "collection":
					v.Epoch++
				case "unknown live":
					v.RecordIDs = []string{"prr1:" + strings.Repeat("b", 32)}
				case "duplicate live":
					v.RecordIDs = append(v.RecordIDs, v.RecordIDs[0])
				case "future":
					v.ObservedAtUnixMS = time.Now().Add(time.Hour).UnixMilli()
				case "stale":
					v.ObservedAtUnixMS = time.Now().Add(-6 * time.Second).UnixMilli()
				}
				return v
			}
			switch name {
			case "source outage":
				w.err = errors.New("unavailable")
			case "changed validation":
				w.current = false
			case "DNS":
				f.port.binding.current = false
			case "literal actor":
				w.installed = func([]*RuntimePersistentRepairScopedExecutionLease) []*RuntimePersistentRepairScopedExecutionLease {
					return []*RuntimePersistentRepairScopedExecutionLease{{}}
				}
			case "foreign actor":
				other := currentPersistent(t, nil)
				other.apply(t, 20882)
				foreign := other.execution(t)
				w.installed = func([]*RuntimePersistentRepairScopedExecutionLease) []*RuntimePersistentRepairScopedExecutionLease {
					return foreign.Leases()
				}
			}
			before, version := cloneStateFile(f.svc.stateStore().state), f.svc.stateStore().version
			if s := f.status(t, w).ExecutionStatuses[id]; s.State != "unavailable" || s.ExecutionSHA256 != "" || s.SnapshotSHA256 != "" {
				t.Fatal("uncertain custody advertised actor", s)
			}
			if !reflect.DeepEqual(before, f.svc.stateStore().state) || version != f.svc.stateStore().version {
				t.Fatal("status refusal mutated data")
			}
		})
	}
}
func TestPersistentStatusValidationCannotExtendAnExpiredLease(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20883)
	c := f.execution(t)
	id := f.read(t).Records[0].RecordID()
	w := &currentPersistentInstallation{collection: c, current: true}
	w.facts = func(v RuntimePersistentRepairScopedInstallationFacts) RuntimePersistentRepairScopedInstallationFacts {
		v.ValidUntilUnixMS = time.Now().UnixMilli()
		return v
	}
	before := c.Binding()
	if s := f.status(t, w).ExecutionStatuses[id]; s.State != "unavailable" {
		t.Fatal("read renewed expired installed evidence", s)
	}
	// Inject only the actual factory's clock, not a caller-crafted execution.
	c.private.clock = func() time.Time { return time.UnixMilli(before.ValidUntilUnixMS) }
	if c.Current() || !reflect.DeepEqual(c.Binding(), before) {
		t.Fatal("TTL extended by status read")
	}
}
func TestPersistentStatusSurvivesLearningClearAndConfirmsOnlyInstalledRevocation(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 20884)
	c := f.execution(t)
	id := f.read(t).Records[0].RecordID()
	w := &currentPersistentInstallation{collection: c, current: true}
	original := f.read(t).Records[0].Scoped
	f.clear(t)
	if s := f.status(t, w).ExecutionStatuses[id]; s.State != "confirmed_active" {
		t.Fatal("learning clear erased independent installation", s)
	}
	if _, o := f.change(t, 20885, nil); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
	if s := f.status(t, w).ExecutionStatuses[id]; s.State == "confirmed_inactive" || s.State == "confirmed_active" {
		t.Fatal("desired revoke claimed installed removal", s)
	}
	empty := f.execution(t)
	w.collection = empty
	if s := f.status(t, w).ExecutionStatuses[id]; s.State != "confirmed_inactive" || s.ExecutionSHA256 != "" {
		t.Fatal("actual empty opaque fence failed", s)
	}
	if !reflect.DeepEqual(original, f.read(t).Records[0].Scoped) || len(empty.Leases()) != 0 || empty.Binding().Epoch <= c.Binding().Epoch {
		t.Fatal("revoke lost immutable record/fence")
	}
}

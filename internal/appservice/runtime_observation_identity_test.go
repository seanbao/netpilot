package appservice

import (
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestObservationOwnerReuseKeepsEveryRowCheck(t *testing.T) {
	_, profile, version, owner, now := runtimeObservationPageFixture(t)
	rows := runtimeObservationPageRecords(owner, now, 3)
	rows[1].Provenance = cloneRuntimeEvidenceProvenance(rows[0].Provenance)
	rows[2].Provenance = cloneRuntimeEvidenceProvenance(rows[0].Provenance)
	state := stateFile{Observations: map[string][]model.RuntimeObservation{profile: rows}}
	if err := validateRuntimeEvidenceState(&state, version); err != nil {
		t.Fatal(err)
	}
	for name, corrupt := range map[string]func(*model.RuntimeObservation){
		"ID":         func(r *model.RuntimeObservation) { r.ID = "bad id" },
		"profile":    func(r *model.RuntimeObservation) { r.ProfileID += "-other" },
		"window":     func(r *model.RuntimeObservation) { r.Transfer = &model.RuntimeTransferObservation{} },
		"absent":     func(r *model.RuntimeObservation) { r.Provenance = nil },
		"generation": func(r *model.RuntimeObservation) { r.Provenance.Producer.Generation = 0 },
		"policy":     func(r *model.RuntimeObservation) { r.Provenance.TunnelArtifact.RoutingPolicySHA256 = "invalid" },
		"future": func(r *model.RuntimeObservation) {
			r.Provenance.TunnelArtifact.SourceStateVersion.Generation = version.Generation + 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			saved := rows[2]
			defer func() { rows[2] = saved }()
			rows[2].Provenance = cloneRuntimeEvidenceProvenance(saved.Provenance)
			corrupt(&rows[2])
			if err := validateRuntimeEvidenceState(&state, version); err == nil || !strings.Contains(err.Error(), "[2]") {
				t.Fatalf("missing rejection of last row: %v", err)
			}
		})
	}
}

func TestObservationWindowAndDeltaPreserveExactPolicyAndProducer(t *testing.T) {
	_, _, _, owner, now := runtimeObservationPageFixture(t)
	prev := runtimeObservationPageRecords(owner, now, 5)
	for i := range prev {
		prev[i].ID = "same"
		prev[i].Host = ""
		prev[i].Provenance = cloneRuntimeEvidenceProvenance(prev[0].Provenance)
	}
	prev[1].Provenance.TunnelArtifact.RoutingPolicySHA256 = "sha256:" + strings.Repeat("1", 64)
	prev[2].Provenance.TunnelSession.Generation++
	prev[3].Provenance.Producer.Generation++
	prev[4].Provenance = nil
	// Revisit the original producer after other owners, scoped and legacy.
	extra := prev[0]
	extra.ID = "tail"
	prev = append(prev, extra)
	next := cloneRuntimeObservations(prev)
	next[1].DownloadBytes++
	plan, err := planSQLiteRuntimeObservationDelta(prev, next)
	if err != nil || len(plan.update) != 1 || plan.update[0] != 1 || plan.appendFrom != len(next) || len(plan.remove) != 0 {
		t.Fatalf("different producers coalesced: %+v %v", plan, err)
	}
	if _, err := planSQLiteRuntimeObservationDelta(prev, append(next, prev[0])); err == nil {
		t.Fatal("repeated producer accepted")
	}
	if _, err := planSQLiteRuntimeObservationDelta(append(prev, prev[0]), next); err == nil {
		t.Fatal("repeated predecessor accepted")
	}
	if _, err := planSQLiteRuntimeObservationDelta(prev, append([]model.RuntimeObservation{extra}, next...)); err == nil {
		t.Fatal("duplicate in reordered suffix accepted")
	}
	live := map[string]processRuntimeObservation{}
	for _, i := range []int{0, 1, 2, 3} {
		r := next[i]
		r.ObservedAt += 10
		r.Chain = nil
		r.Host = "live.example"
		live[runtimeEvidenceIdentityKey(r.Provenance, r.ID)] = processRuntimeObservation{observation: r}
	}
	got, n := captureRuntimeObservationWindow(prev, live, "debug", 3, now.Unix())
	if n != len(prev) || len(got) != 3 {
		t.Fatalf("wrong window: %d of %d", len(got), n)
	}
	for i := range got {
		want := prev[1+i]
		if got[i].Host != "live.example" || len(got[i].Chain) != 2 || got[i].Chain[1] != want.Chain[1] || *got[i].Provenance != *want.Provenance {
			t.Fatalf("wrong matching predecessor for %d", i)
		}
	}
	got[0].Chain[0] = "changed"
	got[0].Provenance.Producer.Generation++
	if prev[1].Chain[0] == "changed" || prev[1].Provenance.Producer.Generation != 1 || next[1].Provenance.Producer.Generation != 1 {
		t.Fatal("live projection aliased source")
	}
}

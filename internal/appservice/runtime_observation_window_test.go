package appservice

import (
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

// Observation IDs are local to a producer and timestamps have second
// precision. A reconnect can therefore yield equal time and ID across
// owners. The last page must not oscillate with Go map iteration order.
func TestLiveWindowSameSecondAcrossSessions(t *testing.T) {
	live := make(map[string]processRuntimeObservation)
	var history []model.RuntimeObservation
	for i := range 4 {
		p := &model.RuntimeEvidenceProvenance{ProfileID: "test"}
		p.TunnelSession.UpdatedUnixMS = int64(100 + i/2)
		p.Producer.Generation = uint64(i + 1)
		row := model.RuntimeObservation{ID: "same", CreatedAt: 10, ObservedAt: 11, Provenance: p, State: "active"}
		live[runtimeEvidenceIdentityKey(p, row.ID)] = processRuntimeObservation{observation: row, seenAt: 11}
		row.Chain = []string{fmt.Sprint(i)}
		history = append(history, row)
	}
	for range 64 {
		rows, total := captureRuntimeObservationWindow(history, live, "debug", 1, 12)
		if total != 4 || len(rows) != 1 || rows[0].Provenance.Producer.Generation != 4 ||
			len(rows[0].Chain) != 1 || rows[0].Chain[0] != "3" {
			t.Fatalf("unstable owner or mismatched history at page boundary: %d of %d, chain %v", len(rows), total, rows[0].Chain)
		}
		rows[0].Chain[0] = "external"
		rows[0].Provenance.Producer.Generation = 99
	}
}

func BenchmarkRuntimeWindowReview(b *testing.B) {
	p := &model.RuntimeEvidenceProvenance{ProfileID: "fixture"}
	p.Producer.Generation = 1
	history := make([]model.RuntimeObservation, 1000)
	live := make(map[string]processRuntimeObservation, 256)
	for i := range history {
		row := model.RuntimeObservation{ID: fmt.Sprintf("conn-%d", i), Provenance: p, State: "closed", Network: "tcp", CreatedAt: 1,
			ObservedAt: 10, Chain: []string{"proxy", "review"}, DownloadBytes: int64(i)}
		history[i] = row
		if i < 256 {
			row.ObservedAt = 20
			row.DownloadBytes += 100
			live[runtimeEvidenceIdentityKey(p, row.ID)] = processRuntimeObservation{observation: row, seenAt: 20}
		}
	}
	for _, n := range []int{10, 100, 0} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				rows, total := captureRuntimeObservationWindow(history, live, "debug", n, 20)
				if total != len(history) || len(rows) != n && (n > 0 || len(rows) != total) {
					b.Fatalf("wrong projection %d of %d", len(rows), total)
				}
			}
		})
	}
}

func BenchmarkRuntimeConnectionReportReview(b *testing.B) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		b.Fatal(err)
	}
	for _, n := range []int{32, 256} {
		for _, repeat := range []bool{false, true} {
			b.Run(fmt.Sprintf("rows=%d/same=%t", n, repeat), func(b *testing.B) {
				svc := New()
				defer svc.Close()
				profile, err := svc.SaveProfile(b.Context(), model.ImportProfileRequest{SourceName: "fixture.yaml", Content: string(content)})
				if err != nil {
					b.Fatal(err)
				}
				req := model.ReportRuntimeObservationRequest{ProfileID: profile.ID, ReceiptOnly: true}
				for i := range n {
					req.Observations = append(req.Observations, model.RuntimeObservation{ID: fmt.Sprintf("conn-%d", i), State: "active",
						Host: "service.example", Network: "tcp", CreatedAt: 1, ObservedAt: 2, Chain: []string{"proxy", "review"}})
				}
				req = withRuntimeObservationReportProvenanceForTest(svc, req)
				if _, err = svc.ReportRuntimeObservationsWithEvidence(b.Context(), req); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					if !repeat {
						for i := range req.Observations {
							req.Observations[i].DownloadBytes++
						}
					}
					r, err := svc.ReportRuntimeObservationsWithEvidence(b.Context(), req)
					if err != nil || repeat && r.DuplicateCount != n || !repeat && r.AcceptedCount != n {
						b.Fatalf("unexpected report %v %v", r, err)
					}
				}
			})
		}
	}
}

// Reflection is the oracle only in this test. Recurse into nested values so
// a future telemetry field cannot silently disappear from the SQLite delta.
func TestRuntimeObservationEqualityCoversAllFields(t *testing.T) {
	a := model.RuntimeObservation{Provenance: &model.RuntimeEvidenceProvenance{}, Chain: []string{"one", "two"},
		Transfer: &model.RuntimeTransferObservation{Windows: []model.RuntimeTransferWindow{{Sequence: 1}}}}
	b := cloneRuntimeObservations([]model.RuntimeObservation{a})[0]
	check := func(name string) {
		t.Helper()
		want := reflect.DeepEqual(a, b)
		if sameRuntimeObservation(&a, &b) != want || sameRuntimeObservation(&b, &a) != want {
			t.Fatalf("observation equality differs for %s", name)
		}
	}
	check("detached copy")
	var change func(reflect.Value, string)
	change = func(v reflect.Value, name string) {
		switch v.Kind() {
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				change(v.Field(i), name+"."+v.Type().Field(i).Name)
			}
			return
		case reflect.Pointer, reflect.Slice:
			if v.IsNil() {
				t.Fatalf("fixture must populate %s", name)
			}
			if v.Kind() == reflect.Pointer {
				change(v.Elem(), name)
			} else {
				change(v.Index(0), name)
			}
			old := reflect.ValueOf(v.Interface())
			v.SetZero()
			check(name + " absent")
			v.Set(old)
			return
		}
		old := reflect.ValueOf(v.Interface())
		switch v.Kind() {
		case reflect.Bool:
			v.SetBool(!v.Bool())
		case reflect.Int64:
			v.SetInt(v.Int() + 1)
		case reflect.Uint64, reflect.Uint32:
			v.SetUint(v.Uint() + 1)
		case reflect.String:
			v.SetString(v.String() + "-other")
		default:
			t.Fatalf("missing type for %s: %s", name, v.Type())
		}
		check(name)
		v.Set(old)
	}
	change(reflect.ValueOf(&b).Elem(), "observation")
	a.Chain = nil
	b.Chain = []string{}
	check("nil vs empty chain")
	b.Chain = nil
	a.Transfer.Windows = nil
	b.Transfer.Windows = []model.RuntimeTransferWindow{}
	check("nil vs empty windows")
}

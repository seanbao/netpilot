package controlv1

import (
	"fmt"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func runtimeConfigPreviewFixture(t testing.TB) (*Executor, *contractv1.RuntimeConfigRequest) {
	t.Helper()
	var profile strings.Builder
	profile.WriteString("proxies:\n")
	for i := range 500 {
		fmt.Fprintf(&profile, "  - {name: node-%d, type: http, server: 192.0.2.1, port: %d}\n", i, 8000+i)
	}
	profile.WriteString("rules:\n")
	for i := range 1999 {
		fmt.Fprintf(&profile, "  - DOMAIN,site-%d.example,node-%d\n", i, i%500)
	}
	profile.WriteString("  - MATCH,DIRECT\n")
	executor := &Executor{Service: appservice.New()}
	saved, err := executor.Service.SaveProfile(t.Context(), model.ImportProfileRequest{
		SourceName: "preview.yaml", Content: profile.String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return executor, &contractv1.RuntimeConfigRequest{
		ProfileId: saved.ID, ObservationLimit: 40, MetricSampleLimit: 40, ChangeHistoryLimit: 20,
	}
}

func TestRuntimeConfigPreviewMatchesFullProfileProjection(t *testing.T) {
	executor, request := runtimeConfigPreviewFixture(t)
	full, err := executor.Service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{
		ProfileID: request.ProfileId, MaxObservations: 40, MaxMetricSamples: 40, MaxChangeHistory: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Profile.Nodes) != 500 || len(full.Profile.Rules) != 2000 {
		t.Fatal("full runtime config lost the parsed profile")
	}
	want, err := runtimeConfigResponse(full)
	if err != nil {
		t.Fatal(err)
	}
	got, err := executor.executeRuntimeConfig(t.Context(), request)
	if err != nil || !proto.Equal(want, got.GetGetRuntimeConfig()) {
		t.Fatalf("OP110 projection differs from the full config: %v", err)
	}
}

func BenchmarkOP110Preview500Nodes2000Rules(b *testing.B) {
	executor, request := runtimeConfigPreviewFixture(b)
	if _, err := executor.executeRuntimeConfig(b.Context(), request); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := executor.executeRuntimeConfig(b.Context(), request); err != nil {
			b.Fatal(err)
		}
	}
}

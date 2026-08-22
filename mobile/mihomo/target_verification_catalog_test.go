package mihomo

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"github.com/seanbao/netpilot/internal/targetverify"
)

// The catalog and template below come from the real importer, Prepare issuance,
// native parser, trusted reader and Core builder. The TUN is a retained lifecycle
// fixture; actual native direct TLS is exercised separately against loopback.
func manualCatalogVerificationFixture(t *testing.T, roots *x509.CertPool) targetVerificationBegin {
	return manualCatalogVerificationFixtureWithYAML(t, roots, catalogPipelineYAML)
}

func manualCatalogVerificationFixtureWithYAML(t *testing.T, roots *x509.CertPool, yaml string) targetVerificationBegin {
	request, _, _ := manualCatalogVerificationCoreFixture(t, roots, yaml)
	return request
}

func manualCatalogVerificationCoreFixture(t *testing.T, roots *x509.CertPool, yaml string) (targetVerificationBegin, *appservice.Service, routing.RoutePlanSnapshot) {
	t.Helper()
	f, request := manualVerificationFixture(t, roots)
	catalogReadFixture(t, 0)
	oldOwner := currentRouteAuthorityOwner.Load()
	t.Cleanup(func() { currentRouteAuthorityOwner.Store(oldOwner) })
	installedRoutePlanSnapshot.Store(nil)
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	content := strings.Replace(yaml, "  - MATCH,REJECT", "  - IP-CIDR,127.0.0.0/8,DIRECT,no-resolve\n  - MATCH,REJECT", 1)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "manual-catalog.yaml", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	truth := true
	artifact, err := svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{ProfileID: profile.ID, MinimumStateVersion: config.StateVersion,
		Target: model.TunnelArtifactTargetMihomo, SmartRouting: &truth, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{
			CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
			Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack,
				DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"},
			RouteAutoDetectInterface: &truth, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := nativeconfig.Parse([]byte(artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	operations.Lock()
	noteDNSLoadedArtifact(artifact.ConfigYAML)
	operations.Unlock()
	if _, err := BindRouteAuthorityOwnerJSON(f.source.OwnerEpoch, "sha256:"+artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	reader := runtimecatalog.NewReader(runtimecatalog.NativePort{Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON,
		Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
		PersistentRepairBinding: ReadRuntimePersistentRepairBinding, PersistentRepairInspection: ReadRuntimePersistentRepairInspectionJSON})
	admitted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: f.source.OwnerEpoch,
		ExpectedArtifactSHA256: "sha256:" + artifact.ConfigHash, NowUnixMS: now}, reader)
	if err != nil {
		t.Fatal(err)
	}
	issued, err := svc.BuildRuntimeCatalogRoutePlans(context.Background(), appservice.RuntimeCatalogPlanRequest{ProfileID: profile.ID,
		ExpectedStateVersion: admitted.SourceStateVersion, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, NowUnixMS: now,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 1, Revision: 2, Transport: "wifi", IPv4Available: true, DNSEpoch: 3, RouteEpoch: 2}})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := issued.BaselineSnapshot
	if !snapshot.DefaultEntryAbsent || snapshot.CatalogExecution == nil || len(snapshot.CatalogExecution.Templates) != 2 {
		t.Fatal("manual fixture did not install catalog-only authority")
	}
	payload, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(payload), f.source.OwnerEpoch); err != nil {
		t.Fatal(err)
	}
	f.source.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
	f.source.AndroidNetworkGeneration, f.source.NetworkGeneration, f.source.DNSEpoch = snapshot.AndroidNetworkGeneration, snapshot.NetworkGeneration, snapshot.DNSEpoch
	f.source = installMobileDNSSource(t, f.source)
	request.ProfileID = profile.ID
	request.Ticket.Source = f.source
	request.Ticket.RouteSnapshotSHA256, request.Ticket.RouteSnapshotGeneration = snapshot.ContentSHA256, snapshot.Generation
	request.DeadlineUnixMS = time.Now().Add(3 * time.Second).UnixMilli()
	return request, svc, snapshot
}

func TestManualCatalogAuthorizesActualConcreteTemplateAndPreservesBoundaries(t *testing.T) {
	manualCatalogVerificationFixture(t, nil)
	installed := installedRoutePlanSnapshot.Load()
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	matched, err := tunnel.MatchManualTarget(context.Background(), &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: target.Value, DstPort: target.Port}, nil)
	if err != nil {
		t.Fatal(err)
	}
	resolution := matched.Resolution
	authority, ok := authorizeManualTargetCandidates(installed, resolution, target, []string{"AUTO"})
	if !ok || authority.PlanIdentitySHA256 != installed.catalog.templates["AUTO"].IdentitySHA256 || authority.TargetEpoch != 0 || authority.ConstraintClass != routing.RuleConstraintAdaptive {
		t.Fatalf("concrete rule did not use its issued cold authority: %+v %v", authority, ok)
	}
	for name, change := range map[string]func(*tunnel.RouteResolution){
		"foreign-index":    func(r *tunnel.RouteResolution) { r.RuleIndex = 99 },
		"foreign-original": func(r *tunnel.RouteResolution) { r.OriginalAdapter = "DIRECT" },
		"foreign-source":   func(r *tunnel.RouteResolution) { r.AuthoritySource.NativeEpoch += 2 },
		"selected-reject":  func(r *tunnel.RouteResolution) { r.MatchedAdapterDisposition = "reject" },
	} {
		t.Run(name, func(t *testing.T) {
			altered := resolution
			change(&altered)
			if _, ok := authorizeManualTargetCandidates(installed, altered, target, []string{altered.OriginalAdapter}); ok {
				t.Fatal("foreign actual rule acquired template authority")
			}
		})
	}
	if _, ok := authorizeManualTargetCandidates(installed, resolution, target, []string{"outside-policy"}); ok {
		t.Fatal("diagnostic expanded issued candidates")
	}
	for name, change := range map[string]func(*tunnel.RouteResolution){
		"private-current": func(r *tunnel.RouteResolution) { r.DestinationIP = "192.168.1.1" },
		"fake-original-private-current": func(r *tunnel.RouteResolution) {
			r.OriginalDestinationIP, r.DestinationIsFakeIP, r.DestinationIP = "198.18.0.1", true, "10.0.0.1"
		},
		"private-original": func(r *tunnel.RouteResolution) { r.OriginalDestinationIP = "192.168.1.1" },
		"local-host":       func(r *tunnel.RouteResolution) { r.Host = "printer.local." },
		"localhost":        func(r *tunnel.RouteResolution) { r.Host = "localhost" },
	} {
		t.Run(name, func(t *testing.T) {
			local := resolution
			change(&local)
			if _, ok := authorizeManualTargetCandidates(installed, local, target, []string{"DIRECT"}); ok {
				t.Fatal("local target explored an alternative")
			}
			if _, ok := authorizeManualTargetCandidates(installed, local, target, []string{"AUTO"}); !ok {
				t.Fatal("local target lost its actual original outlet")
			}
		})
	}
	end := ruleauthority.Begin(ruleauthority.Rules)
	end()
	if _, ok := authorizeManualTargetCandidates(installed, resolution, target, []string{"AUTO"}); ok {
		t.Fatal("provider publication retained old manual authority")
	}
}

func TestManualCatalogRealNativeTLSAndHTTPUsesConcreteAuthorityWithoutLearning(t *testing.T) {
	body := "catalog-only direct verification body\n"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, body) }))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	request := manualCatalogVerificationFixture(t, roots)
	request.Target.Port = netip.MustParseAddrPort(server.Listener.Addr().String()).Port()
	sum := sha256.Sum256([]byte(body))
	request.HTTP = &targetverify.HTTPContract{Path: "/", StatusCode: 200, BodySHA256: hex.EncodeToString(sum[:]), BodyLimit: 1024}
	before, err := RouteAttemptObservationStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if admitted := beginManualVerification(t, request); admitted.Disposition != "running" {
		t.Fatalf("catalog verification rejected before execution: %+v", admitted)
	}
	result := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	installed := installedRoutePlanSnapshot.Load()
	if result.Disposition != "completed" || result.ConstraintClass != string(routing.RuleConstraintAdaptive) || result.OriginalAdapter != "DIRECT" ||
		result.PlanIdentitySHA256 != installed.catalog.templates["DIRECT"].IdentitySHA256 || result.TargetEpoch != 0 || len(result.Results) != 1 {
		t.Fatalf("catalog verification did not retain actual concrete authority: %+v", result)
	}
	proof := result.Results[0]
	if !proof.ContextValid || !proof.BodyComplete || proof.BodySHA256 != request.HTTP.BodySHA256 || proof.BodyBytes != int64(len(body)) ||
		len(proof.CertificateSHA256) != 64 || len(proof.ActualChain) == 0 || len(proof.Layers) != 3 || proof.Layers[2].Outcome != "verified" {
		t.Fatalf("native TLS and complete body evidence missing: %+v", proof)
	}
	if after, _ := RouteAttemptObservationStatusJSON(); after != before {
		t.Fatal("manual catalog verification fed automatic learning")
	}
	end := ruleauthority.Begin(ruleauthority.Rules)
	end()
	request.Ticket.VerificationID = "verify:after-publication"
	if stale := beginManualVerification(t, request); stale.Disposition != "rejected" || stale.ReasonCode != "source_revoked" {
		t.Fatalf("obsolete catalog admitted a new verification: %+v", stale)
	}
}

func TestManualCatalogProviderPublicationCancelsNativeTLSBody(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		close(entered)
		<-release
	}))
	defer server.Close()
	defer close(release)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	request := manualCatalogVerificationFixture(t, roots)
	request.Target.Port = netip.MustParseAddrPort(server.Listener.Addr().String()).Port()
	sum := sha256.Sum256([]byte("unreleased body"))
	request.HTTP = &targetverify.HTTPContract{Path: "/", StatusCode: 200, BodySHA256: hex.EncodeToString(sum[:]), BodyLimit: 1024}
	if admitted := beginManualVerification(t, request); admitted.Disposition != "running" {
		t.Fatalf("catalog verification was not admitted: %+v", admitted)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("native verified TLS did not reach the HTTP server")
	}
	end := ruleauthority.Begin(ruleauthority.Rules)
	end()
	result := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if result.Disposition != "cancelled" || result.ReasonCode != "context_changed" || result.NativeCallsPending {
		t.Fatalf("provider publication did not cancel old catalog work: %+v", result)
	}
	for _, proof := range result.Results {
		if proof.ContextValid || proof.BodyComplete {
			t.Fatal("revoked body became successful current evidence")
		}
	}
}

func TestManualCatalogActualTunReplacementRevokesSameOwnerBeforeAdmission(t *testing.T) {
	request := manualCatalogVerificationFixture(t, nil)
	state.mu.Lock()
	previous := state.tun
	state.tun = &catalogReadTestTun{}
	state.mu.Unlock()
	t.Cleanup(func() { state.mu.Lock(); state.tun = previous; state.mu.Unlock() })
	if result := beginManualVerification(t, request); result.Disposition != "rejected" || result.ReasonCode != "source_revoked" {
		t.Fatalf("same owner label masked actual TUN replacement: %+v", result)
	}
}

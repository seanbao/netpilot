package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
)

// Called by the real importer -> OP141 -> native install -> Core observation
// pipeline. Only the TUN object and dial outcomes are fixture inputs. These
// checks prove source composition; they make no network reachability claim.
func testTemporaryTargetNativeAuthorityPipeline(t *testing.T, svc *appservice.Service, snapshot routing.RoutePlanSnapshot,
	report appservice.RuntimeTargetReportResult, event appservice.RuntimeTargetEvent) {
	t.Helper()
	operations.Lock()
	oldCapture, oldPublication, oldMapper := dnsCapture, dnsSystemDNSPublicationToken, resolver.DefaultHostMapper
	dnsCapture = nil
	dnsSystemDNSPublicationToken = freshDNSRuntimeToken()
	status := dnsCaptureStatusLocked()
	operations.Unlock()
	defer func() {
		operations.Lock()
		defer operations.Unlock()
		dnsCapture, dnsSystemDNSPublicationToken, resolver.DefaultHostMapper = oldCapture, oldPublication, oldMapper
		resolver.ClearDNSObservationSource()
		if oldCapture != nil {
			_ = resolver.SetDNSObservationSource(oldCapture.source)
		}
	}()
	networkID, dnsID, err := resolver.DNSObservationContextIDs(snapshot.AndroidNetworkGeneration, snapshot.NetworkGeneration, snapshot.DNSEpoch)
	if err != nil {
		t.Fatal(err)
	}
	install, _ := json.Marshal(dnsCaptureInstall{ExpectedRuntimeToken: status.RuntimeToken, ExpectedSystemDNSPublicationToken: status.SystemDNSPublicationToken,
		Source: resolver.DNSObservationSource{OwnerEpoch: event.OwnerEpoch, ArtifactSHA256: snapshot.CatalogExecution.Source.ArtifactSHA256,
			AndroidNetworkGeneration: snapshot.AndroidNetworkGeneration, NetworkGeneration: snapshot.NetworkGeneration, DNSEpoch: snapshot.DNSEpoch,
			NetworkContextID: networkID, DNSContextID: dnsID}})
	if _, err := InstallDNSCaptureContextJSON(string(install)); err != nil {
		t.Fatal(err)
	}
	reader := runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{
		Read: RuntimeTemporaryTargetRouteAuthorityJSON, Validate: ValidateRuntimeTemporaryTargetRouteAuthorityJSON,
		ReadExecution: RuntimeTemporaryTargetExecutionJSON, ValidateExecution: ValidateRuntimeTemporaryTargetExecutionJSON})
	ctx := context.Background()
	authority, err := reader.ReadRuntimeTemporaryTargetRouteAuthority(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.ValidateRuntimeTemporaryTargetRouteAuthority(ctx, authority); err != nil {
		t.Fatal(err)
	}
	lastReceipt := report.Receipts[len(report.Receipts)-1]
	req := appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: snapshot.ProfileIdentity.ID,
		ExpectedConfigurationRevision: snapshot.CatalogExecution.Source.ConfigurationRevision,
		Observation: appservice.RuntimeTemporaryTargetRouteObservationRef{ScopeIdentitySHA256: report.ScopeIdentitySHA256, ScopeEpoch: report.ScopeEpoch,
			Target: *lastReceipt.Target, TargetEpoch: lastReceipt.AcceptedTargetEpoch, AttemptID: event.AttemptID, Stage: event.Stage}}
	resolved, err := svc.ResolveRuntimeTemporaryTargetRouteContext(ctx, req, reader)
	if err != nil {
		t.Fatalf("real Core/native current-source join failed: %v", err)
	}
	if resolved.NativeAuthority != authority || resolved.MatchScope.ExactTarget == nil || *resolved.MatchScope.ExactTarget != *lastReceipt.Target ||
		resolved.MatchScope.DomainAndVerifiedAddresses != nil || resolved.Rule.RuleIndex != event.RuleIndex || len(resolved.AllowedCandidates) == 0 {
		t.Fatalf("context changed target or invented verification: %+v", resolved)
	}
	testTemporaryTargetNativeExecutionFences(t, resolved, snapshot)
	testPersistentTargetNativeExecution(t, resolved, snapshot)
	before := installedRoutePlanSnapshot.Load()
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("8.8.8.0/24"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	operations.Lock()
	resolver.DefaultHostMapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	operations.Unlock()
	if !resolver.IsFakeIP(netip.MustParseAddr("8.8.8.9")) {
		t.Fatal("fixture must use the real configured custom synthetic pool")
	}
	for _, address := range []string{"8.8.8.9", "::ffff:8.8.8.9", "", "not-an-address"} {
		if err := reader.ValidateRuntimeTemporaryTargetRouteDestination(ctx, authority, address); err == nil {
			t.Fatalf("synthetic or invalid destination accepted: %s", address)
		}
	}
	if err := reader.ValidateRuntimeTemporaryTargetRouteDestination(ctx, authority, "183.2.172.177"); err != nil {
		t.Fatal(err)
	}
	if installedRoutePlanSnapshot.Load() != before {
		t.Fatal("authority read replaced installed routing")
	}
	t.Run("fresh-source-fences", func(t *testing.T) {
		for _, change := range []string{"owner", "snapshot", "dns_capture", "dns_publication", "runtime_token"} {
			t.Run(change, func(t *testing.T) {
				operations.Lock()
				owner, installed, capture, publication, token := currentRouteAuthorityOwner.Load(), installedRoutePlanSnapshot.Load(), dnsCapture, dnsSystemDNSPublicationToken, dnsRuntimeToken
				switch change {
				case "owner":
					currentRouteAuthorityOwner.Store(nil)
				case "snapshot":
					installedRoutePlanSnapshot.Store(nil)
				case "dns_capture":
					dnsCapture = nil
				case "dns_publication":
					// Publication replacement first revokes the prior capture;
					// a bare new token with old capture is not a real transition.
					dnsSystemDNSPublicationToken = ""
				case "runtime_token":
					dnsRuntimeToken = freshDNSRuntimeToken()
				}
				operations.Unlock()
				defer func() {
					operations.Lock()
					defer operations.Unlock()
					currentRouteAuthorityOwner.Store(owner)
					installedRoutePlanSnapshot.Store(installed)
					dnsCapture, dnsSystemDNSPublicationToken, dnsRuntimeToken = capture, publication, token
				}()
				if err := reader.ValidateRuntimeTemporaryTargetRouteAuthority(ctx, authority); err == nil {
					t.Fatal("revoked actual native source still validated")
				}
				if result, err := svc.ResolveRuntimeTemporaryTargetRouteContext(ctx, req, reader); err == nil || !reflect.DeepEqual(result, appservice.RuntimeTemporaryTargetRouteContextResult{}) {
					t.Fatal("old labels revived changed native authority")
				}
			})
		}
	})
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := reader.ReadRuntimeTemporaryTargetRouteAuthority(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	testTemporaryTargetControlPipeline(t, svc, resolved, reader)
}

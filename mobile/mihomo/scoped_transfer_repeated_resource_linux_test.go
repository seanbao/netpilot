//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// One completed real TLS resource learns facts whose original observation/DNS
// deadline is independent of the short allocation capture. A fresh legitimate
// lease may use them; neither the old lease nor a read acquires more lifetime.
func TestScopedTransferCompletedTLSFactsSurviveOriginalCaptureWithoutRenewingAuthority(t *testing.T) {
	const childKey = "NETPILOT_COMPLETED_TLS_FACTS_CHILD"
	const parentKey = "NETPILOT_COMPLETED_TLS_FACTS_PARENT_NS"
	if os.Getenv(childKey) != "1" {
		parent, err := os.Readlink("/proc/self/ns/net")
		if err != nil {
			t.Fatal(err)
		}
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip addr add 198.51.100.20/32 dev lo
ip addr add 198.51.100.53/32 dev lo
exec "$@"`, "completed-tls-facts", executable, "-test.run=^TestScopedTransferCompletedTLSFactsSurviveOriginalCaptureWithoutRenewingAuthority$", "-test.v", "-test.timeout=80s")
		cmd.Env = append(os.Environ(), childKey+"=1", parentKey+"="+parent)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("actual isolated completed TLS/capture regression: %v\n%s", err, output)
		}
		t.Logf("%s", output)
		return
	}
	current, err := os.Readlink("/proc/self/ns/net")
	if err != nil || current == os.Getenv(parentKey) || os.Getenv(parentKey) == "" {
		t.Fatal("independent closed namespace required", err)
	}
	l := newScopedRepeatedResourceLab(t, "proxy_to_direct")
	l.authorize(t, "proxy_to_direct")
	old := installedScopedEnhancements.Load().sessions[0]
	oldBinding := old.lease.Binding()
	l.expect(t, "download.example", "completed-before-capture", l.original, "ordinary")
	read := func() appservice.RuntimeEnhancementTargetCacheEntry {
		t.Helper()
		v, err := l.f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{
			ProfileID: l.f.profile.ID, Target: &l.query.Target.Identity, NowUnixMS: time.Now().UnixMilli()})
		if err != nil || len(v.Entries) != 1 {
			t.Fatal("actual completed target cache", err, len(v.Entries))
		}
		return v.Entries[0]
	}
	before := read()
	health := l.health(t)
	completedRecords := func(v appservice.RuntimeEnhancementTargetCacheEntry) []routing.TargetEvidenceRecord {
		var records []routing.TargetEvidenceRecord
		for _, record := range v.Evidence.Records {
			if record.Key.Level == routing.TargetEvidenceBidirectional && record.Summary.SuccessCount > 0 {
				records = append(records, record)
			}
		}
		return records
	}
	originalCompleted := completedRecords(before)
	if len(originalCompleted) != 1 || originalCompleted[0].Summary.State != routing.TargetEvidenceAvailable ||
		originalCompleted[0].Summary.ValidUntilUnixMS <= oldBinding.ValidUntilUnixMS {
		t.Fatal("authenticated completed bidirectional fact missing its independent deadline", originalCompleted)
	}
	if health.ValidUntilUnixMS <= oldBinding.ValidUntilUnixMS || len(health.Health) == 0 {
		t.Fatal("completed facts remain clamped to the original allocation lease", health, oldBinding)
	}
	if before.Transfer == nil || len(before.Transfer.Adoptions) == 0 {
		t.Fatal("real completed flow facts missing")
	}
	var originalResolution tunnel.RouteResolution
	for _, trace := range l.traces {
		if trace["kind"] == "transport_closed" && trace["actual_terminal_settled"] != true {
			t.Fatal("original TLS flow lacks durable terminal ACK")
		}
		if original, ok := trace["actual_original_admission"].(map[string]any); ok {
			originalResolution = original["resolution"].(tunnel.RouteResolution)
		}
	}
	checkOriginal := func(label string) {
		t.Helper()
		v := read()
		if v.ID != before.ID || !reflect.DeepEqual(v.Source, before.Source) || !reflect.DeepEqual(completedRecords(v), originalCompleted) ||
			v.ValidUntilUnixMS != before.ValidUntilUnixMS || !reflect.DeepEqual(v.Transfer.Adoptions, before.Transfer.Adoptions) {
			t.Fatal(label + " renewed or changed original completed facts, source, counters or deadlines")
		}
		l.mu.Lock()
		server, client := len(l.server), len(l.client)
		l.mu.Unlock()
		if server != 1 || client != 1 {
			t.Fatal(label+" performed business during a read/reissue", server, client)
		}
		l.checkPermission(t)
	}
	checkOriginal("first pure reread")
	wait := time.Until(time.UnixMilli(oldBinding.ValidUntilUnixMS).Add(20 * time.Millisecond))
	if wait <= 0 || wait > 31*time.Second {
		t.Fatal("original natural capture wait is not bounded", wait)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	<-timer.C // One real original30s cycle; no clock/TTL/header injection.
	if old.Current() || old.lease.Current() {
		t.Fatal("old expired allocation capability remained current")
	}
	if originalResolution.Network != "tcp" {
		t.Fatal("original private admitted TCP resolution missing")
	}
	if denied := old.Select(originalResolution); denied.ScopedExecution != nil ||
		denied.DiagnosticStage != "scoped_current_retired" && denied.DiagnosticStage != "scoped_current_installation_inactive" {
		t.Fatal("expired original holder permitted a new selection or failed outside its actual source gate", denied)
	}
	l.ensureSource(t)
	fresh := installedScopedEnhancements.Load().sessions[0]
	if fresh == old || !fresh.Current() || old.lease.Current() || !reflect.DeepEqual(old.lease.Binding(), oldBinding) {
		t.Fatal("new actual lease renewed/reused the old allocation capability")
	}
	checkOriginal("actual same-source capture reissue")
	after, ok := l.learner.Read(fresh.lease, l.query, time.Now().UnixMilli())
	if !ok || !reflect.DeepEqual(health.Health, after.Health) || after.ValidUntilUnixMS != health.ValidUntilUnixMS || after.ObservedAtUnixMS != health.ObservedAtUnixMS {
		t.Fatal("new current lease lost or renewed original completed health", ok, health, after)
	}
	traceStart := len(l.traces)
	l.expect(t, "download.example", "warm-after-original-capture", l.original, "ordinary")
	hot := false
	for _, trace := range l.traces[traceStart:] {
		if selection, ok := trace["selection"].(*appservice.RuntimeEnhancementTargetSelectionFacts); ok && selection != nil &&
			selection.RankBasis != string(routing.RoutePlanReasonOriginalPreferred) {
			hot = true
		}
	}
	if !hot {
		t.Fatal("new real TLS request did not use retained health in actual Rank")
	}
	if !fresh.observationNativeCurrent() {
		t.Fatal("unchanged actual source unexpectedly lost native observation")
	}
	scopedUDPActualRevoke(t, l.f, fresh.lease) // Existing public revoke helper; this test claims no UDP coverage.
	if _, ok := l.learner.Read(fresh.lease, l.query, time.Now().UnixMilli()); ok || fresh.Current() || fresh.lease.Current() {
		t.Fatal("revoke left completed facts executable")
	}
	if !fresh.observationNativeCurrent() {
		t.Fatal("grant revoke was confused with the separate native-source facet")
	}
	tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
	if fresh.observationNativeCurrent() {
		t.Fatal("actual source change retained old native chain authority")
	}
}

// This is the current exact-rule version of the original nineteen-resource
// recurring-review TLS experiment. Each child has only loopback plus local
// documentation addresses; no host routes or public endpoints are involved.
func TestScopedTransferRepeatedResourceWholeExporter(t *testing.T) {
	if direction := os.Getenv("NETPILOT_SCOPED_REPEATED_RESOURCE_CHILD"); direction != "" {
		current, err := os.Readlink("/proc/self/ns/net")
		parent := os.Getenv("NETPILOT_SCOPED_REPEATED_RESOURCE_PARENT_NS")
		if err != nil || parent == "" || current == parent {
			t.Fatal("real independent network namespace required", err)
		}
		runScopedRepeatedResourceLab(t, direction)
		return
	}
	base := os.Getenv("NETPILOT_SCOPED_REPEATED_RESOURCE_DIR")
	if base != "" && (!filepath.IsAbs(base) || filepath.Clean(base) != base) {
		t.Fatal("fresh exporter directory must be clean absolute")
	}
	parent, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, direction := range []string{"proxy_to_direct", "direct_to_proxy"} {
		t.Run(direction, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip addr add 198.51.100.20/32 dev lo
ip addr add 198.51.100.53/32 dev lo
exec "$@"`, "scoped-repeated-resource", executable, "-test.run=^TestScopedTransferRepeatedResourceWholeExporter$", "-test.v", "-test.timeout=8m")
			cmd.Env = append(os.Environ(), "NETPILOT_SCOPED_REPEATED_RESOURCE_CHILD="+direction, "NETPILOT_SCOPED_REPEATED_RESOURCE_PARENT_NS="+parent)
			output, runErr := cmd.CombinedOutput()
			if base != "" {
				if err := os.WriteFile(filepath.Join(base, direction+".child.log"), output, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if runErr != nil {
				t.Fatalf("actual nineteen-resource scoped TLS experiment: %v\n%s", runErr, output)
			}
			t.Logf("%s", output)
		})
	}
}

func runScopedRepeatedResourceLab(t *testing.T, direction string) {
	l := newScopedRepeatedResourceLab(t, direction)
	t.Cleanup(func() { l.saveProof(t, "final-or-failure") })
	l.authorize(t, direction)
	finishHeld := l.openHeld(t)
	for n := 0; n < 3; n++ {
		l.expect(t, "download.example", "baseline-"+scopedRepeatedNumber(n), l.original, "ordinary")
		h := l.health(t)
		if n < 2 && h.Trial != nil {
			t.Fatal("trial issued before three real baseline streams")
		}
	}
	trial := l.health(t).Trial
	if trial == nil {
		l.export(t, "three-baselines-no-trial")
		t.Fatal("three real TLS resources did not issue finite trial")
	}
	l.trial = trial
	l.originalTrial = trial.Metadata()
	if m := l.originalTrial; m.MaxNewConnections != 3 || m.MaxConcurrentConnections != 1 || m.DialTimeoutMS != 1000 {
		t.Fatal("original finite trial budget differs", m)
	}
	l.export(t, "trial-issued")
	for n := 0; n < 3; n++ {
		l.expect(t, "download.example", "trial-"+scopedRepeatedNumber(n), l.fast, "trial_candidate")
		v := l.export(t, "trial-complete-"+scopedRepeatedNumber(n))
		if v.Trial == nil || v.Trial.IdentitySha256 != l.originalTrial.IdentitySHA256 {
			t.Fatal("actual candidate lost original trial identity", v)
		}
		if n < 2 && l.health(t).TransferComparison != nil {
			t.Fatal("partial trial cohort promoted")
		}
	}
	initial := l.export(t, "initial")
	l.initial = initial
	if initial.State != "comparison_ready" || len(initial.Paths) != 2 || initial.ComparisonIdentitySha256 == "" || l.health(t).TransferComparison == nil {
		t.Fatal("initial genuine comparative evidence missing", initial)
	}
	l.checkOriginal(t, initial, "initial")
	l.expect(t, "download.example", "first-adopted", l.fast, "ordinary")
	l.checkOther(t, "other-before-review")
	l.phase.Store(1)
	for n := 1; n <= 3; n++ {
		l.expect(t, "download.example", "first-reversal-"+scopedRepeatedNumber(n), l.fast, "ordinary")
		v := l.export(t, "first-review-"+scopedRepeatedNumber(n))
		l.checkOriginal(t, v, "first review")
		if n < 3 && v.State != "comparison_ready" || n == 3 && (v.State != "preference_retired" || v.Withdrawal == nil || v.Withdrawal.ReasonCode != "rate_advantage_lost" || len(v.ReviewPaths) != 1 || v.ReviewPaths[0].SampleCount != 3 || v.ReviewPaths[0].TrialSampleCount != 0) {
			t.Fatal("fresh three-resource first review failed exact retirement boundary", n, v)
		}
	}
	l.expect(t, "download.example", "reverse-adopted", l.original, "ordinary")
	seed := l.export(t, "seeded")
	l.checkOriginal(t, seed, "seeded")
	if c := seed.ReviewContinuation; c == nil || c.Generation != 1 || c.Phase != "comparison_ready" || len(c.Latest) != 2 {
		t.Fatal("first reverse comparison did not retain real sealed cohorts", seed)
	}
	l.checkOther(t, "other-after-first")
	l.phase.Store(2)
	for n := 1; n <= 3; n++ {
		l.expect(t, "download.example", "second-reversal-"+scopedRepeatedNumber(n), l.original, "ordinary")
		v := l.export(t, "second-review-"+scopedRepeatedNumber(n))
		l.checkOriginal(t, v, "second review")
		generation := uint32(1)
		if n == 3 {
			generation = 2
		}
		c := v.ReviewContinuation
		if c == nil || c.Generation != generation || c.Phase != "comparison_ready" || len(c.Latest) != 2 || c.ValidUntilUnixMs != initial.ValidUntilUnixMs {
			t.Fatal("second real three-resource cohort continuation missing", n, v)
		}
		if n == 3 && (c.CurrentComparisonIdentitySha256 == seed.ReviewContinuation.CurrentComparisonIdentitySha256 || c.LastWithdrawalIdentitySha256 != seed.ReviewContinuation.CurrentComparisonIdentitySha256 || c.LastWithdrawalGeneration != 1) {
			t.Fatal("second review failed exact comparison supersession", c)
		}
	}
	l.expect(t, "download.example", "second-reverse-adopted", l.fast, "ordinary")
	l.checkOriginal(t, l.export(t, "adopted"), "adopted")
	l.checkOther(t, "other-after-second")
	finishHeld()
	final := l.export(t, "held-complete")
	l.checkOriginal(t, final, "held-complete")
	if final.ReviewContinuation == nil || final.ReviewContinuation.Generation != 2 {
		t.Fatal("old established stream advanced or replaced the current review")
	}
	l.assertBodies(t)
	l.saveProof(t, "passed")
}

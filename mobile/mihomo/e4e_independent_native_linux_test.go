//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
	"github.com/seanbao/netpilot/internal/routing"
)

// This experiment deliberately has independent engine arms. The older native
// transfer tests prove mechanisms; their internal before/after phases are not
// independent YAML or Mihomo fallback controls. Neither experiment uses a TUN.
func TestE4EDefaultPolicyImport(t *testing.T) {
	lab := &measuredTransferLab{svc: appservice.New()}
	defer lab.svc.Close()
	bundle, outcome, request := e4ePrepareBuiltin(t, lab, e4eOriginalYAML)
	if outcome.Operation != appservice.CoreMutationSaveProfile || !outcome.Terminal || outcome.Replayed || outcome.DurabilityUncertain {
		t.Fatalf("initial policy was not atomically imported: %+v", outcome)
	}
	if request.ProfileID != nil || request.ExpectedProfileContentSHA256 != nil || len(request.RoutingPolicyReconcile) != 0 || request.UnstagedContent != "" {
		t.Fatal("default experiment must use a staged new-Profile import")
	}
	catalog, err := lab.svc.ListProfiles(context.Background())
	if err != nil || len(catalog.Profiles) != 1 || catalog.Profiles[0].ID != bundle.ProfileID || catalog.Profiles[0].ContentSHA256 != request.ContentDescriptor.ContentSHA256 {
		t.Fatal("imported Profile and initial policy are not the same snapshot", err)
	}
	if lab.artifact == nil || lab.artifact.ConfigYAML == "" || bundle.BuiltIn.Version != policycatalog.CurrentBuiltInPolicyModelVersion {
		t.Fatal("current imported default did not produce an executable artifact")
	}
}

func TestE4EIndependentNativeArms(t *testing.T) {
	runE4EIndependentNativeArms(t, "")
}

func runE4EIndependentNativeArms(t *testing.T, negative string) {
	runID := e4eCurrentRunID(t)
	direction := e4eDirection(t)
	if arm := os.Getenv("NETPILOT_E4E_CHILD_ARM"); arm != "" {
		e4eRunArm(t, arm, direction, negative)
		return
	}
	contractPath := os.Getenv("NETPILOT_E4E_CONTRACT")
	if contractPath == "" {
		t.Fatal("use scripts/targetlab/run_scoped_e4e_independent.py with its frozen contract")
	}
	contract, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Direction          string                          `json:"direction"`
		Schema             int                             `json:"schema_version"`
		Seed               int64                           `json:"seed"`
		Blocks             int                             `json:"paired_blocks"`
		Arms               []string                        `json:"arms"`
		Request            int                             `json:"request_deadline_seconds"`
		Arm                int                             `json:"arm_deadline_seconds"`
		Run                int                             `json:"run_deadline_minutes"`
		Minimum            int                             `json:"minimum_valid_samples_per_arm_phase"`
		Gain               int                             `json:"minimum_warm_median_reduction_percent"`
		PolicyID           string                          `json:"default_policy_id"`
		PolicyVersion      uint32                          `json:"default_policy_version"`
		PolicyProvisioning string                          `json:"default_policy_provisioning"`
		NegativeScenarios  map[string]e4eNegativeCondition `json:"negative_scenarios"`
		MaximumDeviation   int                             `json:"maximum_matched_median_deviation_percent"`
		MaximumRegression  int                             `json:"maximum_warm_regression_percent"`
	}
	if err := json.Unmarshal(contract, &spec); err != nil {
		t.Fatal(err)
	}
	arms := []string{"raw_direct", "original_yaml", "native_fallback", "default_netpilot", "native_direct"}
	seedValue := int64(20260921)
	if direction == "direct_to_proxy" {
		arms = append(arms, "native_proxy")
		seedValue = 20260922
		if spec.Direction != direction {
			t.Fatal("reverse experiment requires its separate frozen contract")
		}
	} else if spec.Direction != "" {
		t.Fatal("forward experiment requires its original frozen contract")
	}
	schema, gain := 2, 25
	if negative != "" {
		if direction != "proxy_to_direct" || !reflect.DeepEqual(spec.NegativeScenarios, e4eNegativeConditions) || spec.MaximumDeviation != 10 || spec.MaximumRegression != 10 {
			t.Fatal("unexpected negative experiment conditions")
		}
		schema, gain, seedValue = 3, 0, 20260927
	}
	if spec.Schema != schema || spec.Seed != seedValue || spec.Blocks != 20 || spec.Request != 24 || spec.Arm != 95 || spec.Run != 50 || spec.Minimum != 20 || spec.Gain != gain || !reflect.DeepEqual(spec.Arms, arms) {
		t.Fatal("unexpected frozen experiment contract")
	}
	if spec.PolicyID != "smart-balanced-v1" || spec.PolicyVersion != policycatalog.CurrentBuiltInPolicyModelVersion || spec.PolicyProvisioning != "staged_profile_import_initial_policy" {
		t.Fatal("experiment contract must freeze the current default policy and production import path")
	}
	mode := os.Getenv("NETPILOT_E4E_MODE")
	blocks := spec.Blocks
	if mode == "smoke" {
		blocks = 1
	} else if mode != "full" {
		t.Fatal("mode must be full or explicitly non-accepting smoke")
	}
	output := os.Getenv("NETPILOT_E4E_OUTPUT")
	if output == "" || !filepath.IsAbs(output) {
		t.Fatal("require absolute, fresh output directory")
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		t.Fatal(err)
	}
	e4eWriteNew(t, filepath.Join(output, "frozen-contract.json"), contract)
	seed := rand.New(rand.NewSource(spec.Seed))
	order := make([][]string, blocks)
	for i := range order {
		order[i] = append([]string(nil), arms...)
		seed.Shuffle(len(arms), func(a, b int) { order[i][a], order[i][b] = order[i][b], order[i][a] })
	}
	manifest := map[string]any{"run_id": runID, "actual_parent_pid": os.Getpid(), "scope": "L2 Linux namespaces/native sockets; no Android TUN", "mode": mode, "direction": direction, "contract_sha256": e4eSHA(contract), "seed": spec.Seed, "order": order, "planned_samples_per_arm_phase": blocks, "minimum_for_first_batch_acceptance": spec.Minimum, "started_at": time.Now().UTC()}
	manifest["negative_scenario"] = negative
	e4eWriteJSON(t, filepath.Join(output, "manifest.json"), manifest)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	executableBytes, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	buildInfo, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("compiled dependency identity unavailable")
	}
	e4eWriteJSON(t, filepath.Join(output, "binary-identity.json"), map[string]any{"test_binary_sha256": e4eSHA(executableBytes), "build_info": buildInfo})
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(spec.Run)*time.Minute)
	defer cancel()
	all := make([]e4eArmResult, 0, blocks*len(arms))
	summary := map[string]any{"run_id": runID, "mode": mode, "direction": direction, "scope": manifest["scope"], "contract_sha256": e4eSHA(contract), "first_batch_accepted": false, "full_e4e_accepted": false, "android_accepted": false}
	summary["negative_scenario"] = negative
	t.Cleanup(func() {
		summary["completed_arms"] = len(all)
		summary["results"] = all
		summary["test_failed"] = t.Failed()
		e4eWriteJSON(t, filepath.Join(output, "summary.json"), summary)
	})
	for block, sequence := range order {
		paired := map[string]e4eArmResult{}
		for _, arm := range sequence {
			name := fmt.Sprintf("block-%02d-%s", block+1, arm)
			armDir := filepath.Join(output, name)
			if err := os.Mkdir(armDir, 0755); err != nil {
				t.Fatal(err)
			}
			childCtx, childCancel := context.WithTimeout(ctx, time.Duration(spec.Arm)*time.Second)
			testName := "TestE4EIndependentNativeArms"
			if negative != "" {
				testName = "TestE4EIndependentNegativeNativeArms"
			}
			cmd := exec.CommandContext(childCtx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip addr add 198.51.100.11/32 dev lo
ip addr add 198.51.100.20/32 dev lo
ip addr add 198.51.100.21/32 dev lo
ip addr add 198.51.100.53/32 dev lo
exec "$@"`, "netpilot-e4e-independent", executable, "-test.run=^"+testName+"$", "-test.v")
			cmd.Env = append(os.Environ(), "NETPILOT_E4E_CHILD_ARM="+arm, "NETPILOT_E4E_CHILD_BLOCK="+strconv.Itoa(block+1), "NETPILOT_E4E_CHILD_OUTPUT="+armDir)
			t.Logf("BEGIN %s", name)
			childStartedUnixNS := time.Now().UnixNano()
			log, runErr := cmd.CombinedOutput()
			childFinishedUnixNS := time.Now().UnixNano()
			childCancel()
			e4eWriteNew(t, filepath.Join(armDir, "child.log"), log)
			childPID, childExit := 0, -1
			if cmd.ProcessState != nil {
				childPID, childExit = cmd.ProcessState.Pid(), cmd.ProcessState.ExitCode()
			}
			e4eWriteJSON(t, filepath.Join(armDir, "child-process.json"), map[string]any{"run_id": runID, "actual_pid": childPID, "exit_code": childExit,
				"argv": cmd.Args, "started_unix_ns": childStartedUnixNS, "finished_unix_ns": childFinishedUnixNS})
			if runErr != nil {
				summary["failed_arm"] = name
				summary["failure"] = runErr.Error()
				t.Fatalf("%s: %v\n%s", name, runErr, log)
			}
			raw, err := os.ReadFile(filepath.Join(armDir, "result.json"))
			if err != nil {
				t.Fatal(err)
			}
			result, err := e4eDecodeArmResult(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Passed || result.Arm != arm || result.Block != block+1 || result.Direction != direction || result.NegativeScenario != negative {
				t.Fatal("invalid child result", name)
			}
			all = append(all, result)
			paired[arm] = result
			t.Logf("END %s cold=%dms warm=%dms complete_resources=%d", name, result.Cold.ElapsedMS, result.Warm.ElapsedMS, len(result.Clients))
		}
		// An independent reference validates the controlled path separation for this
		// block, without touching any measured arm's namespace or Core learning.
		fastReference, slowReference := "raw_direct", "original_yaml"
		if direction == "direct_to_proxy" {
			fastReference, slowReference = "native_proxy", "raw_direct"
		}
		if negative == "" && paired[fastReference].Cold.ElapsedMS*100 >= paired[slowReference].Cold.ElapsedMS*75 {
			summary["failed_calibration_block"] = block + 1
			t.Fatal("independent full-resource path calibration did not meet the frozen separation")
		}
	}
	medians := map[string]map[string]float64{}
	for _, arm := range arms {
		var cold, warm []int64
		for _, r := range all {
			if r.Arm == arm {
				cold = append(cold, r.Cold.ElapsedMS)
				warm = append(warm, r.Warm.ElapsedMS)
			}
		}
		if len(cold) != blocks || len(warm) != blocks {
			t.Fatal("missing planned sample")
		}
		medians[arm] = map[string]float64{"cold_ms": e4eMedian(cold), "warm_ms": e4eMedian(warm)}
	}
	if negative != "" {
		e4eCheckNegativeMedians(t, medians, spec.MaximumDeviation, spec.MaximumRegression)
		summary["medians"] = medians
		summary["negative_batch_accepted"] = mode == "full" && blocks >= spec.Minimum
		summary["limits"] = "Controlled negative condition only; no Android TUN/public/complete E4e acceptance. All resources, learning cost, source/client pacing, trials, original held streams and proxy-only controls remain reported."
		return
	}
	gains := map[string]float64{}
	for _, arm := range []string{"original_yaml", "native_fallback"} {
		before := medians[arm]["warm_ms"]
		after := medians["default_netpilot"]["warm_ms"]
		gain := 100 * (before - after) / before
		gains[arm] = gain
		if gain < float64(spec.Gain) {
			t.Fatalf("default warm gain against independent %s %.2f%% below frozen %d%%", arm, gain, spec.Gain)
		}
	}
	summary["medians"] = medians
	summary["warm_reduction_percent_against_independent_controls"] = gains
	summary["first_batch_accepted"] = mode == "full" && blocks >= spec.Minimum
	summary["limits"] = "First controlled forward-direction L2 batch only. Native net.Pipe and raw socket, not Android VPN on/off. Remaining E4e negative/reverse/protocol/network matrix and complete G1/J6b remain."
	if direction == "direct_to_proxy" {
		summary["limits"] = "Controlled reverse-direction L2 batch only. Native net.Pipe and raw socket, not Android VPN on/off. Remaining E4e negative/protocol/network matrix and complete G1/J6b remain."
	}
}

func e4eDirection(t *testing.T) string {
	t.Helper()
	direction := os.Getenv("NETPILOT_E4E_DIRECTION")
	if direction == "" {
		return "proxy_to_direct"
	}
	if direction != "proxy_to_direct" && direction != "direct_to_proxy" {
		t.Fatal("unsupported experiment direction")
	}
	return direction
}

func e4eDecodeArmResult(raw []byte) (e4eArmResult, error) {
	var result e4eArmResult
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return result, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return result, fmt.Errorf("child arm result has trailing JSON or invalid bytes")
	}
	return result, nil
}

func TestE4EArmResultPreservesOriginalOpaqueNanosecondFacts(t *testing.T) {
	const nanos = "1791218250336060209"
	raw := []byte(`{"arm":"default_netpilot","current_scoped_authority":{"private_native_core_outcomes":[{"started_unix_ns":` + nanos + `,"actual_original_admission":{"started_unix_ns":` + nanos + `}}]}}`)
	result, err := e4eDecodeArmResult(raw)
	if err != nil || result.Scoped == nil || len(result.Scoped.PrivateNativeCoreOutcomes) != 1 {
		t.Fatal("original child result did not decode", err)
	}
	value, ok := result.Scoped.PrivateNativeCoreOutcomes[0]["started_unix_ns"].(json.Number)
	if !ok || value.String() != nanos {
		t.Fatal("parent rounded an original opaque nanosecond fact", value)
	}
	encoded, err := json.Marshal(result)
	if err != nil || bytes.Count(encoded, []byte(nanos)) != 2 {
		t.Fatal("parent summary changed original nested child facts", err, string(encoded))
	}
	for _, invalid := range [][]byte{append(append([]byte(nil), raw...), []byte(` {"extra":true}`)...), []byte(`{"arm":`)} {
		if _, err := e4eDecodeArmResult(invalid); err == nil {
			t.Fatal("parent ignored trailing or malformed child evidence")
		}
	}
}

type e4eCost struct {
	UserUS                int64  `json:"user_us"`
	SystemUS              int64  `json:"system_us"`
	MaxRSSKiB             int64  `json:"max_rss_kib"`
	OpenFDs               int    `json:"open_fds"`
	LoopbackReceiveBytes  uint64 `json:"loopback_receive_bytes"`
	LoopbackTransmitBytes uint64 `json:"loopback_transmit_bytes"`
}
type e4eArmResult struct {
	RunID                      string                                `json:"run_id"`
	Arm                        string                                `json:"arm"`
	Direction                  string                                `json:"direction"`
	Block                      int                                   `json:"block"`
	Passed                     bool                                  `json:"passed"`
	StartedAt                  time.Time                             `json:"started_at"`
	OriginalYAMLSHA            string                                `json:"original_yaml_sha256"`
	EngineYAMLSHA              string                                `json:"engine_yaml_sha256"`
	DefaultPolicy              *model.RoutingPolicyBundle            `json:"default_policy,omitempty"`
	DefaultPolicyImport        *appservice.CoreMutationOutcome       `json:"default_policy_import,omitempty"`
	DefaultPolicyImportRequest *model.SaveProfileMutationRequest     `json:"default_policy_import_request,omitempty"`
	FallbackHealth             map[string]uint16                     `json:"fallback_health_ms,omitempty"`
	Cold                       measuredTransferReceipt               `json:"cold"`
	Warm                       measuredTransferReceipt               `json:"warm"`
	Learning                   []measuredTransferReceipt             `json:"learning_excluding_cold,omitempty"`
	Others                     []measuredTransferReceipt             `json:"proxy_only_controls,omitempty"`
	TrialIDs                   []string                              `json:"trial_ids,omitempty"`
	TrialCandidate             *routing.BoundPathRef                 `json:"trial_candidate,omitempty"`
	Clients                    []measuredTransferReceipt             `json:"client_receipts"`
	Server                     []measuredTransferReceipt             `json:"server_receipts"`
	Events                     []appservice.RuntimeTargetEvent       `json:"native_core_events,omitempty"`
	Before                     e4eCost                               `json:"cost_before"`
	After                      e4eCost                               `json:"cost_after"`
	HeldPreserved              bool                                  `json:"held_connection_preserved"`
	ResourceCount              int                                   `json:"expected_resource_count"`
	PolicyUnchanged            bool                                  `json:"policy_unchanged"`
	NegativeScenario           string                                `json:"negative_scenario,omitempty"`
	NegativeCondition          *e4eNegativeCondition                 `json:"negative_condition,omitempty"`
	NegativeFinalPlan          *routing.RouteCatalogTargetPlan       `json:"negative_final_plan,omitempty"`
	Scoped                     *scopedE4EProof                       `json:"current_scoped_authority,omitempty"`
	BaselineGrantCatalogEmpty  bool                                  `json:"baseline_grant_catalog_empty"`
	SourceSocketReceipts       []measuredTransferSourceSocketReceipt `json:"source_socket_receipts"`
	ProxySocketReceipts        []measuredTransferProxySocketReceipt  `json:"proxy_socket_receipts"`
	ActualProcess              scopedE4EProcess                      `json:"actual_process"`
	BaselineProfilesBefore     *model.ProfileList                    `json:"baseline_profiles_before,omitempty"`
	BaselineProfilesAfter      *model.ProfileList                    `json:"baseline_profiles_after,omitempty"`
	ActualClientEvidence       []scopedE4EClientEvidence             `json:"actual_client_evidence"`
}

const e4eOriginalYAML = `mode: rule
dns:
  enable: true
  ipv6: false
  nameserver: [udp://198.51.100.53:53]
  default-nameserver: [198.51.100.53]
proxies:
  - name: test-node
    type: http
    server: 198.51.100.20
    port: 3128
proxy-groups:
  - name: AUTO
    type: select
    proxies: [test-node]
rules:
  - DOMAIN,download.example,AUTO
  - DOMAIN,proxy-only.example,AUTO
  - MATCH,REJECT
`

func e4eRunArm(t *testing.T, arm, direction, negative string) {
	block, err := strconv.Atoi(os.Getenv("NETPILOT_E4E_CHILD_BLOCK"))
	if err != nil || block < 1 || block > 20 {
		t.Fatal("invalid block")
	}
	out := os.Getenv("NETPILOT_E4E_CHILD_OUTPUT")
	if !filepath.IsAbs(out) {
		t.Fatal("absolute child output required")
	}
	originalYAML, original, fast := e4eOriginalYAML, "AUTO", "DIRECT"
	if direction == "direct_to_proxy" {
		original, fast = "DIRECT", "AUTO"
		originalYAML = strings.Replace(originalYAML, "DOMAIN,download.example,AUTO", "DOMAIN,download.example,DIRECT", 1)
	}
	result := e4eArmResult{RunID: e4eCurrentRunID(t), Arm: arm, Direction: direction, Block: block, StartedAt: time.Now().UTC(), OriginalYAMLSHA: e4eSHA([]byte(originalYAML))}
	result.ActualProcess = scopedE4EReadProcess(t)
	lab := &measuredTransferLab{releaseHeld: make(chan struct{}), receiptReady: make(chan measuredTransferReceipt, 64), sessionStartMS: time.Now().UnixMilli(), svc: appservice.New(), owner: "rm1:" + strings.Repeat("c", 32) + ":1", events: make(chan tunnel.RouteAttemptObservation, 512), network: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 3, RouteEpoch: 3}, body: bytes.Repeat([]byte("actual measured download content\n"), 32768), fastPath: fast, autoGroup: arm == "native_fallback"}
	lab.e4eEvidenceEnabled = true
	if arm != "default_netpilot" {
		result.BaselineProfilesBefore, err = lab.svc.ListProfiles(context.Background())
		if err != nil || result.BaselineProfilesBefore == nil || len(result.BaselineProfilesBefore.Profiles) != 0 {
			t.Fatal("independent native baseline did not start without Profiles/grants", err)
		}
	}
	if negative != "" {
		condition, ok := e4eNegativeConditions[negative]
		if !ok {
			t.Fatal("unknown negative scenario")
		}
		result.NegativeScenario, result.NegativeCondition = negative, &condition
		delay := time.Duration(condition.SourceChunkDelayUS) * time.Microsecond
		lab.sourceBodyDelay, lab.clientBodyDelay = &delay, time.Duration(condition.ClientChunkDelayUS)*time.Microsecond
	}
	defer lab.svc.Close()
	t.Cleanup(func() {
		lab.mu.Lock()
		result.Server = append([]measuredTransferReceipt(nil), lab.receipts...)
		result.SourceSocketReceipts = append([]measuredTransferSourceSocketReceipt(nil), lab.sourceSockets...)
		result.ProxySocketReceipts = append([]measuredTransferProxySocketReceipt(nil), lab.proxySockets...)
		lab.mu.Unlock()
		result.Clients = lab.clients
		result.Events = lab.accepted
		result.ActualClientEvidence = e4eExportClientEvidence(t, lab, out)
		result.After = e4eReadCost(t)
		result.Passed = result.Passed && !t.Failed()
		result.ActualProcess.FinishedUnixNS = time.Now().UnixNano()
		if arm != "default_netpilot" {
			catalog, err := lab.svc.ListProfiles(context.Background())
			if err != nil || len(catalog.Profiles) != 0 {
				result.Passed = false
				t.Error("independent native baseline unexpectedly acquired a Profile/grant catalog", err)
			} else {
				result.BaselineGrantCatalogEmpty = true
				result.BaselineProfilesAfter = catalog
			}
		}
		e4eWriteJSON(t, filepath.Join(out, "result.json"), result)
	})
	if len(lab.body) != 1081344 || e4eSHA(lab.body) != "a6e806e7b04f7d732128fb6ada106a98e149f92fada3c89c089b36942bc6c962" {
		t.Fatal("resource changed from frozen contract")
	}
	lab.startDNS(t)
	lab.startServers(t)
	t.Cleanup(func() { lab.heldOnce.Do(func() { close(lab.releaseHeld) }) })
	e4eWriteNew(t, filepath.Join(out, "original.yaml"), []byte(originalYAML))
	if arm == "raw_direct" {
		result.EngineYAMLSHA = "not_applicable"
		result.ResourceCount = 2
		result.Before = e4eReadCost(t)
		result.Cold = e4eRawDownload(t, lab, "cold")
		result.Warm = e4eRawDownload(t, lab, "warm")
		e4eCheckReceipts(t, lab, 2)
		e4eCheckSocketReceipts(t, lab, 2)
		result.Passed = true
		return
	}
	if arm != "original_yaml" && arm != "native_fallback" && arm != "default_netpilot" && arm != "native_direct" && !(direction == "direct_to_proxy" && arm == "native_proxy") {
		t.Fatal("unknown engine")
	}
	if arm == "default_netpilot" {
		result.ResourceCount = 10
		runScopedE4EDefaultArm(t, lab, &result, originalYAML, original, fast, out)
		return
	}
	catalogReadFixture(t, 0)
	isolateTemporaryTargetNativeFence(t)
	engineYAML := originalYAML
	fallbackGroup, fallbackMember := "AUTO", "test-node"
	if arm == "native_fallback" {
		if direction == "direct_to_proxy" {
			// Keep the unrelated proxy-only rule on its original AUTO group. A
			// distinct native fallback group models a healthy DIRECT-first rule.
			fallbackGroup, fallbackMember = "DOWNLOAD-FALLBACK", "DIRECT"
			engineYAML = strings.Replace(engineYAML, "rules:\n", "  - name: DOWNLOAD-FALLBACK\n    type: fallback\n    proxies: [DIRECT, test-node]\n    url: http://198.51.100.20:8080/health\n    interval: 0\n    lazy: false\nrules:\n", 1)
			engineYAML = strings.Replace(engineYAML, "DOMAIN,download.example,DIRECT", "DOMAIN,download.example,DOWNLOAD-FALLBACK", 1)
		} else {
			engineYAML = strings.Replace(engineYAML, "    type: select\n    proxies: [test-node]", "    type: fallback\n    proxies: [test-node, DIRECT]\n    url: http://198.51.100.20:8080/health\n    interval: 0\n    lazy: false", 1)
		}
	}
	if arm == "native_direct" {
		engineYAML = strings.Replace(engineYAML, "DOMAIN,download.example,AUTO", "DOMAIN,download.example,DIRECT", 1)
		original = "DIRECT"
	}
	if arm == "native_proxy" {
		engineYAML = strings.Replace(engineYAML, "DOMAIN,download.example,DIRECT", "DOMAIN,download.example,AUTO", 1)
		original = "AUTO"
	}
	result.EngineYAMLSHA = e4eSHA([]byte(engineYAML))
	e4eWriteNew(t, filepath.Join(out, "engine.yaml"), []byte(engineYAML))
	parsed, err := nativeconfig.Parse([]byte(engineYAML))
	if err != nil {
		t.Fatal(err)
	}
	resolver.DefaultHosts = resolver.NewHosts(parsed.Hosts)
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
	previous, previousDirect := resolver.DefaultResolver, resolver.DirectHostResolver
	resolver.DefaultResolver, resolver.DirectHostResolver = dns.Resolver, dns.Resolver
	t.Cleanup(func() {
		dns.ResetConnection()
		resolver.DefaultResolver, resolver.DirectHostResolver = previous, previousDirect
	})
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	tunnel.ClearRouteResolutionSelector()
	t.Cleanup(tunnel.ClearRouteResolutionSelector)
	if arm == "native_fallback" {
		result.FallbackHealth = e4eFallbackHealth(t, parsed.Proxies, fallbackGroup, fallbackMember)
	}
	tunnel.OnInnerLoading()
	t.Cleanup(tunnel.OnSuspend)
	result.Before = e4eReadCost(t)
	finishHeld := lab.openHeld(t, original)
	result.Cold = lab.download(t, "download.example", "cold", true)
	if result.Cold.Path != original {
		t.Fatal("cold route differs from original rule", result.Cold)
	}
	result.Others = append(result.Others, lab.download(t, "proxy-only.example", "other-cold", false))
	result.Warm = lab.download(t, "download.example", "warm", true)
	want := original
	if result.Warm.Path != want {
		t.Fatal("unexpected warm path", result.Warm)
	}
	result.Others = append(result.Others, lab.download(t, "proxy-only.example", "other-warm", false))
	for _, r := range result.Others {
		if r.Path != "AUTO" {
			t.Fatal("unrelated proxy-only target changed route")
		}
	}
	finishHeld()
	result.HeldPreserved = true
	result.ResourceCount = 5
	if arm == "native_fallback" {
		raw, err := parsed.Proxies[fallbackGroup].MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var group struct {
			Now string `json:"now"`
		}
		if json.Unmarshal(raw, &group) != nil || group.Now != fallbackMember {
			t.Fatal("healthy native fallback primary changed", string(raw))
		}
	}
	e4eCheckReceipts(t, lab, result.ResourceCount)
	e4eCheckSocketReceipts(t, lab, result.ResourceCount)
	result.Passed = true
}

func e4eCheckProxyCandidateEvent(t *testing.T, event appservice.RuntimeTargetEvent, candidate string) {
	t.Helper()
	wantChain := []string{"test-node"}
	if candidate == "AUTO" {
		wantChain = append(wantChain, "AUTO")
	}
	if event.CandidateAdapter != candidate || event.ActualAdapter != "test-node" || !reflect.DeepEqual(event.AdapterChain, wantChain) {
		t.Fatalf("Core-issued proxy and actual native adapter chain differ: %+v", event)
	}
}

func e4ePrepareBuiltin(t *testing.T, lab *measuredTransferLab, originalYAML string) (*model.RoutingPolicyBundle, *appservice.CoreMutationOutcome, *model.SaveProfileMutationRequest) {
	t.Helper()
	// Follow the production new-Profile import: initialize authority, stage the
	// exact content, and atomically save it with the current initial built-in
	// selection. Do not retrofit a preset onto a legacy/custom Profile. The
	// Flutter control_v1_client and Android connected client use this selection.
	catalog, err := lab.svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Profiles) != 0 {
		t.Fatal("default import experiment requires a fresh isolated catalog")
	}
	adoption := map[string]any{"expected_catalog_state_version": map[string]any{"generation": catalog.StateVersion.Generation, "lineage": catalog.StateVersion.Lineage}, "legacy_host_state_version": map[string]any{"generation": 1, "lineage": "h1:" + strings.Repeat("d", 32)}, "legacy_preferences_generation": 1, "legacy_smart_routing": true}
	e4eMutation(t, lab.svc, appservice.CoreMutationAdoptLegacyRoutingPolicyAuthority, adoption, nil, 1)
	content := []byte(originalYAML)
	now := time.Now()
	lease := model.ProfileContentLease{
		OpaqueToken:   "e4e-isolated-profile-content",
		Descriptor:    model.ProfileContentDescriptor{ContentSizeBytes: uint64(len(content)), ContentSHA256: "sha256:" + e4eSHA(content)},
		CreatedUnixMS: now.UnixMilli(), ExpiresUnixMS: now.Add(time.Minute).UnixMilli(),
	}
	if _, err = lab.svc.BeginProfileContent(context.Background(), lease, now); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := lab.svc.ReleaseProfileContent(context.Background(), lease, time.Now()); err != nil {
			t.Error(err)
		}
	}()
	if _, err = lab.svc.AppendProfileContent(context.Background(), lease, 0, content, lease.Descriptor.ContentSHA256, now); err != nil {
		t.Fatal(err)
	}
	if _, err = lab.svc.FinalizeProfileContent(context.Background(), lease, now); err != nil {
		t.Fatal(err)
	}
	initial, err := json.Marshal(map[string]any{"built_in": map[string]any{
		"expected_profile_content_sha256": lease.Descriptor.ContentSHA256,
		"ref":                             model.BuiltInPolicyRef{ID: "smart-balanced-v1", Version: policycatalog.CurrentBuiltInPolicyModelVersion},
	}})
	if err != nil {
		t.Fatal(err)
	}
	request := model.SaveProfileMutationRequest{SourceName: "e4e-independent.yaml", ContentDescriptor: lease.Descriptor, InitialRoutingPolicy: initial}
	imported := e4eMutation(t, lab.svc, appservice.CoreMutationSaveProfile, request, &lease, 2)
	var saved struct {
		ProfileID string `json:"profile_id"`
	}
	if err := json.Unmarshal(imported.Result, &saved); err != nil || saved.ProfileID == "" {
		t.Fatal("production import did not return a Profile identity", err)
	}
	lab.profile = saved.ProfileID
	config, err := lab.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: lab.profile})
	if err != nil {
		t.Fatal(err)
	}
	bundle := config.RoutingPolicy
	if bundle == nil || bundle.Mode != model.RoutingPolicyModeBuiltIn || bundle.BuiltIn == nil || bundle.BuiltIn.ID != "smart-balanced-v1" || bundle.BuiltIn.Version != policycatalog.CurrentBuiltInPolicyModelVersion || bundle.DynamicRulesEnabled == nil || !*bundle.DynamicRulesEnabled || bundle.PolicySHA256 == "" || bundle.Compatibility != model.RoutingPolicyCompatibilityApplicable || bundle.ResolvedProfileContentSHA256 != lease.Descriptor.ContentSHA256 {
		t.Fatalf("not actual default built-in policy: %+v", bundle)
	}
	truth := true
	lab.artifact, err = lab.svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{ProfileID: lab.profile, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, ExpectedPolicySHA256: bundle.PolicySHA256, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun, Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"}, RouteAutoDetectInterface: &truth, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil {
		t.Fatal(err)
	}
	return bundle, imported, &request
}

func e4eMutation(t *testing.T, svc *appservice.Service, op appservice.CoreMutationOperation, payload any, lease *model.ProfileContentLease, nonce int) *appservice.CoreMutationOutcome {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	// The journal hashes canonical JSON object order, not Go struct field order.
	// Preserve integer precision and let its typed canonicalizer reject any
	// unsupported/defaulted shape rather than bypassing the payload fence.
	var object any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&object); err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(object)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	created, expires := now.Add(-time.Second).UnixMilli(), now.Add(time.Minute).UnixMilli()
	hash := e4eSHA(raw)
	outcome, err := svc.ExecuteCoreMutation(context.Background(), appservice.CoreMutationExecuteRequest{LogicalID: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce), Operation: op, Payload: raw, PayloadSHA256: hash, PayloadFingerprint: "sha256:" + hash, CreatedUnixMS: created, ExpiresUnixMS: expires, ProfileContentLease: lease})
	if err != nil || outcome == nil || outcome.State != appservice.MutationStateCommitted {
		t.Fatalf("production journal %s: outcome=%+v err=%v", op, outcome, err)
	}
	return outcome
}

func e4eFallbackHealth(t *testing.T, proxies map[string]C.Proxy, groupName, member string) map[string]uint16 {
	t.Helper()
	delays := map[string]uint16{}
	for _, name := range []string{"test-node", "DIRECT"} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		delay, err := proxies[name].URLTest(ctx, groupHealthURL, nil)
		cancel()
		if err != nil || !proxies[name].AliveForTestUrl(groupHealthURL) {
			t.Fatal("native fallback health calibration failed", name, err)
		}
		delays[name] = delay
	}
	data, err := proxies[groupName].MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var group struct {
		Now  string `json:"now"`
		Type string `json:"type"`
	}
	if err = json.Unmarshal(data, &group); err != nil || group.Now != member || group.Type != "Fallback" {
		t.Fatal("not real native fallback on healthy primary", string(data), err)
	}
	return delays
}

func e4eRawDownload(t *testing.T, lab *measuredTransferLab, id string) measuredTransferReceipt {
	t.Helper()
	started := time.Now()
	raw, err := net.DialTimeout("tcp4", "198.51.100.10:443", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if err = raw.SetDeadline(started.Add(24 * time.Second)); err != nil {
		t.Fatal(err)
	}
	conn := tls.Client(raw, &tls.Config{RootCAs: lab.roots, ServerName: "download.example", MinVersion: tls.VersionTLS12})
	defer conn.Close()
	if err = conn.Handshake(); err != nil {
		t.Fatal(err)
	}
	if _, err = fmt.Fprintf(conn, "GET /resource HTTP/1.1\r\nHost: download.example:443\r\nX-Lab-Request: %s\r\nConnection: close\r\n\r\n", id); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, pauses, pauseNS, err := lab.readTransferBody(io.LimitReader(response.Body, int64(len(lab.body)+1)), true)
	if err != nil || response.StatusCode != 200 || !bytes.Equal(body, lab.body) || response.ContentLength != int64(len(lab.body)) {
		t.Fatal("raw full response mismatch", err)
	}
	finished := time.Now()
	receipt := measuredTransferReceipt{ID: id, Host: "download.example", Path: response.Header.Get("X-Lab-Path"), Origin: response.Header.Get("X-Lab-Origin"), Bytes: len(body), SHA256: e4eSHA(body), ElapsedMS: finished.Sub(started).Milliseconds(), ReadPauseCount: pauses, ReadPauseNS: pauseNS}
	if receipt.Path != "DIRECT" || receipt.Origin != "198.51.100.10:443" {
		t.Fatal("raw actual path mismatch", receipt)
	}
	lab.observeE4EClientBody(id, "download.example", body, conn.ConnectionState(), conn.LocalAddr().String(), conn.RemoteAddr().String(), response.StatusCode, response.ContentLength, started, finished, started.Add(24*time.Second), err == nil)
	lab.confirmServerReceipt(t, receipt)
	return receipt
}

func e4eCheckReceipts(t *testing.T, lab *measuredTransferLab, want int) {
	t.Helper()
	lab.mu.Lock()
	server := append([]measuredTransferReceipt(nil), lab.receipts...)
	lab.mu.Unlock()
	if len(server) != want || len(lab.clients) != want {
		t.Fatalf("extra/replayed/missing business request: origin=%d client=%d expected=%d", len(server), len(lab.clients), want)
	}
	byID := map[string]measuredTransferReceipt{}
	for _, r := range server {
		if _, ok := byID[r.ID]; ok {
			t.Fatal("duplicate origin request", r.ID)
		}
		byID[r.ID] = r
	}
	seen := map[string]bool{}
	for _, r := range lab.clients {
		s, ok := byID[r.ID]
		if !ok || seen[r.ID] || s.Host != r.Host || s.Path != r.Path || s.Origin != r.Origin || s.Bytes != r.Bytes || s.SHA256 != r.SHA256 {
			t.Fatalf("client/origin join mismatch: %+v %+v", r, s)
		}
		seen[r.ID] = true
	}
}

func e4eReadCost(t *testing.T) e4eCost {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	cost := e4eCost{UserUS: usage.Utime.Sec*1000000 + usage.Utime.Usec, SystemUS: usage.Stime.Sec*1000000 + usage.Stime.Usec, MaxRSSKiB: usage.Maxrss, OpenFDs: len(entries)}
	raw, err := os.ReadFile("/proc/self/net/dev")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) == 17 && f[0] == "lo:" {
			var e1, e2 error
			cost.LoopbackReceiveBytes, e1 = strconv.ParseUint(f[1], 10, 64)
			cost.LoopbackTransmitBytes, e2 = strconv.ParseUint(f[9], 10, 64)
			if e1 != nil || e2 != nil {
				t.Fatal("network counters invalid")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("isolated loopback counters absent")
	}
	return cost
}
func e4eSHA(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func e4eMedian(v []int64) float64 {
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	if len(v)%2 == 1 {
		return float64(v[len(v)/2])
	}
	return float64(v[len(v)/2-1]+v[len(v)/2]) / 2
}
func e4eWriteNew(t *testing.T, path string, b []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.Write(b)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatal(writeErr, closeErr)
	}
}
func e4eWriteJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	e4eWriteNew(t, path, append(b, '\n'))
}

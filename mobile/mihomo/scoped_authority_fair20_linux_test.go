//go:build linux && netpilot_transfer_lab

// Controlled current-authority fair20 driver. Scheduler completion is not
// value acceptance: the independent full body/source/custody verifier is required.
package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeexec "github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/acceptance/targetlab"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

type fair20Contract struct {
	Schema    int    `json:"schema_version"`
	Seed      uint32 `json:"seed"`
	Blocks    int    `json:"paired_blocks"`
	Planned   int    `json:"planned_requests"`
	RequestMS int    `json:"request_deadline_ms"`
	ArmMS     int    `json:"arm_deadline_ms"`
	RunMS     int    `json:"full_run_deadline_ms"`
	CleanupMS int    `json:"cleanup_deadline_ms"`
}
type fair20Cell struct {
	Scenario  string `json:"scenario"`
	Block     int    `json:"block"`
	Arm       string `json:"arm"`
	Phase     string `json:"phase"`
	Ordinal   int    `json:"ordinal"`
	Target    string `json:"target"`
	RequestID string `json:"request_id"`
}
type fair20Pair struct {
	GlobalRun        string                    `json:"global_run_id"`
	Scenario         string                    `json:"scenario"`
	Block            int                       `json:"block"`
	ContractSHA      string                    `json:"contract_sha256"`
	ExtensionSHA     string                    `json:"extension_sha256"`
	Plan             *targetlab.StablePairPlan `json:"stable_fixture_plan"`
	KeyPath          string                    `json:"private_key_path"`
	ExpectedManifest targetlab.Manifest        `json:"expected_manifest"`
	ManifestSHA      string                    `json:"actual_manifest_sha256"`
	OriginalYAML     string                    `json:"original_yaml"` // Public CA only, never private key.
	OriginalYAMLSHA  string                    `json:"original_yaml_sha256"`
	ArmOrder         []string                  `json:"arm_order"`
	Requests         map[string][]fair20Cell   `json:"requests"`
}
type fair20Row struct {
	Cell                 fair20Cell                       `json:"cell"`
	ManifestSHA          string                           `json:"actual_manifest_sha256"`
	TargetIdentity       *pb.RuntimeTargetIdentity        `json:"actual_target_identity"`
	TargetURL            string                           `json:"actual_target_url"`
	CalibrationValid     bool                             `json:"calibration_valid"`
	Started              bool                             `json:"started"`
	Complete             bool                             `json:"complete"`
	Failure              string                           `json:"failure"`
	ElapsedMS            int64                            `json:"elapsed_ms"`
	StartedUnixNS        int64                            `json:"started_unix_ns"`
	FinishedUnixNS       int64                            `json:"finished_unix_ns"`
	Bytes                int                              `json:"body_bytes"`
	Body                 []byte                           `json:"body_bytes_base64"`
	HTTPStatus           int                              `json:"http_status"`
	HTTPContentLength    int64                            `json:"http_content_length"`
	HTTPTransferEncoding []string                         `json:"http_transfer_encoding"`
	SHA                  string                           `json:"body_sha256"`
	EOF                  bool                             `json:"response_eof"`
	TLSVerified          bool                             `json:"tls_verified"`
	TLSLeafSHA           string                           `json:"tls_leaf_sha256"`
	Source               *targetlab.Receipt               `json:"source_receipt,omitempty"`
	Proxy                *targetlab.ProxyReceipt          `json:"proxy_receipt,omitempty"`
	ServerResponse       *targetlab.Response              `json:"verified_server_response,omitempty"`
	NativeMetadata       *C.Metadata                      `json:"native_metadata,omitempty"`
	NativeLegacyEvents   []tunnel.RouteAttemptObservation `json:"actual_legacy_native_events"`
	ScopedOutcomes       []map[string]any                 `json:"actual_scoped_native_outcomes"`
	CachePages           [][]byte                         `json:"typed162_response_envelopes"`
	FailedNativeAttempts int                              `json:"failed_native_attempts"`
	ExpectedEgress       string                           `json:"expected_egress"`
	ActualEgress         string                           `json:"source_confirmed_egress"`
	SourcePortKind       string                           `json:"source_port_kind"`
}
type fair20ArmResult struct {
	ActualPID                                                                          int
	ActualInterfaces                                                                   []string
	ActualIPv4                                                                         []string
	ActualManifest                                                                     targetlab.Manifest
	StartedUnixNS, FinishedUnixNS                                                      int64
	ActualNamespace                                                                    string
	BaselineGrantsBefore, BaselineGrantsAfter                                          appservice.EnhancementGrantReadResult
	Scenario, Arm                                                                      string
	Block                                                                              int
	PairID, PairManifestSHA, ContractSHA, ExtensionSHA, OriginalYAMLSHA, EngineYAMLSHA string
	Calibration                                                                        targetlab.CalibrationReport
	Rows                                                                               []fair20Row
	SourceReceipts                                                                     []targetlab.Receipt
	ProxyReceipts                                                                      []targetlab.ProxyReceipt
	Wire                                                                               []map[string]any
	Captures                                                                           []appservice.RuntimeEnhancementExecutionCollectionBinding
	NativeHealth                                                                       map[string]uint16
	NativeGroupState                                                                   []byte
	BeforeCost, AfterCost                                                              map[string]any
	Cleanup                                                                            map[string]any
	Fatal                                                                              bool
	Passed                                                                             bool
	EvidenceLevel                                                                      string
}

const fair20V1SHA = "8a2c8463e988ecd37175085d240ce2fd4ef0851cdbb9b92ad3f59a826c7fc0b9"

// Exact immutable v2 extension; v1 remains retained, never independently measured.
const fair20V2SHA = "b72eb174da6c57d54e03931fdddcbbd9289cc230038b854a6c1899d6d351aa30"

func TestScopedAuthorityFair20IndependentNativeArms(t *testing.T) {
	if os.Getenv("NETPILOT_FAIR20_CHILD_ARM") != "" {
		fair20Child(t)
		return
	}
	contractBytes, err := os.ReadFile(os.Getenv("NETPILOT_FAIR20_CONTRACT"))
	if err != nil {
		t.Fatal(err)
	}
	extension, err := os.ReadFile(os.Getenv("NETPILOT_FAIR20_EXTENSION"))
	if err != nil {
		t.Fatal(err)
	}
	if fair20SHA(contractBytes) != fair20V1SHA || len(fair20V2SHA) != 64 || fair20SHA(extension) != fair20V2SHA {
		t.Fatal("both exact immutable contracts required")
	}
	var spec fair20Contract
	if json.Unmarshal(contractBytes, &spec) != nil || spec.Schema != 1 || spec.Blocks != 20 || spec.Seed != 20261004 ||
		spec.Planned != 480 || spec.RequestMS != 15000 || spec.ArmMS != 180000 || spec.RunMS != 14400000 || spec.CleanupMS != 5000 {
		t.Fatal("contract changed")
	}
	// Full180 isolated arms /480 business requests. Smoke intentionally emits
	// incomplete denominators and must never produce accepted_full_batch=true.
	smoke := os.Getenv("NETPILOT_FAIR20_MODE") == "smoke"
	if !smoke && os.Getenv("NETPILOT_FAIR20_MODE") != "full" {
		t.Fatal("explicit smoke/full mode required")
	}
	blocks := 20
	if smoke {
		blocks = 1
	}
	out := os.Getenv("NETPILOT_FAIR20_OUTPUT")
	if !filepath.IsAbs(out) {
		t.Fatal("absolute fresh output required")
	}
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal("existing run refused", err)
	}
	global := os.Getenv("NETPILOT_FAIR20_RUN_ID")
	if len(global) != 16 {
		t.Fatal("fresh global16hex run ID required")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binaryBytes, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	fair20Write(t, filepath.Join(out, "contract-v1.json"), contractBytes)
	fair20Write(t, filepath.Join(out, "contract-v2.json"), extension)
	fair20JSON(t, filepath.Join(out, "binary-identity.json"), map[string]any{"sha256": fair20SHA(binaryBytes), "compile_excluded": true})
	state := spec.Seed
	all := []map[string]any{}
	deadline := time.Now().Add(time.Duration(spec.RunMS) * time.Millisecond)
	for _, scenario := range []string{"E1", "E2", "E3"} {
		for block := 1; block <= blocks; block++ {
			pairID, err := targetlab.StablePairID(global, scenario, block)
			if err != nil {
				t.Fatal(err)
			}
			material, err := targetlab.NewStablePairPlan(pairID)
			if err != nil {
				t.Fatal(err)
			}
			pairDir := filepath.Join(out, scenario+"-"+strconv.Itoa(block))
			if os.Mkdir(pairDir, 0700) != nil {
				t.Fatal("fresh pair directory required")
			}
			keyPath := filepath.Join(pairDir, "owned-leaf-key.pem")
			fair20Write(t, keyPath, []byte(material.PrivateKeyPEM))
			order := []string{"original_yaml", "native_fallback", "scoped_netpilot"}
			for i := 2; i > 0; i-- {
				state ^= state << 13
				state ^= state >> 17
				state ^= state << 5
				j := int(state % uint32(i+1))
				order[i], order[j] = order[j], order[i]
			}
			pair := fair20Pair{GlobalRun: global, Scenario: scenario, Block: block, ContractSHA: fair20V1SHA, ExtensionSHA: fair20V2SHA,
				Plan: material, KeyPath: keyPath, ArmOrder: order, Requests: map[string][]fair20Cell{}}
			for _, arm := range order {
				for _, phase := range []string{"cold", "warm"} {
					targets := []string{"A"}
					if scenario == "E2" {
						targets = []string{"B"}
					}
					if scenario == "E3" {
						targets = []string{"A", "B"}
						if block%2 == 0 {
							targets = []string{"B", "A"}
						}
					}
					for ordinal, target := range targets {
						id := fmt.Sprintf("%s/%s/%d/%s/%s/%d/%s", global, scenario, block, arm, phase, ordinal+1, target)
						pair.Requests[arm] = append(pair.Requests[arm], fair20Cell{scenario, block, arm, phase, ordinal + 1, target, "req-" + fair20SHA([]byte(id))[:32]})
					}
				}
			}
			// PREP child starts the SAME fixed listeners/material and freezes actual
			// manifest/YAML before any measured arm. It runs no product business.
			input := filepath.Join(pairDir, "pair-input.json")
			fair20JSON(t, input, pair)
			fair20RunChild(t, binary, input, pairDir, "prepare", deadline, spec.ArmMS)
			frozen, err := os.ReadFile(filepath.Join(pairDir, "pair-manifest.json"))
			if err != nil {
				t.Fatal("no actual frozen paired manifest", err)
			}
			if json.Unmarshal(frozen, &pair) != nil {
				t.Fatal("frozen pair manifest invalid")
			}
			fair20JSON(t, filepath.Join(pairDir, "schedule.json"), pair.Requests)
			for _, arm := range order {
				armDir := filepath.Join(pairDir, arm)
				if os.Mkdir(armDir, 0700) != nil {
					t.Fatal("fresh arm directory")
				}
				exit := fair20RunChild(t, binary, filepath.Join(pairDir, "pair-manifest.json"), armDir, arm, deadline, spec.ArmMS)
				entry := map[string]any{"scenario": scenario, "block": block, "arm": arm, "exit": exit, "pair_manifest_sha256": pair.ManifestSHA}
				bytes, readErr := os.ReadFile(filepath.Join(armDir, "result.json"))
				if readErr != nil {
					entry["missing_result"] = true
				} else {
					// Preserve exact child JSON integer values (UnixNS exceeds2^53)
					// and opaque metadata instead of rebuilding a typed/float64 tree.
					if !json.Valid(bytes) {
						entry["invalid_result"] = true
					} else {
						entry["result"] = json.RawMessage(append([]byte(nil), bytes...))
					}
				}
				all = append(all, entry)
				fair20JSON(t, filepath.Join(out, "partial-results.json"), all) // Keep failed/missing scheduled cells.
			}
		}
	}
	// Independent result joiner is REQUIRED before a full acceptance flag.
	// This driver never equates scheduler completion with E1/E2/E3 acceptance.
	fair20JSON(t, filepath.Join(out, "summary.json"), map[string]any{"completed_children": len(all), "scheduled_requests": spec.Planned,
		"smoke": smoke, "results": all, "accepted_full_batch": false, "independent_result_validator": "required_not_implemented_in_this_draft",
		"physical_nonlocal": false, "whole_goal": false})
	for _, entry := range all {
		if entry["exit"] != 0 || entry["missing_result"] == true || entry["invalid_result"] == true {
			t.Error("scheduled child/report failed; preserved partial evidence", entry["scenario"], entry["block"], entry["arm"])
		}
	}
}

func fair20RunChild(t *testing.T, binary, input, out, arm string, whole time.Time, armMS int) int {
	t.Helper()
	deadline := time.Now().Add(time.Duration(armMS) * time.Millisecond)
	if whole.Before(deadline) {
		deadline = whole
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.20/32 dev lo
exec "$@"`, "netpilot-current-fair20", binary, "-test.run=^TestScopedAuthorityFair20IndependentNativeArms$", "-test.v")
	cmd.Env = append(os.Environ(), "NETPILOT_FAIR20_CHILD_ARM="+arm, "NETPILOT_FAIR20_PAIR="+input, "NETPILOT_FAIR20_CHILD_OUTPUT="+out)
	log, err := cmd.CombinedOutput()
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	exitCode := 0
	if err != nil {
		exitCode = -1
		if failed, ok := err.(*exec.ExitError); ok {
			exitCode = failed.ExitCode()
		}
	}
	fair20JSON(t, filepath.Join(out, "child-process-"+arm+".json"), map[string]any{
		"pid": pid, "exit": exitCode, "argv": cmd.Args, "observed_finished_unix_ns": time.Now().UnixNano()})
	fair20Write(t, filepath.Join(out, "child-"+arm+".log"), log)
	if err == nil {
		return 0
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	return -1
}

func fair20Child(t *testing.T) {
	arm := os.Getenv("NETPILOT_FAIR20_CHILD_ARM")
	out := os.Getenv("NETPILOT_FAIR20_CHILD_OUTPUT")
	bytes, err := os.ReadFile(os.Getenv("NETPILOT_FAIR20_PAIR"))
	if err != nil {
		t.Fatal(err)
	}
	var pair fair20Pair
	if json.Unmarshal(bytes, &pair) != nil || pair.ContractSHA != fair20V1SHA || pair.ExtensionSHA != fair20V2SHA {
		t.Fatal("frozen pair contract mismatch")
	}
	key, err := os.ReadFile(pair.KeyPath)
	if err != nil {
		t.Fatal("owned key unavailable")
	}
	pair.Plan.PrivateKeyPEM = string(key)
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		t.Fatal("closed lo-only namespace required")
	}
	stableID, err := targetlab.StablePairID(pair.GlobalRun, pair.Scenario, pair.Block)
	if err != nil || stableID != pair.Plan.PairID {
		t.Fatal("pair identity changed")
	}
	lab, err := targetlab.Start(targetlab.Config{ListenIP: "198.51.100.20", AdvertiseIP: "198.51.100.20", Stable: pair.Plan})
	if err != nil {
		t.Fatal(err)
	}
	defer lab.Close()
	manifest := lab.Manifest()
	actual := fair20Marshal(t, manifest)
	fair20Write(t, filepath.Join(out, "actual-manifest.json"), actual)
	if arm == "prepare" {
		pair.ExpectedManifest = manifest
		pair.ManifestSHA = fair20SHA(actual)
		pair.OriginalYAML = fair20YAML(pair.Plan, manifest, false)
		pair.OriginalYAMLSHA = fair20SHA([]byte(pair.OriginalYAML))
		fair20JSON(t, filepath.Join(out, "pair-manifest.json"), pair)
		return
	}
	if !reflect.DeepEqual(manifest, pair.ExpectedManifest) || fair20SHA(actual) != pair.ManifestSHA {
		t.Fatal("actual arm target/candidate/TLS manifest differs from paired frozen input")
	}
	result := fair20ArmResult{Scenario: pair.Scenario, Arm: arm, Block: pair.Block, PairID: pair.Plan.PairID, PairManifestSHA: pair.ManifestSHA,
		ContractSHA: pair.ContractSHA, ExtensionSHA: pair.ExtensionSHA, OriginalYAMLSHA: pair.OriginalYAMLSHA,
		EvidenceLevel: "L2_actual_native_sockets_test_owned_retained_lifecycle_NOT_physical_TUN_or_public"}
	for _, cell := range pair.Requests[arm] {
		result.Rows = append(result.Rows, fair20Row{Cell: cell, ManifestSHA: pair.ManifestSHA, Failure: "not_started", SourcePortKind: "synthetic_inner_ingress_not_application_socket"})
	}
	result.ActualManifest = manifest
	result.ActualPID = os.Getpid()
	for _, inter := range interfaces {
		result.ActualInterfaces = append(result.ActualInterfaces, inter.Name)
		addresses, addressErr := inter.Addrs()
		if addressErr != nil {
			t.Fatal(addressErr)
		}
		for _, address := range addresses {
			ip, network, parseErr := net.ParseCIDR(address.String())
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			if ip.To4() != nil {
				ones, _ := network.Mask.Size()
				result.ActualIPv4 = append(result.ActualIPv4, ip.String()+"/"+strconv.Itoa(ones))
			}
		}
	}
	result.StartedUnixNS = time.Now().UnixNano()
	result.ActualNamespace, err = os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		result.FinishedUnixNS = time.Now().UnixNano()
		result.Fatal = t.Failed()
		result.SourceReceipts, result.ProxyReceipts = lab.Receipts()
		fair20JSON(t, filepath.Join(out, "result.json"), result)
	})
	calibration, calErr := targetlab.Calibrate(t.Context(), lab)
	result.Calibration = calibration
	if calErr != nil || !calibration.Passed {
		for i := range result.Rows {
			result.Rows[i].Failure = "independent_calibration_invalid"
		}
		return
	}
	for i := range result.Rows {
		result.Rows[i].CalibrationValid = true
	}
	// Lifecycle-only retained test port is inherited from current scoped socket
	// fixtures, not a real interface nor replacement of any Current predicate.
	catalogReadFixture(t, 0)
	isolateTemporaryTargetNativeFence(t)
	drainScopedTCPQueueForTest()
	C.SetHomeDir(filepath.Join(out, "native-owned-home")) // Must create0700 before integration/run.
	if err := os.MkdirAll(C.Path.HomeDir(), 0700); err != nil {
		t.Fatal(err)
	}
	bootstrap := &measuredTransferLab{svc: appservice.New()}
	defer bootstrap.svc.Close()
	yaml := pair.OriginalYAML
	if arm == "native_fallback" {
		yaml = fair20YAML(pair.Plan, manifest, true)
	}
	if arm == "scoped_netpilot" && fair20SHA([]byte(yaml)) != pair.OriginalYAMLSHA {
		t.Fatal("scoped original YAML changed")
	}
	_, _, _ = e4ePrepareBuiltin(t, bootstrap, yaml) // Staged NEW Profile/model2; not legacy plan installation.
	artifact := bootstrap.artifact
	result.EngineYAMLSHA = fair20SHA([]byte(artifact.ConfigYAML))
	fair20Write(t, filepath.Join(out, "source.yaml"), []byte(yaml))
	fair20Write(t, filepath.Join(out, "exact-engine.yaml"), []byte(artifact.ConfigYAML))
	cfg, err := nativeconfig.Parse([]byte(artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	// Source evidence: compiler.go applyHostTunnelOverlay214 forces enable=false,
	// 219-225 auto-route/strict/auto-detect=false and deletes file-descriptor.
	// Do not mutate cfg.Tun to make this pass, and do not treat Parse as trust.
	if cfg.General.Tun.Enable || cfg.General.Tun.AutoRoute || cfg.General.Tun.StrictRoute || cfg.General.Tun.AutoDetectInterface ||
		cfg.General.Port != 0 || cfg.General.SocksPort != 0 || cfg.General.RedirPort != 0 || cfg.General.TProxyPort != 0 || cfg.General.MixedPort != 0 ||
		cfg.NTP.Enable || cfg.IPTables.Enable || cfg.General.GeoAutoUpdate || len(cfg.Listeners) != 0 || len(cfg.RuleProviders) != 0 ||
		len(cfg.TLS.CustomTrustCert) != 1 || cfg.TLS.CustomTrustCert[0] != manifest.CA {
		t.Fatal("full exact executor application side-effect guard failed")
	}
	if err = nativeexec.ApplyConfig(cfg, false); err != nil {
		t.Fatal("actual complete executor/TLS config application", err)
	}
	// TLS.Reset/Add path MUST run inside actual ApplyConfig above. No external
	// certificate pool patching, skipVerify, user/system CA or parsed mutation.
	operations.Lock()
	noteDNSLoadedArtifact(artifact.ConfigYAML)
	operations.Unlock()
	owner := "rm1:" + fair20SHA([]byte(pair.Plan.PairID + "/" + arm))[:32] + ":1"
	if _, err = BindRouteAuthorityOwnerJSON(owner, "sha256:"+artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	config := enhancementGrantNativeConfig(t, bootstrap.svc, bootstrap.profile)
	admitted, err := bootstrap.svc.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: bootstrap.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedArtifactSHA256: "sha256:" + artifact.ConfigHash, ExpectedOwnerEpoch: owner, NowUnixMS: time.Now().UnixMilli()}, scopedMigrationReader())
	if err != nil {
		t.Fatal(err)
	}
	f := enhancementGrantNativeFixture{service: bootstrap.svc, profile: config.Profile, catalog: admitted}
	runtime := &fair20Runtime{t: t, lab: lab, out: out, pair: pair, f: f, result: &result, owner: owner}
	t.Cleanup(func() { runtime.cleanupOwned(cfg) })
	// Requires a small new HOST-observation setup, not the old all_rules plan
	// constructor. Use current DNS context installation with exact runtime/
	// actual publication and lo-only namespace observation; helper below.
	runtime.installOwnedDNSContext()
	tunnel.OnInnerLoading()
	defer tunnel.OnSuspend()
	if arm == "native_fallback" {
		runtime.nativeFallbackHealth(cfg.Proxies)
	}
	if arm == "scoped_netpilot" {
		runtime.confirmActualMATCH()
		tunnel.SetRouteResolutionSelector(SelectScopedEnhancementRoutePlan)
	} else {
		tunnel.ClearRouteResolutionSelector()
		grants, e := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
		if e != nil || len(grants.Slots) != 0 {
			t.Fatal("baseline gained grant")
		}
		result.BaselineGrantsBefore = grants
	}
	defer tunnel.ClearRouteResolutionSelector()
	var mu sync.Mutex
	var nativeEvents []tunnel.RouteAttemptObservation
	if err = tunnel.SetRouteAttemptObserver(func(e tunnel.RouteAttemptObservation) { mu.Lock(); nativeEvents = append(nativeEvents, e); mu.Unlock() }); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tunnel.SetRouteAttemptObserver(routeAttemptObservations.offer) }()
	result.BeforeCost = fair20Cost()
	for i := range result.Rows {
		row := &result.Rows[i]
		runtime.ensureSameCurrentSource()
		mu.Lock()
		before := len(nativeEvents)
		mu.Unlock()
		runtime.request(row) // ONE client request; no own retry or chosen adapter.
		mu.Lock()
		row.NativeLegacyEvents = append([]tunnel.RouteAttemptObservation(nil), nativeEvents[before:]...)
		mu.Unlock()
		if arm == "scoped_netpilot" {
			runtime.ingestActualNativeOnly(row)
			runtime.read162(row)
		} else {
			for _, event := range row.NativeLegacyEvents {
				if event.DialOutcome == "failed" && event.Disposition == "failed" {
					row.FailedNativeAttempts++
				}
			}
		}
		// Preserve errors/cancels/source failures even if later warm succeeds.
		fair20JSON(t, filepath.Join(out, "partial-rows.json"), result.Rows)
	}
	result.AfterCost = fair20Cost()
	if arm != "scoped_netpilot" {
		result.BaselineGrantsAfter, err = f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
		if err != nil || len(result.BaselineGrantsAfter.Slots) != 0 {
			t.Fatal("baseline acquired unauthorized grant")
		}
	}
	runtime.cleanupOwned(cfg)
	result.Passed = !t.Failed() && result.Cleanup["accepted"] == true
	for _, row := range result.Rows {
		if !row.CalibrationValid || !row.Started || (arm == "scoped_netpilot" && (!row.Complete || row.Failure != "")) {
			result.Passed = false
		}
	}
}

type fair20Runtime struct {
	t       *testing.T
	lab     *targetlab.Lab
	out     string
	pair    fair20Pair
	f       enhancementGrantNativeFixture
	result  *fair20ArmResult
	owner   string
	cleaned bool
	core    *appservice.RuntimeEnhancementExecutionCollection
	native  *ScopedEnhancementExecutionCollection
	learner *appservice.RuntimeEnhancementTargetLearner
	network model.RuntimeNetworkContextObservation
	grant   appservice.EnhancementGrantReadResult
	rule    *pb.EnhancementGrantRuleChoice
}

func (r *fair20Runtime) envelope(body *pb.ExecuteRequest) *pb.RequestEnvelope {
	now := time.Now()
	v, fp, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "fair20-"+strconv.FormatInt(now.UnixNano(), 10), now.Add(10*time.Second).UnixMilli()
	return &pb.RequestEnvelope{ProtocolVersion: &v, SchemaFingerprint: &fp, RequestId: &id, DeadlineUnixMs: &deadline, Request: &pb.RequestEnvelope_Execute{Execute: body}}
}
func (r *fair20Runtime) execute(q *pb.RequestEnvelope, label string) *pb.ResponseEnvelope {
	r.t.Helper()
	a, err := r.executeContext(r.t.Context(), q, label)
	if err != nil {
		r.t.Fatal(err)
	}
	return a
}
func (r *fair20Runtime) executeContext(ctx context.Context, q *pb.RequestEnvelope, label string) (*pb.ResponseEnvelope, error) {
	encoded, err := proto.Marshal(q)
	if err != nil {
		return nil, err
	}
	e := controlv1.NewExecutor(r.f.service)
	e.RuntimeCatalogReader = scopedMigrationReader()
	wire := e.Execute(ctx, encoded)
	a := new(pb.ResponseEnvelope)
	if proto.Unmarshal(wire, a) != nil {
		return nil, fmt.Errorf("binary response parse")
	}
	r.result.Wire = append(r.result.Wire, map[string]any{"label": label, "request": encoded, "response": wire})
	if a.GetError() != nil || a.GetRequestId() != q.GetRequestId() || a.GetSchemaFingerprint() != pb.SchemaFingerprint || a.GetExecute() == nil {
		return a, fmt.Errorf("actual production grant/read failed: %s", label)
	}
	return a, nil
}
func (r *fair20Runtime) confirmActualMATCH() {
	c := enhancementGrantNativeConfig(r.t, r.f.service, r.f.profile.ID)
	q := &pb.ReadEnhancementGrantChoicesRequest{ProfileId: r.f.profile.ID, ExpectedStateVersion: &pb.StateVersion{Lineage: c.StateVersion.Lineage, Generation: c.StateVersion.Generation},
		ExpectedConfigurationRevision: c.ConfigurationRevision, ExpectedArtifactSha256: r.f.catalog.Catalog.Source.ArtifactSHA256,
		ExpectedOwnerEpoch: r.owner, Kind: pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_RULE, Limit: 128}
	choices := r.execute(r.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q}}), "actual157").GetExecute().GetReadEnhancementGrantChoices()
	if choices.NextOffset != choices.TotalChoices {
		r.t.Fatal("complete real small choices required")
	}
	for _, rule := range choices.Rules {
		if rule.Kind == "Match" && rule.OriginalAdapter == "Review" {
			if r.rule != nil {
				r.t.Fatal("ambiguous actualMATCH")
			}
			r.rule = rule
		}
	}
	if r.rule == nil || !r.rule.DescriptorKnown || r.rule.Disabled || !r.rule.AdapterIsGroup {
		r.t.Fatal("actual MATCH choice unavailable")
	}
	intent := &pb.EnhancementGrantPermissionIntent{WithinOriginalGroup: proto.Bool(true), ProxyToDirect: proto.Bool(true), DirectToProxy: proto.Bool(false), ActiveProbe: proto.Bool(false), Hedge: proto.Bool(false)}
	preview := &pb.PreviewEnhancementGrantRequest{ProfileId: r.f.profile.ID, ExpectedStateVersion: choices.SourceStateVersion,
		ExpectedConfigurationRevision: choices.ConfigurationRevision, CatalogIdentitySha256: choices.CatalogIdentitySha256, Permissions: intent,
		Scope: &pb.PreviewEnhancementGrantRequest_Rule{Rule: &pb.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(r.rule.BindingOrdinal)}}}
	review := r.execute(r.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: preview}}), "actual158").GetExecute().GetPreviewEnhancementGrant().GetReview()
	confirm := &pb.ConfirmEnhancementGrantRequest{ProfileId: r.f.profile.ID, ReviewId: review.ReviewId, ReviewSha256: review.ReviewSha256, ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision}
	canonical, err := controlv1.CanonicalMutationPayload(confirm)
	if err != nil {
		r.t.Fatal(err)
	}
	q159 := r.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ConfirmEnhancementGrant{ConfirmEnhancementGrant: confirm}})
	now := time.Now().UnixMilli()
	until := now + 3600000
	q159.MutationRef = &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", now, until, 1), Operation: pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT,
		PayloadFingerprint: "sha256:" + fair20SHA(canonical), CreatedUnixMs: now, ExpiresUnixMs: until}
	outcome := r.execute(q159, "actual159").GetExecute().GetConfirmEnhancementGrant()
	if outcome == nil || outcome.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED || outcome.Mutation.Ref.LogicalId != q159.MutationRef.LogicalId {
		r.t.Fatal("real committed Confirm required")
	}
	r.grant, err = r.f.service.ReadEnhancementGrants(r.t.Context(), r.f.profile.ID)
	if err != nil || len(r.grant.Slots) != 1 {
		r.t.Fatal("single reviewed MATCH scope required", err)
	}
	r.refreshOpaqueSource()
}
func (r *fair20Runtime) installOwnedDNSContext() {
	// Trusted HOST observation of a dedicated netns; fixed generations are
	// fixture descriptors, not Android physical network/SSID evidence.
	r.network = model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 2, RouteEpoch: 1}
	operations.Lock()
	token := freshDNSRuntimeToken()
	dnsSystemDNSPublicationToken = token
	input := dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken, ExpectedSystemDNSPublicationToken: token,
		Source: resolver.DNSObservationSource{OwnerEpoch: r.owner, ArtifactSHA256: r.f.catalog.Catalog.Source.ArtifactSHA256,
			AndroidNetworkGeneration: 7, NetworkGeneration: 3, DNSEpoch: 2,
			NetworkContextID: "dns-network-v1:7:3", DNSContextID: "dns-network-v1:7:3:dns:2"}}
	operations.Unlock()
	encoded, err := json.Marshal(input)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err = InstallDNSCaptureContextJSON(string(encoded)); err != nil {
		r.t.Fatal(err)
	}
}
func (r *fair20Runtime) refreshOpaqueSource() {
	c := enhancementGrantNativeConfig(r.t, r.f.service, r.f.profile.ID)
	core, err := r.f.service.PrepareRuntimeEnhancementExecutionCollection(r.t.Context(), appservice.RuntimeEnhancementExecutionCollectionRequest{
		ProfileID: r.f.profile.ID, ExpectedStateVersion: c.StateVersion, ExpectedConfigurationRevision: c.ConfigurationRevision,
		CatalogIdentitySHA256: r.f.catalog.Catalog.IdentitySHA256, NetworkContext: &r.network})
	if err != nil || core == nil || !core.Current() {
		r.t.Fatal("real confirmed cohort", err)
	}
	learner, err := r.f.service.PrepareRuntimeEnhancementTargetLearning(r.t.Context(), core)
	if err != nil {
		r.t.Fatal(err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(r.t.Context(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		r.t.Fatal(err)
	}
	if err = InstallScopedEnhancementExecutionCollection(r.t.Context(), native, r.native); err != nil {
		r.t.Fatal(err)
	}
	r.core, r.native, r.learner = core, native, learner
	r.result.Captures = append(r.result.Captures, core.Binding())
}
func (r *fair20Runtime) ensureSameCurrentSource() {
	if r.native == nil {
		return
	}
	if time.Now().UnixMilli() < r.native.ValidUntilUnixMS() {
		return
	}
	old := r.core.Binding()
	r.refreshOpaqueSource()
	fresh := r.core.Binding()
	if fresh.CaptureID == old.CaptureID || fresh.Publication != old.Publication || fresh.CatalogIdentitySHA256 != old.CatalogIdentitySHA256 ||
		fresh.CollectionRevision != old.CollectionRevision || fresh.ValidUntilUnixMS-fresh.IssuedAtUnixMS != 30000 {
		r.t.Fatal("recapture relabelled/renewed original authority")
	}
}

func (r *fair20Runtime) nativeFallbackHealth(proxies map[string]C.Proxy) {
	r.result.NativeHealth = map[string]uint16{}
	for _, name := range []string{"controlled-proxy", "DIRECT"} {
		ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
		delay, err := proxies[name].URLTest(ctx, r.pair.ExpectedManifest.HealthURL, nil)
		cancel()
		if err != nil || !proxies[name].AliveForTestUrl(r.pair.ExpectedManifest.HealthURL) {
			r.t.Fatal("actual native verifiedTLS common health", name, err)
		}
		r.result.NativeHealth[name] = delay
	}
	group, err := proxies["Review"].MarshalJSON()
	if err != nil {
		r.t.Fatal(err)
	}
	var fields struct{ Type, Now string }
	if json.Unmarshal(group, &fields) != nil || fields.Type != "Fallback" || fields.Now != "controlled-proxy" {
		r.t.Fatal("not actual healthy native fallback original")
	}
	r.result.NativeGroupState = group
	// Health origin/proxy receipts are retained independently; not business.
}

func (r *fair20Runtime) request(row *fair20Row) {
	var target targetlab.Target
	name := "alpha"
	if row.Cell.Target == "B" {
		name = "beta"
	}
	for _, item := range r.pair.ExpectedManifest.Targets {
		if item.Scope == "business" && item.Name == name {
			target = item
		}
	}
	u, err := url.Parse(target.URL)
	if err != nil || u.Hostname() == "" {
		row.Failure = "target_manifest_missing"
		return
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		row.Failure = "target_port_invalid"
		return
	}
	row.TargetURL = target.URL
	row.TargetIdentity = &pb.RuntimeTargetIdentity{Kind: "domain", Value: u.Hostname(), Port: uint32(port), Protocol: "tcp", Family: "any"}
	row.ExpectedEgress = "DIRECT"
	if name == "beta" {
		row.ExpectedEgress = "CONTROLLED_PROXY"
	}
	start := time.Now()
	row.StartedUnixNS = start.UnixNano()
	row.Started = true
	client, ingress := net.Pipe()
	done := make(chan struct{})
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: u.Hostname(), DstPort: uint16(port), DNSMode: C.DNSNormal,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: uint16(34000 + row.Cell.Ordinal)}
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, metadata); close(done) }()
	_ = client.SetDeadline(start.Add(15 * time.Second))
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(r.pair.ExpectedManifest.CA)) {
		row.Failure = "client_fixture_CA_invalid"
		_ = client.Close()
		return
	}
	tlsClient := tls.Client(client, &tls.Config{RootCAs: roots, ServerName: u.Hostname(), MinVersion: tls.VersionTLS12})
	defer func() {
		_ = tlsClient.Close()
		_ = client.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			row.Failure = "native_request_cleanup_unknown"
			row.Complete = false
		}
		row.ElapsedMS = time.Since(start).Milliseconds()
		row.FinishedUnixNS = time.Now().UnixNano()
		row.NativeMetadata = metadata.Clone()
	}()
	if err = tlsClient.Handshake(); err != nil {
		row.Failure = "tls_transport_failure"
		return
	}
	connection := tlsClient.ConnectionState()
	row.TLSVerified = len(connection.VerifiedChains) > 0 && connection.ServerName == u.Hostname()
	if len(connection.PeerCertificates) == 0 {
		row.Failure = "leaf_missing"
		return
	}
	row.TLSLeafSHA = fair20SHA(connection.PeerCertificates[0].Raw)
	if !row.TLSVerified || row.TLSLeafSHA != r.pair.Plan.LeafSHA256 {
		row.Failure = "actual_listener_certificate_changed"
		return
	}
	if _, err = fmt.Fprintf(tlsClient, "GET /v1/receipt/%s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\nAccept-Encoding: identity\r\n\r\n", row.Cell.RequestID, u.Host); err != nil {
		row.Failure = "client_write_failure"
		return
	}
	reader := bufio.NewReader(tlsClient)
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		row.Failure = "http_headers_failure"
		return
	}
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 65537))
	closeErr := response.Body.Close()
	row.Bytes, row.SHA = len(body), fair20SHA(body)
	row.Body = append([]byte(nil), body...)
	row.HTTPStatus, row.HTTPContentLength = response.StatusCode, response.ContentLength
	row.HTTPTransferEncoding = append([]string(nil), response.TransferEncoding...)
	if readErr != nil || closeErr != nil || response.StatusCode != 200 || response.ContentLength != int64(len(body)) || len(body) > 65536 || response.TransferEncoding != nil {
		row.Failure = "incomplete_body_contract"
		return
	}
	_, eofErr := reader.ReadByte()
	row.EOF = eofErr == io.EOF
	if !row.EOF {
		row.Failure = "extra_body_or_no_EOF"
		return
	}
	var result targetlab.Response
	if json.Unmarshal(body, &result) != nil || result.RunID != r.pair.Plan.PairID || result.RequestID != row.Cell.RequestID || result.Target != name || result.Scope != "business" {
		row.Failure = "wrong_source_response_identity"
		return
	}
	payload := strings.Repeat("netpilot-targetlab-v1:"+result.RunID+":"+name+":"+row.Cell.RequestID+"\n", 64)
	if result.Payload != payload || result.PayloadSHA256 != fair20SHA([]byte(payload)) {
		row.Failure = "wrong_source_payload"
		return
	}
	row.ServerResponse = &result
	row.ActualEgress = result.Egress
	origins, proxies := r.lab.Receipts()
	found := 0
	for _, receipt := range origins {
		if receipt.Response.RequestID == row.Cell.RequestID && receipt.Response.Scope == "business" {
			if receipt.Response != result || receipt.BodyBytes != len(body) || receipt.BodySHA256 != row.SHA || receipt.Method != "GET" {
				row.Failure = "source_body_join_changed"
				return
			}
			copy := receipt
			row.Source = &copy
			found++
		}
	}
	if found != 1 {
		row.Failure = "missing_or_replayed_origin_receipt"
		return
	}
	if result.Egress == "CONTROLLED_PROXY" {
		found = 0
		for _, receipt := range proxies {
			if receipt.ConnectionID == result.ConnectionID {
				if receipt.Authority != u.Host || receipt.Scope != "business" || receipt.Outcome != "connected" || receipt.OutboundLocal != result.ObservedPeer || receipt.OutboundRemote != result.ObservedLocal {
					row.Failure = "wrong_proxy_socket_join"
					return
				}
				copy := receipt
				row.Proxy = &copy
				found++
			}
		}
		if found != 1 {
			row.Failure = "missing_proxy_receipt"
			return
		}
	} else if result.ConnectionID != "" {
		row.Failure = "direct_claim_has_proxy_receipt"
		return
	}
	row.Complete = true
	row.Failure = ""
}

func (r *fair20Runtime) ingestActualNativeOnly(row *fair20Row) {
	// Only opaque witnesses produced by real original match/dial/read/close.
	// No test witness literal, fake health record or caller outcome DTO.
	samples := DrainScopedEnhancementTCPOutcomes(64)
	for _, sample := range samples {
		facts := sample.Facts()
		if facts.Query.Target.Identity.Value != row.TargetIdentity.Value || facts.Query.Target.Identity.Port != uint16(row.TargetIdentity.Port) ||
			facts.Query.RuleFingerprint != r.rule.RuleFingerprint {
			row.Failure = "wrong_native_scoped_target_rule"
			row.Complete = false
			continue
		}
		trace := map[string]any{"attempt_id": facts.AttemptID, "kind": facts.Kind, "target": facts.Query.Target, "rule_fingerprint": facts.Query.RuleFingerprint,
			"candidate": facts.CandidateIdentity, "selection": facts.Selection, "chain": facts.AdapterChain, "up": facts.UploadBytes, "down": facts.DownloadBytes,
			"source_binding": sample.Lease().Binding(), "requested_address": facts.RequestedAddress,
			"started_unix_ns": facts.StartedUnixNS, "observed_unix_ns": facts.ObservedUnixNS}
		if facts.Kind == "adapter_error" {
			row.FailedNativeAttempts++
		}
		accepted, err := r.learner.Ingest(r.t.Context(), []appservice.RuntimeEnhancementTargetOutcomeWitness{sample})
		trace["accepted"], trace["ignored"] = accepted.Accepted, accepted.Ignored
		if err != nil {
			trace["failed_source_ingestion"] = true
			row.Failure = "original_current_native_ingestion_failed"
			row.Complete = false
		}
		row.ScopedOutcomes = append(row.ScopedOutcomes, trace)
	}
}
func (r *fair20Runtime) read162(row *fair20Row) {
	if row.TargetIdentity == nil {
		return
	}
	first := &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: r.f.profile.ID, Target: row.TargetIdentity, PageSize: 2}}}
	var frozen *pb.ReadRuntimeEnhancementTargetCacheResponse
	offset := uint32(0)
	seen := map[string]bool{}
	for pageNumber := 0; pageNumber < 128; pageNumber++ {
		q := r.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: first}})
		a := r.execute(q, "actual162")
		encoded, _ := proto.Marshal(a)
		row.CachePages = append(row.CachePages, encoded)
		page := a.GetExecute().GetReadRuntimeEnhancementTargetCache()
		if page == nil {
			r.t.Fatal("typed162 missing")
		}
		if frozen == nil {
			frozen = page
		} else if page.SnapshotId != frozen.SnapshotId || page.CacheRevision != frozen.CacheRevision || page.ReadRevision != frozen.ReadRevision || !proto.Equal(page.SourceStateVersion, frozen.SourceStateVersion) {
			r.t.Fatal("frozen continuation changed source")
		}
		if page.Offset != offset {
			r.t.Fatal("frozen offsets changed")
		}
		for _, entry := range page.Entries {
			if seen[entry.Id] {
				r.t.Fatal("duplicate frozen entry")
			}
			seen[entry.Id] = true
		}
		offset = page.NextOffset
		if page.Complete {
			if page.NextPageToken != "" || offset != page.TotalEntries {
				r.t.Fatal("incomplete frozen snapshot")
			}
			return
		}
		first = &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_PageToken{PageToken: page.NextPageToken}}
	}
	r.t.Fatal("bounded frozen page count exceeded")
}
func (r *fair20Runtime) cleanupOwned(cfg *nativeconfig.Config) {
	if r.cleaned {
		return
	}
	r.cleaned = true
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var cleanupErrors []string
	keep := func(err error) {
		if err != nil {
			cleanupErrors = append(cleanupErrors, err.Error())
		}
	}
	if r.native != nil {
		read, err := r.f.service.ReadEnhancementGrants(ctx, r.f.profile.ID)
		keep(err)
		if err == nil {
			for _, slot := range read.Slots {
				if slot.Record == nil || slot.State == model.EnhancementGrantRevoked {
					continue
				}
				fresh, err := r.f.service.ReadEnhancementGrants(ctx, r.f.profile.ID)
				if err != nil {
					keep(err)
					break
				}
				body := &pb.RevokeEnhancementGrantRequest{ProfileId: r.f.profile.ID, RecordId: slot.Record.ID,
					ExpectedRecordRevision: slot.Record.Revision, ExpectedRecordSha256: slot.Record.IdentitySHA256,
					ExpectedCollectionRevision: fresh.CollectionRevision, ExpectedSlotRevision: fresh.SlotRevisions[slot.ScopeSHA256]}
				canonical, err := controlv1.CanonicalMutationPayload(body)
				if err != nil {
					keep(err)
					break
				}
				request := r.envelope(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_RevokeEnhancementGrant{RevokeEnhancementGrant: body}})
				now := time.Now().UnixMilli()
				until := now + 3600000
				request.MutationRef = &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", now, until, 2),
					Operation: pb.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT, PayloadFingerprint: "sha256:" + fair20SHA(canonical), CreatedUnixMs: now, ExpiresUnixMs: until}
				_, err = r.executeContext(ctx, request, "cleanup_actual160_revoke")
				keep(err)
			}
		}
		config, err := r.f.service.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: r.f.profile.ID})
		keep(err)
		if err == nil {
			empty, err := r.f.service.PrepareRuntimeEnhancementExecutionCollection(ctx, appservice.RuntimeEnhancementExecutionCollectionRequest{
				ProfileID: r.f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
				CatalogIdentitySHA256: r.f.catalog.Catalog.IdentitySHA256, NetworkContext: &r.network})
			keep(err)
			if err == nil {
				keep(ClearScopedEnhancementExecutionCollection(ctx, empty, r.native))
			}
		}
	}
	tunnel.ClearRouteResolutionSelector()
	keep(ClearDNSCaptureContext(r.owner))
	ClearRouteAuthorityOwner(r.owner)
	tunnel.OnSuspend()
	// Integration must use exact owned clear/revoke, not global force-stop or
	// primitive Current cache reset. Fresh child cannot own any user state.
	nativeexec.Shutdown()
	for _, provider := range cfg.Providers {
		if closer, ok := provider.(interface{ Close() error }); ok {
			if err := closer.Close(); err != nil {
				keep(err)
			}
		}
	}
	for _, proxy := range cfg.Proxies {
		if err := proxy.Close(); err != nil {
			keep(err)
		}
	}
	if err := r.lab.Close(); err != nil {
		keep(err)
	}
	resources := r.lab.ResourceSnapshot()
	registryEmpty := ScopedEnhancementExecutionRegistryEmpty()
	accepted := len(cleanupErrors) == 0 && registryEmpty && resources["close_completed"] == true && resources["active_connections"] == 0 && time.Since(start) <= 5*time.Second
	r.result.Cleanup = map[string]any{"elapsed_ms": time.Since(start).Milliseconds(), "lab_resources": resources, "physical_TUN": false,
		"exact_scoped_revoke_clear": registryEmpty, "owned_connection_count_known": true, "errors": cleanupErrors, "accepted": accepted}
	if !accepted {
		r.t.Error("owned cleanup did not meet exact scope/connection/worker budget")
	}
}

func fair20YAML(plan *targetlab.StablePairPlan, m targetlab.Manifest, fallback bool) string {
	proxyHost, proxyPort, err := net.SplitHostPort(m.ProxyAddress)
	if err != nil {
		panic(err)
	}
	kind := "select"
	health := ""
	if fallback {
		kind = "fallback"
		health = "    url: " + m.HealthURL + "\n    interval: 0\n    lazy: false\n"
	}
	cert := ""
	for _, line := range strings.Split(strings.TrimSuffix(m.CA, "\n"), "\n") {
		cert += "      " + line + "\n"
	}
	return fmt.Sprintf("mode: rule\nipv6: false\nallow-lan: false\nmixed-port: 0\nport: 0\nsocks-port: 0\nredir-port: 0\ntproxy-port: 0\ngeo-auto-update: false\nntp:\n  enable: false\niptables:\n  enable: false\ntls:\n  custom-certifactes:\n    - |\n%sdns:\n  enable: true\n  ipv6: false\n  nameserver: [udp://%s]\n  default-nameserver: [198.51.100.20]\nproxies:\n  - {name: controlled-proxy, type: http, server: %s, port: %s}\nproxy-groups:\n  - name: Review\n    type: %s\n    proxies: [controlled-proxy, DIRECT]\n%srules:\n  - MATCH,Review\n", cert, m.DNSAddress, proxyHost, proxyPort, kind, health)
}
func fair20Cost() map[string]any {
	status, _ := os.ReadFile("/proc/self/status")
	stat, _ := os.ReadFile("/proc/self/stat")
	fds, _ := os.ReadDir("/proc/self/fd")
	return map[string]any{"proc_status": string(status), "proc_stat": string(stat), "fd_count": len(fds), "observed_at": time.Now().UTC()}
}
func fair20SHA(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func fair20Marshal(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func fair20JSON(t *testing.T, path string, value any) {
	t.Helper()
	data := fair20Marshal(t, value)
	// A report checkpoint is replaceable; immutable contract/key writes below
	// remain O_EXCL. Atomic rename preserves the previous valid partial report.
	file, err := os.CreateTemp(filepath.Dir(path), ".fair20-checkpoint-")
	if err != nil {
		t.Fatal(err)
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err = file.Chmod(0600); err == nil {
		_, err = file.Write(data)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatal("owned checkpoint write failed")
	}
	if err = os.Rename(temporary, path); err != nil {
		t.Fatal(err)
	}
}
func fair20Write(t *testing.T, path string, data []byte) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatal("owned evidence write failure")
	}
}

package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func exportScopedF8Read(t *testing.T, l *scopedTransferNativeLab, directory, label string) *contractv1.ReadRuntimeEnhancementTargetCacheResponse {
	t.Helper()
	version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "scoped-f8-"+label, time.Now().Add(time.Minute).UnixMilli()
	target := l.query.Target.Identity
	request := &contractv1.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeEnhancementTargetCache{
			ReadRuntimeEnhancementTargetCache: &contractv1.ReadRuntimeEnhancementTargetCacheRequest{Selector: &contractv1.ReadRuntimeEnhancementTargetCacheRequest_First{First: &contractv1.RuntimeEnhancementTargetCachePageFirst{ProfileId: l.f.profile.ID, PageSize: 2,
				Target: &contractv1.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}}}}}}}}
	wire, err := proto.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	responseWire := controlv1.NewExecutor(l.f.service).Execute(context.Background(), wire)
	var response contractv1.ResponseEnvelope
	if err := proto.Unmarshal(responseWire, &response); err != nil || response.GetError() != nil {
		t.Fatal("actual scoped OP162", label, err, response.GetError())
	}
	page := response.GetExecute().GetReadRuntimeEnhancementTargetCache()
	if page == nil || len(page.Entries) != 1 || page.Entries[0].Transfer == nil {
		t.Fatal("actual OP162 omitted scoped transfer", label, page)
	}
	if directory != "" {
		for suffix, data := range map[string][]byte{"request.pb": wire, "response.pb": responseWire} {
			if err := os.WriteFile(filepath.Join(directory, label+"."+suffix), data, 0600); err != nil {
				t.Fatal(err)
			}
		}
		jsonWire, err := (protojson.MarshalOptions{Indent: "  ", UseProtoNames: true}).Marshal(&response)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, label+".response.json"), jsonWire, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return page
}

func exportScopedF8Proof(t *testing.T, l *scopedTransferNativeLab, directory string, metadata appservice.RuntimeEnhancementTransferTrialMetadata) {
	t.Helper()
	if directory == "" {
		return
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	hashes := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(directory, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data)
		hashes[e.Name()] = hex.EncodeToString(digest[:])
	}
	proof := map[string]any{"schema_fingerprint": contractv1.SchemaFingerprint, "original_trial": metadata, "actual_baseline_connections": l.slow.tcpConnects.Load(), "actual_candidate_connections": l.fast.tcpConnects.Load(), "actual_http_requests": l.slow.httpRequests.Load() + l.fast.httpRequests.Load(), "files_sha256": hashes, "proof_scope": "host actual scoped sockets/TUN lifecycle fixture; requested address not proven origin; not Android/direction matrix/ordinary review continuation/20 paired causal effect"}
	data, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "source-and-fixture-proof.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestScopedTransferPublicTypedF8NegativeExporter(t *testing.T) {
	base := os.Getenv("NETPILOT_SCOPED_TRANSFER_F8_FIXTURE_DIR")
	if parallelScopedFixtures() {
		t.Parallel()
	}
	slots := make(chan struct{}, 3)
	for _, scenario := range []string{"source-busy", "source-loss", "trial-refused", "own-timeout", "business-cancel", "actual-fallback", "inconsistent-requested-address"} {
		t.Run(scenario, func(t *testing.T) {
			if runScopedFixtureInChild(t, slots) {
				return
			}
			directory := ""
			if base != "" {
				directory = filepath.Join(base, scenario)
				if err := os.Mkdir(directory, 0700); err != nil {
					t.Fatal("negative exporter requires fresh scenario directory", err)
				}
			}
			l := newScopedTransferNativeLab(t)
			scopedTransferTraceOriginalSelection(t)
			for i := 0; i < 3; i++ {
				l.download(t)
			}
			trial := l.health(t).Trial
			if trial == nil {
				t.Fatal("actual baseline did not qualify original trial")
			}
			before := exportScopedF8Read(t, l, directory, "before")
			switch scenario {
			case "source-busy":
				operations.Lock()
				page := exportScopedF8Read(t, l, directory, "source-busy-unknown")
				operations.Unlock()
				if page.Entries[0].Transfer.Current == nil || page.Entries[0].Transfer.Current.SourceCurrent != nil || page.Entries[0].Transfer.Current.Trial != nil {
					t.Fatal("source busy became known source/zero budget")
				}
				after := exportScopedF8Read(t, l, directory, "source-recovered")
				if before.CacheRevision != after.CacheRevision || before.Entries[0].Transfer.Trial.IdentitySha256 != after.Entries[0].Transfer.Trial.IdentitySha256 || l.fast.tcpConnects.Load() != 0 {
					t.Fatal("pure source read allocated/renewed original trial")
				}
			case "source-loss":
				tunnel.UpdateProxies(tunnel.Proxies(), nil)
				page := exportScopedF8Read(t, l, directory, "source-lost-historical")
				v := page.Entries[0].Transfer
				if v.Current == nil || v.Current.SourceCurrent == nil || *v.Current.SourceCurrent || v.Current.Trial != nil || !v.HistoricalOnly || l.fast.tcpConnects.Load() != 0 {
					t.Fatal("lost source revived current trial/use")
				}
			case "business-cancel":
				scopedMigrationReadmit(t, &l.f)
				l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
				client, ingress := net.Pipe()
				m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: "scope.example", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32709}
				done := make(chan struct{})
				go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
				_ = client.SetDeadline(time.Now().Add(10 * time.Second))
				if _, err := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: scope.example\r\nConnection: close\r\n\r\n"); err != nil {
					_ = client.Close()
					t.Fatal(err)
				}
				response, err := http.ReadResponse(bufio.NewReader(client), nil)
				if err != nil {
					_ = client.Close()
					t.Fatal(err)
				}
				prefix := make([]byte, 1024)
				if _, err = io.ReadFull(response.Body, prefix); err != nil {
					_ = client.Close()
					t.Fatal(err)
				}
				_ = client.Close() // Real application cancellation of returned socket.
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("cancelled actual stream did not close")
				}
				rows := DrainScopedEnhancementTCPOutcomes(64)
				scopedTransferIngestLiveOriginalRows(t, l.learner, rows)
				l.assertActualBudgetRead(t, trial, 1, 0, 2)
				page := exportScopedF8Read(t, l, directory, "actual-business-cancel-partial-not-completion")
				v := page.Entries[0].Transfer
				if v.Withdrawal != nil || v.Current == nil || v.Current.Trial == nil || v.Current.Trial.RemainingConnections == nil || *v.Current.Trial.RemainingConnections != 2 || l.fast.tcpConnects.Load() != 1 || l.fast.httpRequests.Load() != 1 || l.slow.tcpConnects.Load() != 3 {
					t.Fatal("real cancellation invented target failure/replay/completion", v)
				}
			case "actual-fallback":
				// A genuinely failed original pre-business socket is selected by the
				// ordinary native occurrence; the actual alternate alone serves HTTP.
				scopedMigrationReadmit(t, &l.f)
				l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
				// First stop the original exploratory account through an actual
				// own-budget timeout, then restore that same peer's ordinary service.
				// No fixture retires a budget or edits Core authority by hand.
				l.fast.mu.Lock()
				l.fast.beforeTCPReply = func() { time.Sleep(1500 * time.Millisecond) }
				l.fast.mu.Unlock()
				l.download(t)
				l.fast.mu.Lock()
				l.fast.beforeTCPReply = nil
				l.fast.mu.Unlock()
				_ = l.slow.listener.Close()
				rows := l.download(t)
				fallback := false
				for _, w := range rows {
					f := w.Facts()
					if f.Selection != nil && f.Kind == "transport_closed" && f.Selection.ActualAttemptLane == "ordered_prebusiness_fallback" && f.CandidateIdentity != f.Selection.SelectedCandidateIdentity {
						fallback = true
					}
				}
				if !fallback {
					t.Fatal("actual ordinary fallback missing real actor difference")
				}
				exportScopedF8Read(t, l, directory, "actual-original-failed-alternate-returned")
			case "inconsistent-requested-address":
				scopedMigrationReadmit(t, &l.f)
				l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
				l.download(t) // Real candidate sample requesting .10.
				body, _, err := scopedTransferNativeExchangeBudgetDestination(t, "scope.example", 12*time.Second, netip.MustParseAddr("198.51.100.11"))
				if err != nil || sha256.Sum256(body) != sha256.Sum256(l.slow.body) {
					t.Fatal("real changed requested destination body", err)
				}
				rows := DrainScopedEnhancementTCPOutcomes(64)
				scopedTransferIngestLiveOriginalRows(t, l.learner, rows)
				page := exportScopedF8Read(t, l, directory, "inconsistent-actual-requested-address")
				inconsistent := false
				paths := append(page.Entries[0].Transfer.Paths, page.Entries[0].Transfer.ReviewPaths...)
				for _, path := range paths {
					if !path.ConsistentIdentity {
						inconsistent = true
					}
				}
				if !inconsistent {
					t.Fatal("real changing requested address became consistent origin/leaf assertion")
				}
			case "trial-refused", "own-timeout":
				scopedMigrationReadmit(t, &l.f)
				l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
				if scenario == "trial-refused" {
					_ = l.fast.listener.Close()
				} else {
					l.fast.mu.Lock()
					l.fast.beforeTCPReply = func() { time.Sleep(1500 * time.Millisecond) }
					l.fast.mu.Unlock()
				}
				rows := l.download(t)
				failed, restored := false, false
				var failureID string
				var nativeTrace []map[string]any
				for _, w := range rows {
					f := w.Facts()
					nativeTrace = append(nativeTrace, map[string]any{"kind": f.Kind, "error_kind": f.ErrorKind, "attempt_id": f.AttemptID, "actual_candidate_identity": f.CandidateIdentity, "selection": f.Selection, "upload_bytes": f.UploadBytes, "download_bytes": f.DownloadBytes})
					if f.Trial == trial && f.Kind == "adapter_error" {
						if f.Selection == nil || f.Selection.ActualAttemptLane != "trial_candidate" {
							t.Fatal("actual failed trial lost original native selection")
						}
						failed = true
						failureID = f.AttemptID
					}
					if f.Selection != nil && f.Selection.ActualAttemptLane == "trial_restore_baseline" && f.Kind == "transport_closed" {
						restored = true
					}
				}
				if !failed || !restored {
					t.Fatal("actual stop/restored baseline roles missing")
				}
				l.assertActualBudgetRead(t, trial, 1, 0, 0)
				page := exportScopedF8Read(t, l, directory, "actual-stopped-restored-baseline")
				v := page.Entries[0].Transfer
				attemptLinked := false
				for _, a := range v.Adoptions {
					if a.AttemptId == failureID && a.Stage == "adapter_error" && a.Selection != nil && a.Selection.ActualAttemptLane == "trial_candidate" {
						attemptLinked = true
					}
				}
				if !attemptLinked || v.Withdrawal == nil || v.Withdrawal.AttemptId != failureID {
					t.Fatal("public stop silently dropped real original attempt association", failureID, v.Adoptions, v.Withdrawal)
				}
				if directory != "" {
					data, err := json.MarshalIndent(nativeTrace, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					if err = os.WriteFile(filepath.Join(directory, "actual-native-outcome-trace.json"), data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				if v.Withdrawal == nil || v.Current == nil || v.Current.Trial == nil || v.Current.Trial.UsedConnections == nil || *v.Current.Trial.UsedConnections != 1 || v.Current.Trial.RemainingConnections == nil || *v.Current.Trial.RemainingConnections != 0 || v.Current.Trial.Retired == nil || !*v.Current.Trial.Retired {
					t.Fatal("typed stop guessed/missed actual original account", v.Current)
				}
				again := exportScopedF8Read(t, l, directory, "stopped-repeated-read")
				if page.CacheRevision != again.CacheRevision || page.SnapshotId == again.SnapshotId || page.ReadRevision == again.ReadRevision || !proto.Equal(page.Entries[0].Transfer.Trial, again.Entries[0].Transfer.Trial) || !proto.Equal(page.Entries[0].Transfer.Withdrawal, again.Entries[0].Transfer.Withdrawal) || l.fast.tcpConnects.Load() > 1 {
					t.Fatal("reading stopped trial refilled budget/probed")
				}
			}
			exportScopedF8Proof(t, l, directory, trial.Metadata())
		})
	}
}

// Only this fresh test directory receives fixture bytes. The original parser,
// actual public Confirm and real socket/window producer form every result;
// no legacy OP142, serialized trial, fake health or generated authority is used.
func TestScopedTransferPublicTypedF8Exporter(t *testing.T) {
	if runScopedFixtureInChild(t, nil) {
		return
	}
	directory := os.Getenv("NETPILOT_SCOPED_TRANSFER_F8_FIXTURE_DIR")
	if directory != "" {
		if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory {
			t.Fatal("export directory must be a clean absolute path")
		}
		directory = filepath.Join(directory, "normal")
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal("normal export requires a fresh directory, no overwrite", err)
		}
	}
	l := newScopedTransferNativeLab(t)
	for i := 0; i < 3; i++ {
		l.download(t)
		page := exportScopedF8Read(t, l, directory, fmt.Sprintf("baseline-%d", i+1))
		if i < 2 && page.Entries[0].Transfer.Trial != nil {
			t.Fatal("read minted trial before actual independent baseline cohort")
		}
	}
	trial := l.health(t).Trial
	if trial == nil {
		t.Fatal("actual baseline did not issue original Core trial")
	}
	metadata := trial.Metadata()
	before := exportScopedF8Read(t, l, directory, "issued-original-trial")
	repeated := exportScopedF8Read(t, l, directory, "issued-repeated-read")
	if before.CacheRevision != repeated.CacheRevision || before.SnapshotId == repeated.SnapshotId || before.ReadRevision == repeated.ReadRevision || !proto.Equal(before.Entries[0].Transfer.Trial, repeated.Entries[0].Transfer.Trial) || repeated.Entries[0].Transfer.Trial == nil || repeated.Entries[0].Transfer.Trial.IdentitySha256 != metadata.IdentitySHA256 {
		t.Fatal("reading renewed trial or changed stable visible/CAS fence")
	}
	scopedMigrationReadmit(t, &l.f)
	l.collection, l.learner = scopedMigrationRefresh(t, l.f, l.planning, l.collection)
	refreshed := exportScopedF8Read(t, l, directory, "same-source-refreshed-original-trial")
	if refreshed.Entries[0].Transfer.Trial.IdentitySha256 != metadata.IdentitySHA256 || refreshed.Entries[0].Transfer.Trial.IssuedAtUnixMs != metadata.IssuedAtUnixMS || refreshed.Entries[0].Transfer.Trial.ValidUntilUnixMs != metadata.ValidUntilUnixMS {
		t.Fatal("same-source metadata refresh renewed original trial")
	}
	for i := 0; i < 3; i++ {
		l.download(t)
		exportScopedF8Read(t, l, directory, fmt.Sprintf("candidate-%d", i+1))
	}
	l.download(t)
	page := exportScopedF8Read(t, l, directory, "comparison-actual-hot-actor")
	view := page.Entries[0].Transfer
	if view.Current == nil || view.Current.SourceCurrent == nil || !*view.Current.SourceCurrent || view.Current.Trial == nil || view.Current.Trial.UsedConnections == nil || *view.Current.Trial.UsedConnections != 3 || view.Current.Trial.RemainingConnections == nil || *view.Current.Trial.RemainingConnections != 0 {
		t.Fatal("typed public fixture substituted metadata for actual source/account")
	}
	found := false
	for _, a := range view.Adoptions {
		if a.Selection != nil && a.Selection.ComparisonIdentitySha256 != "" {
			if a.Selection.ActualAttemptLane != "rank_selected" || a.CandidateIdentity != a.Selection.SelectedCandidateIdentity || a.Stage != "transport_closed" || len(a.AdapterChain) == 0 || a.DownloadBytes == 0 || a.UploadBytes == 0 {
				t.Fatal("typed fixture invented actual adoption/completion", a)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("typed OP162 lost real comparison actor")
	}
	if directory != "" {
		entries, _ := os.ReadDir(directory)
		hashes := map[string]string{}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(directory, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(data)
			hashes[e.Name()] = hex.EncodeToString(digest[:])
		}
		proof := map[string]any{"schema_fingerprint": contractv1.SchemaFingerprint, "original_trial": metadata, "actual_baseline_connections": l.slow.tcpConnects.Load(), "actual_candidate_connections": l.fast.tcpConnects.Load(), "actual_http_requests": l.slow.httpRequests.Load() + l.fast.httpRequests.Load(), "files_sha256": hashes, "proof_scope": "host actual sockets/private TUN lifecycle fixture; separate shaped origins, not Android/shared-origin causal gain/20 paired/effect or APK proof"}
		data, err := json.MarshalIndent(proof, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(directory, "source-and-fixture-proof.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

package targetlab

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"testing"
	"time"
)

// This uses actual TLS/CONNECT I/O on the one held response. The source flush
// records are not a claim that NetPilot received three passive Native windows.
func TestPhysicalDownloadEarlyProgressOriginalTLSDripsReleaseExactSuffix(t *testing.T) {
	lab, manifest := physicalDownloadTestLabScene(t, PhysicalDownloadEarlyProgressBudget)
	main := manifest.DownloadTargets[0]
	if manifest.DownloadScenario != PhysicalDownloadEarlyProgressBudget || main.Condition != "early_progress_budget" ||
		main.BodyBytes != 1081344 || main.BodySHA256 != "a6e806e7b04f7d732128fb6ada106a98e149f92fada3c89c089b36942bc6c962" ||
		main.ChunkBytes != 16384 || main.DirectChunkDelayUS != 62500 || main.ProxyChunkDelayUS != 125000 ||
		main.HeldPathPrefix != physicalDownloadHeldPrefix || main.HeldBodyBytes != 32 ||
		main.HeldBodySHA256 != "769fd15537f11bab308580b082d760babaef2a61ad19984e5f55f2847de71461" || main.HeldMaxWaitMS != 90000 {
		t.Fatal("new scene changed the frozen body or original held ceiling", main)
	}
	id := "req-" + strings.Repeat("e", 32)
	client := physicalDownloadHTTP(t, manifest, true)
	request, _ := http.NewRequest(http.MethodGet, main.URL+main.HeldPathPrefix+id, nil)
	connections := 0
	var conn net.Conn
	request = request.WithContext(httptrace.WithClientTrace(request.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { connections++; conn = info.Conn }}))
	began := time.Now()
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	u, _ := url.Parse(main.URL)
	if response.StatusCode != http.StatusOK || response.ContentLength != 32 || response.TLS == nil || len(response.TLS.VerifiedChains) == 0 || response.TLS.ServerName != u.Hostname() ||
		response.Header.Get("X-Targetlab-Run-ID") != manifest.RunID || response.Header.Get("X-Targetlab-Request-ID") != id || response.Header.Get("X-Targetlab-Connection-ID") == "" {
		t.Fatal("original verified TLS/response identity missing")
	}
	if lab.ReleasePhysicalDownloadHeld(id) == nil {
		t.Fatal("early release skipped the actual three drips")
	}
	prefix := make([]byte, physicalDownloadHeldDripCount)
	for i := range prefix {
		if _, err := io.ReadFull(response.Body, prefix[i:i+1]); err != nil {
			t.Fatal("real drip absent", i, err)
		}
	}
	if string(prefix) != "hel" || time.Since(began) < 10*time.Second {
		t.Fatal("real sub-64KiB progress was not held for >=10s", string(prefix), time.Since(began))
	}
	until := time.Now().Add(time.Second)
	for lab.ResourceSnapshot()["held_state"] != "waiting" && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	rows := lab.DownloadReceipts()
	if len(rows) != 1 || rows[0].Outcome != "in_progress" || rows[0].WrittenBodyBytes != 3 || len(rows[0].HeldBodyFlushes) != 3 || lab.ResourceSnapshot()["active_download_handlers"] != 1 {
		t.Fatal("original held response did not remain live after actual drips", rows, lab.ResourceSnapshot())
	}
	previous := int64(0)
	for i, flush := range rows[0].HeldBodyFlushes {
		if flush.WrittenBodyBytes != i+1 || flush.SourceElapsedNS-previous < physicalDownloadHeldDripInterval.Nanoseconds() || flush.FlushedAt.IsZero() {
			t.Fatal("source manufactured/missed actual paced flush", flush)
		}
		previous = flush.SourceElapsedNS
	}
	// A caller cannot mutate the internally retained receipt through a snapshot.
	rows[0].HeldBodyFlushes[0].WrittenBodyBytes = 999
	if lab.DownloadReceipts()[0].HeldBodyFlushes[0].WrittenBodyBytes != 1 {
		t.Fatal("source snapshot aliases retained flush facts")
	}
	if err := lab.ReleasePhysicalDownloadHeld(id); err != nil {
		t.Fatal(err)
	}
	if lab.ReleasePhysicalDownloadHeld(id) == nil {
		t.Fatal("duplicate release accepted")
	}
	tail, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	body := append(prefix, tail...)
	if err != nil || len(body) != 32 || hash(body) != main.HeldBodySHA256 || connections != 1 || conn == nil {
		t.Fatal("release did not complete exact remaining body on the original TLS socket", err, len(body), connections)
	}
	closeStarted := time.Now()
	if err := lab.Close(); err != nil || time.Since(closeStarted) > 5*time.Second {
		t.Fatal("original close ceiling", err)
	}
	rows = lab.DownloadReceipts()
	_, proxies := lab.Receipts()
	if len(rows) != 1 || len(proxies) != 1 || rows[0].Outcome != "complete_body_written" || rows[0].WrittenBodyBytes != 32 ||
		rows[0].WrittenBodySHA256 != main.HeldBodySHA256 || rows[0].HeldReleaseState != "released" || len(rows[0].HeldBodyFlushes) != 3 ||
		proxies[0].ConnectionID != response.Header.Get("X-Targetlab-Connection-ID") || rows[0].ConnectionID != proxies[0].ConnectionID ||
		proxies[0].OutboundLocal != rows[0].ObservedPeer || proxies[0].OutboundRemote != rows[0].ObservedLocal ||
		proxies[0].ObservedClient != conn.LocalAddr().String() {
		t.Fatal("original CONNECT/source socket/full body receipt differs", rows, proxies)
	}
	resource := lab.ResourceSnapshot()
	if resource["active_connections"] != 0 || resource["active_download_handlers"] != 0 || resource["close_completed"] != true {
		t.Fatal("owned resources retained", resource)
	}
	t.Logf("actual_TLS_CONNECT=1 original_request=1 actual_body_flushes=%+v final_bytes=32 full_hash=%s exact_suffix=true closed_resources=0; source_only_not_Native_windows", rows[0].HeldBodyFlushes, rows[0].WrittenBodySHA256)
}

func TestPhysicalDownloadEarlyProgressCancelAndCloseInterruptDripWait(t *testing.T) {
	for _, mode := range []string{"client_cancel", "owned_close"} {
		t.Run(mode, func(t *testing.T) {
			lab, manifest := physicalDownloadTestLabScene(t, PhysicalDownloadEarlyProgressBudget)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			main := manifest.DownloadTargets[0]
			id := "req-" + strings.Repeat("d", 32)
			request, _ := http.NewRequestWithContext(ctx, http.MethodGet, main.URL+main.HeldPathPrefix+id, nil)
			response, err := physicalDownloadHTTP(t, manifest, false).Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.TLS == nil || len(response.TLS.VerifiedChains) == 0 {
				t.Fatal("cancel did not cover an actual verified TLS response")
			}
			began := time.Now()
			if mode == "client_cancel" {
				cancel()
				until := time.Now().Add(time.Second)
				for lab.ResourceSnapshot()["active_download_handlers"] != 0 && time.Now().Before(until) {
					time.Sleep(time.Millisecond)
				}
			}
			if err := lab.Close(); err != nil || time.Since(began) > 5*time.Second {
				t.Fatal("drip wait ignored bounded cancellation/close", err)
			}
			rows := lab.DownloadReceipts()
			if len(rows) != 1 || rows[0].Outcome != "held_client_closed" || rows[0].HeldReleaseState != "client_closed" || rows[0].WrittenBodyBytes != 0 || len(rows[0].HeldBodyFlushes) != 0 || lab.ReleasePhysicalDownloadHeld(id) == nil {
				t.Fatal("cancel manufactured progress/completion or left releasable state", rows)
			}
			resource := lab.ResourceSnapshot()
			if resource["active_connections"] != 0 || resource["active_download_handlers"] != 0 || resource["close_completed"] != true {
				t.Fatal("cancel retained owned resources", resource)
			}
		})
	}
}

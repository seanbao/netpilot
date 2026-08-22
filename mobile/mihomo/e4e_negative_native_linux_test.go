//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// These are separate controlled causes, not labels attached to positive data.
// Each engine arm receives the same source pacing and application read pacing.
type e4eNegativeCondition struct {
	SourceChunkDelayUS int64 `json:"source_chunk_delay_us"`
	ClientChunkDelayUS int64 `json:"client_chunk_delay_us"`
	RequireThreeTrials bool  `json:"require_three_trials"`
}

var e4eNegativeConditions = map[string]e4eNegativeCondition{
	"equal_paths":         {SourceChunkDelayUS: 62500, RequireThreeTrials: true},
	"origin_limited":      {SourceChunkDelayUS: 125000, RequireThreeTrials: true},
	"application_limited": {ClientChunkDelayUS: 125000},
}

func TestE4EIndependentNegativeNativeArms(t *testing.T) {
	scenario := os.Getenv("NETPILOT_E4E_NEGATIVE_SCENARIO")
	if _, ok := e4eNegativeConditions[scenario]; !ok {
		t.Fatal("select one frozen equal_paths/origin_limited/application_limited condition")
	}
	runE4EIndependentNativeArms(t, scenario)
}

// Application pacing happens while consuming real bytes, never by padding a
// completed download's elapsed time. The origin and native forwarding still run.
func (lab *measuredTransferLab) readTransferBody(reader io.Reader, large bool) ([]byte, int, int64, error) {
	if !large || lab.clientBodyDelay == 0 {
		body, err := io.ReadAll(reader)
		return body, 0, 0, err
	}
	var body bytes.Buffer
	buffer := make([]byte, 16384)
	pauses, pauseNS := 0, int64(0)
	for {
		n, err := io.ReadFull(reader, buffer)
		body.Write(buffer[:n])
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return body.Bytes(), pauses, pauseNS, nil
		}
		if err != nil {
			return body.Bytes(), pauses, pauseNS, err
		}
		if body.Len() < len(lab.body) {
			started := time.Now()
			time.Sleep(lab.clientBodyDelay)
			pauses++
			pauseNS += time.Since(started).Nanoseconds()
		}
	}
}

func e4eNegativeLearning(t *testing.T, lab *measuredTransferLab, result *e4eArmResult, original string) {
	t.Helper()
	lab.build(t)
	for i := 1; i < 3; i++ {
		r := lab.download(t, "download.example", fmt.Sprintf("learning-baseline-%d", i), true)
		result.Learning = append(result.Learning, r)
		if r.Path != original {
			t.Fatal("negative baseline changed before three observations")
		}
		lab.build(t)
	}
	trialID := ""
	for i := 0; i < 3; i++ {
		plan := lab.targetPlan(t, lab.build(t))
		want, identity := original, ""
		if trial := plan.TransferTrial; trial != nil {
			if trial.MaxNewConnections != 3 || trial.MaxConcurrentConnections != 1 || routePlanPathTag(trial.Candidate) != "DIRECT" {
				t.Fatal("negative control trial escaped the default budget or allowed path")
			}
			want, identity = "DIRECT", trial.IdentitySHA256
			if trialID != "" && trialID != identity {
				t.Fatal("negative control reopened its trial budget")
			}
			trialID = identity
			candidate := trial.Candidate
			result.TrialCandidate = &candidate
		}
		r := lab.download(t, "download.example", fmt.Sprintf("learning-comparison-%d", i), true)
		result.Learning = append(result.Learning, r)
		last := lab.accepted[len(lab.accepted)-1]
		if r.Path != want || last.TransferTrialIdentitySHA256 != identity {
			t.Fatal("negative comparison path/receipt mismatch")
		}
		if identity != "" {
			result.TrialIDs = append(result.TrialIDs, identity)
		}
		after := lab.targetPlan(t, lab.build(t))
		if routePlanPathTag(after.Plan.Primary) != original || after.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
			t.Fatal("non-path limitation created a false speed preference")
		}
	}
	if result.NegativeCondition.RequireThreeTrials && len(result.TrialIDs) != 3 {
		t.Fatal("equal/origin control must compare three actual candidate downloads")
	}
	if len(result.TrialIDs) > 3 {
		t.Fatal("negative condition exceeded bounded trial downloads")
	}
}

func e4eCheckNegativeMedians(t *testing.T, medians map[string]map[string]float64, maximumDeviation, maximumRegression int) {
	t.Helper()
	for _, phase := range []string{"cold_ms", "warm_ms"} {
		reference := medians["raw_direct"][phase]
		if reference <= 0 {
			t.Fatal("negative calibration has no complete resource duration")
		}
		for _, arm := range []string{"original_yaml", "native_fallback", "native_direct", "default_netpilot"} {
			if 100*math.Abs(medians[arm][phase]-reference)/reference > float64(maximumDeviation) {
				t.Fatalf("%s %s did not preserve the frozen equivalent-throughput condition", arm, phase)
			}
		}
	}
	for _, baseline := range []string{"original_yaml", "native_fallback"} {
		before, after := medians[baseline]["warm_ms"], medians["default_netpilot"]["warm_ms"]
		if 100*(after-before)/before > float64(maximumRegression) {
			t.Fatal("negative condition regressed against its independent baseline", baseline)
		}
	}
}

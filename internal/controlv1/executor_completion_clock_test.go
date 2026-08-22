package controlv1

import (
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

func TestExecutorCompletionClockIsReadAfterDispatchWithoutDeadlineRenewal(t *testing.T) {
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	start := time.Now()
	finish := start.Add(8 * time.Millisecond)
	calls := 0
	e := &Executor{Service: svc, Now: func() time.Time {
		calls++
		if calls == 1 {
			return start
		}
		return finish
	}}
	q := coreReadEnvelopeForTest(start, "actual-completion", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ListProfiles{ListProfiles: &pb.ListProfilesRequest{}}})
	r := executeEnvelopeForTest(t, e, q)
	if r.GetError() != nil || r.GetCompletedUnixMs() != finish.UnixMilli() || calls != 2 || q.GetDeadlineUnixMs() != start.Add(time.Minute).UnixMilli() {
		t.Fatal("response used start time or rewrote the caller deadline", r, calls)
	}
}

func TestExecutorCompletionClockRegressionCannotReturnFalseCurrentSuccess(t *testing.T) {
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	start := time.Now()
	calls := 0
	e := &Executor{Service: svc, Now: func() time.Time {
		calls++
		if calls == 1 {
			return start
		}
		return start.Add(-time.Millisecond)
	}}
	q := coreReadEnvelopeForTest(start, "regressed-completion", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ListProfiles{ListProfiles: &pb.ListProfilesRequest{}}})
	r := executeEnvelopeForTest(t, e, q)
	if r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE || r.GetExecute() != nil || r.GetCompletedUnixMs() != start.UnixMilli() {
		t.Fatal("regressed completion clock returned a successful current result", r)
	}
}

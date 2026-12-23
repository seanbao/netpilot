package tunnel

import (
	"context"
	"testing"
	"time"
)

func TestScopedValidationContextPreservesOwnerAndBounds(t *testing.T) {
	input, done := scopedSourceCheckContext(context.Background())
	defer done()
	if scopedBoundedSourceCheck(input) {
		t.Fatal("ordinary read opted into waiting")
	}
	outer, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	child, release := scopedValidationContext(outer)
	if child != outer {
		t.Fatal("nested read registered a new lifetime")
	}
	release()
	if outer.Err() != nil {
		t.Fatal("nested check cancelled its owner")
	}
	cancel()
	if child.Err() != context.Canceled {
		t.Fatal("lost parent cancellation")
	}
	long, parentDone := context.WithTimeout(context.Background(), time.Second)
	defer parentDone()
	limited, finish := scopedValidationContext(long)
	deadline, ok := limited.Deadline()
	if !ok || time.Until(deadline) > MaxRouteScopedValidationDuration {
		t.Fatal("missing admission cap")
	}
	finish()
	if limited.Err() != context.Canceled || long.Err() != nil {
		t.Fatal("wrong cancellation scope")
	}
}

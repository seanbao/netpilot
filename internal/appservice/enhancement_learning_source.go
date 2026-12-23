package appservice

import (
	"context"
	"time"
)

// One control operation shares one source-check allowance across its full
// batch, including both sides of each durable write. Only a caller that
// already supplied a deadline may let the native source reader wait for its
// own busy lock. A context created inside Ingest cannot opt in by itself.
type learningSourceChecks struct {
	parent context.Context
	left   time.Duration
}

func newLearningSourceChecks(parent context.Context) learningSourceChecks {
	checks := learningSourceChecks{parent: parent}
	if _, bounded := parent.Deadline(); bounded {
		checks.left = runtimeEnhancementExecutionCheckBudget
	}
	return checks
}

func (s *learningSourceChecks) check(verify func(context.Context) bool) bool {
	if s.parent.Err() != nil {
		return false
	}
	// After spending the allowance keep all normal one-shot checks. Do not
	// create a near-zero timer on the last row of a busy batch.
	if s.left < time.Millisecond {
		return verify(context.Background()) && s.parent.Err() == nil
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(s.parent, s.left)
	defer cancel()
	current := verify(ctx)
	s.left -= time.Since(start)
	return current && ctx.Err() == nil
}

func (s *learningSourceChecks) collectionCurrent(c *RuntimeEnhancementExecutionCollection) bool {
	return s.check(func(ctx context.Context) bool {
		current, _ := c.CurrentWithContext(ctx)
		return current
	})
}

func (s *learningSourceChecks) witnessCurrent(w RuntimeEnhancementTargetOutcomeWitness) bool {
	return s.check(func(ctx context.Context) bool {
		return enhancementLearningWitnessCurrentWithContext(ctx, w)
	})
}

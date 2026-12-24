package appservice

import (
	"sync/atomic"

	"github.com/seanbao/netpilot/internal/routing"
)

// Never embedded in NetworkContext, an execution lease or an authority key.
// No raw addresses cross JNI.
type learningEnvironment struct {
	generation, revision uint64
	strict, similarity   string
}

var currentLearningEnvironment atomic.Pointer[learningEnvironment]

func ObserveLearningEnvironment(generation, revision int64, strict, similarity string) {
	if generation <= 0 || revision <= 0 || strict != "" && !validConfigurationRevision(strict) ||
		similarity != "" && !validConfigurationRevision(similarity) {
		return
	}
	// Android assigns generations process-wide, but restarts revisions per owner.
	// Calls leave the host lock before crossing JNI and may arrive out of order.
	// Keep the high-water mark even when a newer callback clears the hint.
	next := &learningEnvironment{uint64(generation), uint64(revision), strict, similarity}
	for {
		prior := currentLearningEnvironment.Load()
		if prior != nil && (next.generation < prior.generation ||
			next.generation == prior.generation && next.revision <= prior.revision) {
			return
		}
		if currentLearningEnvironment.CompareAndSwap(prior, next) {
			return
		}
	}
}

func environmentFor(n routing.NetworkContext) string {
	v := currentLearningEnvironment.Load()
	if v == nil || v.generation != n.AndroidNetworkGeneration || v.revision != n.Generation ||
		v.strict != n.StableUnderlaySHA256 {
		return ""
	}
	return v.similarity
}

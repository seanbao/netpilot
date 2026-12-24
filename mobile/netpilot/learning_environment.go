package netpilot

import "github.com/seanbao/netpilot/internal/appservice"

// ObserveLearningEnvironment is diagnostic only. It does not publish a network
// context or grant access to any candidate. Only locally keyed digests cross JNI.
func ObserveLearningEnvironment(generation, revision int64, strict, similarity string) {
	appservice.ObserveLearningEnvironment(generation, revision, strict, similarity)
}

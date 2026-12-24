package appservice

import (
	"sync"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestLearningEnvironmentPublicationOrder(t *testing.T) {
	old := currentLearningEnvironment.Swap(nil)
	t.Cleanup(func() { currentLearningEnvironment.Store(old) })
	strict := speedPriorHash("strict")
	first, second := speedPriorHash("first"), speedPriorHash("second")
	network := routing.NetworkContext{AndroidNetworkGeneration: 7, Generation: 3, StableUnderlaySHA256: strict}
	check := func(n routing.NetworkContext, want string) {
		t.Helper()
		if environmentFor(n) != want {
			t.Fatalf("unexpected hint for owner %d, revision %d", n.AndroidNetworkGeneration, n.Generation)
		}
	}
	check(network, "")
	ObserveLearningEnvironment(7, 3, strict, first)
	ObserveLearningEnvironment(7, 3, strict, first)
	ObserveLearningEnvironment(7, 3, strict, second)
	ObserveLearningEnvironment(7, 2, "", "")
	ObserveLearningEnvironment(6, 99, strict, second)
	ObserveLearningEnvironment(8, 1, "invalid", second)
	ObserveLearningEnvironment(8, 1, strict, "invalid")
	ObserveLearningEnvironment(8, 0, "", "")
	ObserveLearningEnvironment(-1, 1, "", "")
	check(network, first)
	wrongProof := network
	wrongProof.StableUnderlaySHA256 = ""
	check(wrongProof, "")

	ObserveLearningEnvironment(7, 4, "", "")
	ObserveLearningEnvironment(7, 3, strict, first)
	ObserveLearningEnvironment(7, 4, "", second)
	check(network, "")
	network.Generation, network.StableUnderlaySHA256 = 4, ""
	check(network, "")

	ObserveLearningEnvironment(8, 1, "", second)
	ObserveLearningEnvironment(7, 100, "", "")
	network.AndroidNetworkGeneration, network.Generation = 8, 1
	check(network, second)
	ObserveLearningEnvironment(8, 2, strict, first)
	check(network, "")
	network.Generation, network.StableUnderlaySHA256 = 2, strict
	check(network, first)
}

func TestLearningEnvironmentConcurrentPublication(t *testing.T) {
	old := currentLearningEnvironment.Swap(nil)
	t.Cleanup(func() { currentLearningEnvironment.Store(old) })
	start := make(chan struct{})
	var wg sync.WaitGroup
	for generation := int64(1); generation <= 8; generation++ {
		for revision := int64(1); revision <= 32; revision++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				hint := speedPriorHash([2]int64{generation, revision})
				<-start
				ObserveLearningEnvironment(generation, revision, "", hint)
			}()
		}
	}
	close(start)
	wg.Wait()
	newest := routing.NetworkContext{AndroidNetworkGeneration: 8, Generation: 32}
	if environmentFor(newest) != speedPriorHash([2]int64{8, 32}) {
		t.Fatal("a stale JNI callback replaced the newest hint")
	}
}

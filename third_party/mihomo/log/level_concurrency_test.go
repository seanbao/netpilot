package log

import (
	"sync"
	"testing"
)

func TestLogLevelCanChangeWhileHotPathReadersCheckIt(t *testing.T) {
	previous := Level()
	defer SetLevel(previous)
	var workers sync.WaitGroup
	workers.Add(5)
	for worker := 0; worker < 5; worker++ {
		go func(worker int) {
			defer workers.Done()
			for i := 0; i < 1000; i++ {
				if worker == 0 {
					SetLevel(LogLevel(i % 5))
				}
				if got := Level(); got < DEBUG || got > SILENT {
					t.Errorf("invalid observed level: %v", got)
				}
			}
		}(worker)
	}
	workers.Wait()
}

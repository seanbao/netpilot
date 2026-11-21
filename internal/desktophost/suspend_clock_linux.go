//go:build linux && !android

package desktophost

import (
	"time"

	"golang.org/x/sys/unix"
)

func suspendClocks() (boot, monotonic time.Duration, ok bool) {
	var before, sample, after unix.Timespec
	if unix.ClockGettime(unix.CLOCK_MONOTONIC, &before) != nil ||
		unix.ClockGettime(unix.CLOCK_BOOTTIME, &sample) != nil ||
		unix.ClockGettime(unix.CLOCK_MONOTONIC, &after) != nil {
		return 0, 0, false
	}
	// Discard a pair if the thread was descheduled between its reads.
	span := time.Duration(after.Nano() - before.Nano())
	if span > time.Millisecond {
		return 0, 0, false
	}
	return time.Duration(sample.Nano()), time.Duration(before.Nano()) + span/2, true
}

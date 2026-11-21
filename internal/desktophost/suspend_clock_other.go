//go:build !linux

package desktophost

import "time"

// Windows receives resume notifications from the runner.
func suspendClocks() (boot, monotonic time.Duration, ok bool) { return 0, 0, false }

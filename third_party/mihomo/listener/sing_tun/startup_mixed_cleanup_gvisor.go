//go:build with_gvisor

package sing_tun

import tun "github.com/metacubex/sing-tun"

// Pinned Mixed.Close skips System.Close while the gVisor stack is still nil.
// Retire actual System listeners only after a gated Start failure, before the
// factory's ordinary full Close. Successful/generic stacks are unchanged.
func closeFailedGatedStackSystem(stack tun.Stack) error {
	if mixed, ok := stack.(*tun.Mixed); ok && mixed.System != nil {
		return mixed.System.Close()
	}
	return nil
}

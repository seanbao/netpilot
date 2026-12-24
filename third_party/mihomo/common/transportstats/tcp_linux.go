package transportstats

import (
	"net"
	"time"

	"golang.org/x/sys/unix"
)

// The descriptor belongs to Go for the duration of Control only. Never use
// File (which duplicates it) and never change deadlines or socket options.
func tcpInfo(c *net.TCPConn) (reading, bool) {
	rc, err := c.SyscallConn()
	if err != nil {
		return reading{}, false
	}
	var info *unix.TCPInfo
	var opErr error
	if err = rc.Control(func(fd uintptr) {
		info, opErr = unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
	}); err != nil || opErr != nil || info == nil || info.Rtt == 0 {
		return reading{}, false
	}
	return reading{rtt: time.Duration(info.Rtt) * time.Microsecond,
		deviation: time.Duration(info.Rttvar) * time.Microsecond, minimum: time.Duration(info.Min_rtt) * time.Microsecond,
		sent: uint64(info.Segs_out), retransmitted: uint64(info.Total_retrans), window: info.Snd_cwnd,
		// TCP_CA_CWR, TCP_CA_Recovery or TCP_CA_Loss. Disorder alone can be reordering.
		congested: info.Ca_state >= 2 && info.Ca_state <= 4}, true
}

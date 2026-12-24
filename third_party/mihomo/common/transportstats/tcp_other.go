//go:build !linux

package transportstats

import "net"

func tcpInfo(*net.TCPConn) (reading, bool) { return reading{}, false }

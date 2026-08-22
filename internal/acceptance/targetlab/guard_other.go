//go:build !linux

package targetlab

import (
	"fmt"
	"net"
	"os"
)

func reserveRefusedPort(net.IP) (*os.File, int, error) {
	return nil, 0, fmt.Errorf("targetlab refused-port fixture requires Linux")
}

func reserveRefusedPortAt(ip net.IP, port int) (*os.File, int, error) {
	if port != 0 {
		return nil, 0, fmt.Errorf("stable refusal fixture requires Linux")
	}
	return reserveRefusedPort(ip)
}

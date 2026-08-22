//go:build linux

package targetlab

import (
	"fmt"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// reserveRefusedPort owns a TCP port without listening. The kernel rejects SYNs;
// a post-accept reset would falsely count as a successful dial in a fallback test.
func reserveRefusedPort(ip net.IP) (*os.File, int, error) {
	return reserveRefusedPortAt(ip, 0)
}

func reserveRefusedPortAt(ip net.IP, port int) (*os.File, int, error) {
	if port < 0 || port > 65535 {
		return nil, 0, fmt.Errorf("invalid refusal port")
	}
	family := unix.AF_INET
	if ip.To4() == nil {
		if ip.To16() == nil {
			return nil, 0, fmt.Errorf("invalid IP")
		}
		family = unix.AF_INET6
	}
	fd, err := unix.Socket(family, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, unix.IPPROTO_TCP)
	if err != nil {
		return nil, 0, err
	}
	file := os.NewFile(uintptr(fd), "targetlab-refused-port")
	var addr unix.Sockaddr
	if family == unix.AF_INET {
		v := &unix.SockaddrInet4{Port: port}
		copy(v.Addr[:], ip.To4())
		addr = v
	} else {
		v := &unix.SockaddrInet6{Port: port}
		copy(v.Addr[:], ip.To16())
		addr = v
		if err = unix.SetsockoptInt(fd, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, 1); err != nil {
			file.Close()
			return nil, 0, err
		}
	}
	if err = unix.Bind(fd, addr); err != nil {
		file.Close()
		return nil, 0, err
	}
	bound, err := unix.Getsockname(fd)
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	switch v := bound.(type) {
	case *unix.SockaddrInet4:
		return file, v.Port, nil
	case *unix.SockaddrInet6:
		return file, v.Port, nil
	}
	file.Close()
	return nil, 0, fmt.Errorf("unsupported socket family")
}

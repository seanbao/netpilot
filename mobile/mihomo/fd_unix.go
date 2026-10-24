//go:build !windows

package mihomo

import "golang.org/x/sys/unix"

const lanAddressInUse = unix.EADDRINUSE

func duplicateTunFileDescriptor(fd int32) (int, error) {
	// Mihomo uses zero as the sentinel for "open a new TUN". F_DUPFD_CLOEXEC
	// both transfers a close-on-exec duplicate and guarantees a descriptor >= 3
	// even when one of the process standard descriptors was closed.
	return unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 3)
}

func closeFileDescriptor(fd int) error {
	return unix.Close(fd)
}

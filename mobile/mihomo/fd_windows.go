//go:build windows

package mihomo

import (
	"errors"

	"golang.org/x/sys/windows"
)

const lanAddressInUse = windows.WSAEADDRINUSE

func duplicateTunFileDescriptor(int32) (int, error) {
	return -1, errors.New("Android TUN descriptors are unavailable on Windows")
}

func closeFileDescriptor(int) error {
	return nil
}

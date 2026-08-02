//go:build windows

package mihomo

import "errors"

func duplicateTunFileDescriptor(int32) (int, error) {
	return -1, errors.New("Android TUN descriptors are unavailable on Windows")
}

func closeFileDescriptor(int) error {
	return nil
}

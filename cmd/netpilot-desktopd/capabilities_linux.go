//go:build linux && !android && !cgo

package main

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Linux capabilities belong to threads. Apply both changes across the Go
// runtime before the host starts workers or launches desktop programs.
func init() {
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capget(&header, &data[0]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(126)
	}
	if data[0].Inheritable|data[1].Inheritable == 0 {
		return // Ambient capabilities are a subset of inheritable capabilities.
	}
	data[0].Inheritable, data[1].Inheritable = 0, 0
	_, _, err := syscall.AllThreadsSyscall6(unix.SYS_PRCTL, unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0, 0)
	if err == 0 {
		_, _, err = syscall.AllThreadsSyscall(unix.SYS_CAPSET, uintptr(unsafe.Pointer(&header)), uintptr(unsafe.Pointer(&data[0])), 0)
	}
	runtime.KeepAlive(&header)
	runtime.KeepAlive(&data)
	if err != 0 {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(126)
	}
}

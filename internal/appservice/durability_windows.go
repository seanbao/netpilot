package appservice

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// The writable staging handle is flushed before replaceFile. Windows does not
// support FlushFileBuffers on the read-only handle returned by os.Open(dir).
func syncDirectory(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return &os.PathError{Op: "sync directory", Path: path, Err: syscall.ENOTDIR}
	}
	return nil
}

func replaceFile(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

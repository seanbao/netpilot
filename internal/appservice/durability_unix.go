//go:build !windows

package appservice

import (
	"errors"
	"os"
)

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func replaceFile(from, to string) error {
	return os.Rename(from, to)
}

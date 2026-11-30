package sysutil

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func openResourceFile(path string) (*os.File, error) {
	pointer, err := windows.UTF16PtrFromString(nativeWindowsPath(path))
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(pointer, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}
func lockResourceFile(file *os.File) error {
	var overlap windows.Overlapped
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &overlap)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrResourceBusy
	}
	return err
}

// Move the name away while the lease is still locked. A Windows deletion can
// otherwise keep the original pathname inaccessible until every contender has
// closed its handle, including contenders that opened it before the deletion.
func retireResourceFile(path string) (string, error) {
	staging, err := os.CreateTemp(filepath.Dir(path), ".nido-retired-lease-*")
	if err != nil {
		return "", err
	}
	retired := staging.Name()
	if err := staging.Close(); err != nil {
		return "", errors.Join(err, os.Remove(retired))
	}
	if err := os.Rename(path, retired); err != nil {
		return "", errors.Join(err, os.Remove(retired))
	}
	return retired, nil
}

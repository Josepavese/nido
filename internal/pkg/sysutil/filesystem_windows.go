package sysutil

import (
	"fmt"
	"math"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// AvailableBytes reports the filesystem capacity currently available to an
// unprivileged writer at path. This is a preflight observation, not a
// reservation: another writer can consume the space before it is used.
func AvailableBytes(path string) (int64, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, fmt.Errorf("read available space for %s: %w", path, err)
	}
	var available uint64
	if err := windows.GetDiskFreeSpaceEx(pointer, &available, nil, nil); err != nil {
		return 0, fmt.Errorf("read available space for %s: %w", path, err)
	}
	if available > math.MaxInt64 {
		return math.MaxInt64, nil
	}
	return int64(available), nil
}

// AllocatedBytes reports the host space physically allocated to a regular
// file. AllocationSize from FILE_STANDARD_INFO accounts for sparse files and
// compression on NTFS, so reclaim comparisons see real host blocks rather than
// the logical QCOW2 size.
func AllocatedBytes(path string) (int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	info := fileStandardInfo{}
	if err := windows.GetFileInformationByHandleEx(windows.Handle(file.Fd()), windows.FileStandardInfo,
		(*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		// Allocation size is unavailable on some filesystems; the logical size
		// is the conservative fallback.
		stat, statErr := file.Stat()
		if statErr != nil {
			return 0, statErr
		}
		return stat.Size(), nil
	}
	if info.AllocationSize > math.MaxInt64 {
		return math.MaxInt64, nil
	}
	return int64(info.AllocationSize), nil
}

// fileStandardInfo mirrors FILE_STANDARD_INFO; its Go layout and size (24
// bytes) match the Windows structure used by GetFileInformationByHandleEx.
type fileStandardInfo struct {
	AllocationSize uint64
	EndOfFile      uint64
	NumberOfLinks  uint32
	DeletePending  uint8
	Directory      uint8
}

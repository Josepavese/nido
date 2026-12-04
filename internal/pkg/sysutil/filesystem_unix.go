//go:build !windows

package sysutil

import (
	"fmt"
	"math"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// AvailableBytes reports the filesystem capacity currently available to an
// unprivileged writer at path. This is a preflight observation, not a
// reservation: another writer can consume the space before it is used.
func AvailableBytes(path string) (int64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return 0, fmt.Errorf("read available space for %s: %w", path, err)
	}
	if stat.Bavail > math.MaxInt64 {
		return math.MaxInt64, nil
	}
	available := uint64(stat.Bavail) * uint64(stat.Bsize)
	if available > math.MaxInt64 {
		return math.MaxInt64, nil
	}
	return int64(available), nil
}

// AllocatedBytes reports the host blocks physically allocated to a regular
// file. Sparse files and copy-on-write images can be much smaller than their
// logical size, so reclaim accounting must use this value rather than Size.
func AllocatedBytes(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), nil
	}
	allocated := uint64(stat.Blocks) * 512
	if allocated > math.MaxInt64 {
		return math.MaxInt64, nil
	}
	return int64(allocated), nil
}

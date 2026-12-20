//go:build !windows

package aidros

import "syscall"

func diskFreeAt(dir string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return -1
	}
	free := uint64(st.Bavail) * uint64(st.Bsize)
	if free > 1<<62 {
		return -1
	}
	return int64(free)
}

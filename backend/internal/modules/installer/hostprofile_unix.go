//go:build unix

package installer

import "golang.org/x/sys/unix"

func readDiskFreeBytes(path string) int64 {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0
	}
	if st.Bsize <= 0 {
		return 0
	}
	return safeUint64ProductToInt64(st.Bavail, uint64(st.Bsize))
}

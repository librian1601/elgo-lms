//go:build !unix

package installer

func readDiskFreeBytes(string) int64 {
	return 0
}

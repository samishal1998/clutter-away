//go:build unix

package scan

import (
	"io/fs"
	"syscall"
)

type inode struct{ dev, ino uint64 }

func diskUsage(fi fs.FileInfo, seen map[inode]bool) int64 {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fi.Size()
	}
	if st.Nlink > 1 && !fi.IsDir() {
		k := inode{uint64(st.Dev), uint64(st.Ino)}
		if seen[k] {
			return 0
		}
		seen[k] = true
	}
	return int64(st.Blocks) * 512
}

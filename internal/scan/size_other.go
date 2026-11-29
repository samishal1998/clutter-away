//go:build !unix

package scan

import "io/fs"

type inode struct{}

func diskUsage(fi fs.FileInfo, _ map[inode]bool) int64 { return fi.Size() }

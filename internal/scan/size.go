package scan

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
)

type usage struct {
	bytes     int64
	files     int
	nestedGit bool // a .git entry somewhere below: a repo we must not wipe blindly
}

// measure walks path without following symlinks and sums on-disk usage.
// Hard-linked files are counted once.
func measure(ctx context.Context, path string, isDir bool) usage {
	var u usage
	seen := map[inode]bool{}
	if !isDir {
		if fi, err := os.Lstat(path); err == nil {
			u.bytes = diskUsage(fi, seen)
			u.files = 1
		}
		return u
	}
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped, not fatal
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.Name() == ".git" && p != path {
			u.nestedGit = true
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		u.bytes += diskUsage(fi, seen)
		if !d.IsDir() {
			u.files++
		}
		return nil
	})
	return u
}

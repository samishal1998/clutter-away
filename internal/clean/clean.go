// Package clean deletes artifacts, re-verifying each one against the file
// system and git immediately before removal.
package clean

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/samishal1998/clutter-away/internal/gitinfo"
	"github.com/samishal1998/clutter-away/internal/model"
)

type Outcome struct {
	Artifact *model.Artifact
	Freed    int64
	Err      error // non-nil: skipped or failed
}

type Options struct {
	DryRun   bool
	Progress func(done, total int, o Outcome) // optional
}

var ErrBlocked = errors.New("blocked: contains git-tracked files")

// Run deletes the given artifacts. Blocked artifacts are always refused, and
// every artifact inside a git work tree is re-checked with git right before
// deletion in case something was committed since the scan.
func Run(arts []*model.Artifact, opts Options) []Outcome {
	recheck := gitRecheck(arts)
	out := make([]Outcome, 0, len(arts))
	for i, a := range arts {
		o := Outcome{Artifact: a}
		if err := preflight(a); err != nil {
			o.Err = err
		} else if err := recheck[a]; err != nil {
			o.Err = err
		} else if opts.DryRun {
			o.Freed = a.Size
		} else if err := os.RemoveAll(a.Path); err != nil {
			o.Err = err
		} else {
			o.Freed = a.Size
		}
		out = append(out, o)
		if opts.Progress != nil {
			opts.Progress(i+1, len(arts), o)
		}
	}
	return out
}

func preflight(a *model.Artifact) error {
	if a.Safety == model.Blocked {
		return ErrBlocked
	}
	p := filepath.Clean(a.Path)
	if !filepath.IsAbs(p) || p == "/" || filepath.Dir(p) == p {
		return fmt.Errorf("refusing suspicious path %q", a.Path)
	}
	if filepath.Base(p) != filepath.Base(a.Name) {
		return fmt.Errorf("path %q does not match artifact %q", p, a.Name)
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return fmt.Errorf("no longer exists")
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("became a symlink; refusing")
	}
	if fi.IsDir() != a.IsDir {
		return fmt.Errorf("type changed since scan")
	}
	return nil
}

// gitRecheck groups artifacts by work tree and asks git again.
func gitRecheck(arts []*model.Artifact) map[*model.Artifact]error {
	res := map[*model.Artifact]error{}
	if !gitinfo.Available() {
		return res
	}
	byRoot := map[string][]*model.Artifact{}
	for _, a := range arts {
		if root := gitinfo.FindWorktreeRoot(filepath.Dir(a.Path)); root != "" {
			byRoot[root] = append(byRoot[root], a)
		}
	}
	for root, group := range byRoot {
		paths := make([]string, len(group))
		dirs := make([]bool, len(group))
		for i, a := range group {
			paths[i], dirs[i] = a.Path, a.IsDir
		}
		for i, v := range gitinfo.Check(root, paths, dirs) {
			a := group[i]
			switch {
			case v.Tracked > 0:
				res[a] = ErrBlocked
			case v.Err != nil:
				res[a] = fmt.Errorf("git re-check failed: %w", v.Err)
			case a.Safety == model.Safe && !v.Ignored:
				res[a] = fmt.Errorf("no longer gitignored since scan; re-scan")
			}
		}
	}
	return res
}

// Selectable returns the artifacts a non-interactive clean should act on.
func Selectable(arts []*model.Artifact, includeCaution bool, minSize int64) []*model.Artifact {
	var out []*model.Artifact
	for _, a := range arts {
		if a.Size < minSize {
			continue
		}
		if a.Safety == model.Safe || (includeCaution && a.Safety == model.Caution) {
			out = append(out, a)
		}
	}
	return out
}

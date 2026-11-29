// Package model holds the data types shared by the scanner, the cleaner,
// the CLI and the TUI.
package model

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Ecosystem identifies a language / toolchain family.
type Ecosystem string

const (
	Node Ecosystem = "node"
	Rust Ecosystem = "rust"
)

// Safety says whether an artifact may be deleted.
type Safety int

const (
	// Safe: regenerable and either gitignored or outside git entirely.
	// Selected by default.
	Safe Safety = iota
	// Caution: probably clutter, but git does not confirm it (untracked and
	// not ignored, or an ambiguous name like dist/ outside a repo). Never
	// selected by default; the user must opt in.
	Caution
	// Blocked: git tracks files inside it. It is part of the project, not
	// clutter, and is never deleted.
	Blocked
)

func (s Safety) String() string {
	switch s {
	case Safe:
		return "safe"
	case Caution:
		return "caution"
	case Blocked:
		return "blocked"
	}
	return "unknown"
}

// Confidence is how sure we are, from the name and contents alone, that a
// path is a build artifact. Git status can only lower the final safety.
type Confidence int

const (
	// Strong: unambiguous (node_modules, a cargo target dir with CACHEDIR.TAG).
	Strong Confidence = iota
	// Weak: conventional but ambiguous (dist, build, out, coverage). Only safe
	// when git confirms it is ignored.
	Weak
)

// Artifact is a deletable build output or cache belonging to a project.
type Artifact struct {
	Path       string // absolute
	Name       string // path relative to the project, e.g. "node_modules"
	Ecosystem  Ecosystem
	IsDir      bool
	Confidence Confidence
	Size       int64 // bytes on disk
	Safety     Safety
	Reason     string // human explanation of Safety
	Regenerate string // command that rebuilds it, e.g. "pnpm install"
}

// Project is a directory containing a recognised manifest.
type Project struct {
	Path       string
	Name       string
	Ecosystems []Ecosystem
	Manager    string // npm, pnpm, yarn, bun, cargo, ...
	Artifacts  []*Artifact
	Worktree   *Worktree // nil if not inside a git work tree
}

func (p *Project) Size() int64 {
	var n int64
	for _, a := range p.Artifacts {
		n += a.Size
	}
	return n
}

// SizeBySafety sums artifact sizes with the given safety.
func (p *Project) SizeBySafety(s Safety) int64 {
	var n int64
	for _, a := range p.Artifacts {
		if a.Safety == s {
			n += a.Size
		}
	}
	return n
}

func (p *Project) Label() string {
	eco := make([]string, len(p.Ecosystems))
	for i, e := range p.Ecosystems {
		eco[i] = string(e)
	}
	l := strings.Join(eco, "+")
	if p.Manager != "" && p.Manager != "cargo" {
		l += "·" + p.Manager
	}
	return l
}

// GitStatus summarises `git status` for one work tree.
type GitStatus struct {
	Staged      int
	Unstaged    int
	Untracked   int
	Conflicted  int
	Ahead       int
	Behind      int
	HasUpstream bool
	Err         string
}

// Clean means nothing is staged, modified, untracked or conflicted.
func (s GitStatus) Clean() bool {
	return s.Err == "" && s.Staged == 0 && s.Unstaged == 0 && s.Untracked == 0 && s.Conflicted == 0
}

func (s GitStatus) Summary() string {
	if s.Err != "" {
		return "git error: " + s.Err
	}
	var parts []string
	if s.Conflicted > 0 {
		parts = append(parts, fmt.Sprintf("%d conflicted", s.Conflicted))
	}
	if s.Staged > 0 {
		parts = append(parts, fmt.Sprintf("%d staged", s.Staged))
	}
	if s.Unstaged > 0 {
		parts = append(parts, fmt.Sprintf("%d unstaged", s.Unstaged))
	}
	if s.Untracked > 0 {
		parts = append(parts, fmt.Sprintf("%d untracked", s.Untracked))
	}
	if len(parts) == 0 {
		parts = append(parts, "clean")
	}
	if s.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", s.Ahead))
	}
	if s.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", s.Behind))
	}
	return strings.Join(parts, " · ")
}

// Worktree is one checkout of a repository.
type Worktree struct {
	Path     string
	Branch   string // empty when detached
	Head     string // short sha
	Main     bool   // the primary work tree (not a linked `git worktree add`)
	Status   GitStatus
	Repo     *Repo
	Projects []*Project
}

func (w *Worktree) Label() string {
	if w.Branch != "" {
		return w.Branch
	}
	if w.Head != "" {
		return "detached@" + w.Head
	}
	return filepath.Base(w.Path)
}

// Repo groups every work tree that shares one git common dir.
type Repo struct {
	CommonDir string
	Name      string
	Remote    string // origin URL, shortened for display
	Worktrees []*Worktree
}

func (r *Repo) Size() int64 {
	var n int64
	for _, w := range r.Worktrees {
		for _, p := range w.Projects {
			n += p.Size()
		}
	}
	return n
}

// Result is the full output of a scan.
type Result struct {
	Roots    []string
	Repos    []*Repo
	Loose    []*Project // projects not inside any git work tree
	Errors   []string
	Projects []*Project // every project, flat
}

func (r *Result) Artifacts() []*Artifact {
	var out []*Artifact
	for _, p := range r.Projects {
		out = append(out, p.Artifacts...)
	}
	return out
}

// HumanSize formats bytes as e.g. "1.4 GB".
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// ParseSize parses "500MB", "1.5G", "200k", "1024".
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	if s == "" {
		return 0, nil
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "IB"), "B")
	mult := int64(1)
	if n := len(s); n > 0 {
		switch s[n-1] {
		case 'K':
			mult = 1 << 10
		case 'M':
			mult = 1 << 20
		case 'G':
			mult = 1 << 30
		case 'T':
			mult = 1 << 40
		}
		if mult > 1 {
			s = s[:n-1]
		}
	}
	var f float64
	if _, err := fmt.Sscanf(s, "%g", &f); err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	return int64(f * float64(mult)), nil
}

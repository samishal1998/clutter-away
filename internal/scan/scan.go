// Package scan discovers projects under one or more roots, groups them by git
// repository and work tree, measures their artifacts and decides which are
// safe to delete.
package scan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/samishal1998/clutter-away/internal/detect"
	"github.com/samishal1998/clutter-away/internal/gitinfo"
	"github.com/samishal1998/clutter-away/internal/model"
)

type Options struct {
	Roots           []string
	MaxDepth        int  // directory levels below each root to search for projects
	FollowWorktrees bool // also scan linked work trees that live outside the roots
	Detectors       []detect.Detector
	Workers         int
	Progress        func(Event) // optional; called from multiple goroutines
}

type Phase int

const (
	PhaseDiscover Phase = iota
	PhaseGit
	PhaseSize
	PhaseDone
)

func (p Phase) String() string {
	return [...]string{"discovering projects", "reading git state", "measuring", "done"}[p]
}

type Event struct {
	Phase    Phase
	Dirs     int64 // directories visited so far
	Projects int
	Done     int
	Total    int
	Current  string
}

type scanner struct {
	opts    Options
	ctx     context.Context
	dirs    atomic.Int64
	visited map[string]bool
	// extraTrees are linked work tree roots learned from `git worktree list`.
	extraTrees []string
	projects   []*model.Project
	errors     []string
	mu         sync.Mutex
}

// Run performs a full scan.
func Run(ctx context.Context, opts Options) (*model.Result, error) {
	if opts.MaxDepth <= 0 {
		opts.MaxDepth = 6
	}
	if opts.Workers <= 0 {
		opts.Workers = 8
	}
	if opts.Detectors == nil {
		opts.Detectors = detect.All()
	}
	s := &scanner{opts: opts, ctx: ctx, visited: map[string]bool{}}
	res := &model.Result{}

	for _, r := range opts.Roots {
		abs, err := filepath.Abs(r)
		if err == nil {
			abs, err = filepath.EvalSymlinks(abs)
		}
		if err != nil {
			return nil, fmt.Errorf("root %s: %w", r, err)
		}
		if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
			return nil, fmt.Errorf("root %s is not a directory", r)
		}
		res.Roots = append(res.Roots, abs)
		s.walk(abs, 0)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.emit(Event{Phase: PhaseGit, Projects: len(s.projects)})
	repos, loose := s.group()

	// Pull in linked work trees that live outside the scanned roots, so every
	// checkout of a repo is accounted for.
	if opts.FollowWorktrees && gitinfo.Available() {
		for _, repo := range repos {
			s.followWorktrees(repo)
		}
		repos, loose = s.group()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.readGit(repos)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.measureAll()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	sortResult(repos, loose)
	res.Repos = repos
	res.Loose = loose
	res.Projects = s.projects
	res.Errors = s.errors
	s.emit(Event{Phase: PhaseDone, Projects: len(s.projects)})
	return res, nil
}

func (s *scanner) emit(e Event) {
	if s.opts.Progress != nil {
		e.Dirs = s.dirs.Load()
		s.opts.Progress(e)
	}
}

func (s *scanner) addError(format string, a ...any) {
	s.mu.Lock()
	s.errors = append(s.errors, fmt.Sprintf(format, a...))
	s.mu.Unlock()
}

// walk searches dir for projects, depth-first.
func (s *scanner) walk(dir string, depth int) {
	if s.ctx.Err() != nil || s.visited[dir] {
		return
	}
	s.visited[dir] = true
	if n := s.dirs.Add(1); n%250 == 0 {
		s.emit(Event{Phase: PhaseDiscover, Projects: len(s.projects), Current: dir})
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if depth == 0 {
			s.addError("read %s: %v", dir, err)
		}
		return
	}
	d := detect.Dir{Path: dir, Entries: make(map[string]os.DirEntry, len(entries))}
	for _, e := range entries {
		d.Entries[e.Name()] = e
	}

	var p *model.Project
	for _, det := range s.opts.Detectors {
		if !det.Match(d) {
			continue
		}
		mgr, arts := det.Inspect(d)
		if p == nil {
			p = &model.Project{Path: dir, Name: filepath.Base(dir)}
			s.projects = append(s.projects, p)
		}
		p.Ecosystems = append(p.Ecosystems, det.Ecosystem())
		if p.Manager == "" || p.Manager == "cargo" {
			p.Manager = mgr
		}
		p.Artifacts = append(p.Artifacts, arts...)
	}

	if depth >= s.opts.MaxDepth {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || detect.SkipDescend[name] || strings.HasPrefix(name, ".") {
			continue // IsDir is false for symlinks, so links are never followed
		}
		s.walk(filepath.Join(dir, name), depth+1)
	}
}

// group buckets projects into repos → work trees; the rest are loose.
func (s *scanner) group() ([]*model.Repo, []*model.Project) {
	repos := map[string]*model.Repo{}
	trees := map[string]*model.Worktree{}
	var loose []*model.Project
	var order []*model.Repo

	tree := func(root string) *model.Worktree {
		if w, ok := trees[root]; ok {
			return w
		}
		common := gitinfo.CommonDir(root)
		r, ok := repos[common]
		if !ok {
			r = &model.Repo{CommonDir: common, Name: repoName(common, root)}
			repos[common] = r
			order = append(order, r)
		}
		w := &model.Worktree{Path: root, Repo: r}
		r.Worktrees = append(r.Worktrees, w)
		trees[root] = w
		return w
	}

	rootCache := map[string]string{}
	for _, p := range s.projects {
		root, ok := rootCache[p.Path]
		if !ok {
			root = gitinfo.FindWorktreeRoot(p.Path)
			rootCache[p.Path] = root
		}
		if root == "" {
			p.Worktree = nil
			loose = append(loose, p)
			continue
		}
		w := tree(root)
		p.Worktree = w
		w.Projects = append(w.Projects, p)
	}
	// Work trees found via `git worktree list` show up even with no projects,
	// so their git status is still visible.
	for _, root := range s.extraTrees {
		tree(root)
	}
	return order, loose
}

func repoName(commonDir, root string) string {
	// /x/myrepo/.git → myrepo; /x/myrepo.git (bare) → myrepo
	if filepath.Base(commonDir) == ".git" {
		return filepath.Base(filepath.Dir(commonDir))
	}
	if n := strings.TrimSuffix(filepath.Base(commonDir), ".git"); n != "" {
		return n
	}
	return filepath.Base(root)
}

func (s *scanner) followWorktrees(repo *model.Repo) {
	if len(repo.Worktrees) == 0 {
		return
	}
	list, err := gitinfo.Worktrees(repo.Worktrees[0].Path)
	if err != nil {
		s.addError("worktree list %s: %v", repo.Name, err)
		return
	}
	for _, e := range list {
		if e.Bare || e.Prunable {
			continue
		}
		path, err := filepath.EvalSymlinks(e.Path)
		if err != nil {
			continue
		}
		if !s.visited[path] {
			s.walk(path, 0)
		}
		if gitinfo.FindWorktreeRoot(path) == path {
			s.extraTrees = append(s.extraTrees, path)
		}
	}
}

// readGit fills status, branch and remote, then asks git about every artifact.
func (s *scanner) readGit(repos []*model.Repo) {
	var trees []*model.Worktree
	for _, r := range repos {
		for _, w := range r.Worktrees {
			trees = append(trees, w)
		}
	}
	if !gitinfo.Available() {
		for _, w := range trees {
			w.Status.Err = "git not found on PATH"
			for _, p := range w.Projects {
				for _, a := range p.Artifacts {
					classify(a, true, gitinfo.Verdict{Err: fmt.Errorf("git not found")})
				}
			}
		}
		return
	}

	var done atomic.Int32
	s.parallel(len(trees), func(i int) {
		w := trees[i]
		st, head := gitinfo.Status(w.Path)
		w.Status, w.Branch, w.Head = st, head.Branch, head.Oid
		w.Main = isMainWorktree(w)

		var paths []string
		var dirs []bool
		var arts []*model.Artifact
		for _, p := range w.Projects {
			for _, a := range p.Artifacts {
				paths, dirs, arts = append(paths, a.Path), append(dirs, a.IsDir), append(arts, a)
			}
		}
		if len(paths) > 0 {
			for j, v := range gitinfo.Check(w.Path, paths, dirs) {
				classify(arts[j], true, v)
			}
		}
		s.emit(Event{Phase: PhaseGit, Done: int(done.Add(1)), Total: len(trees), Current: w.Path})
	})
	for _, r := range repos {
		if len(r.Worktrees) > 0 {
			r.Remote = gitinfo.Remote(r.Worktrees[0].Path)
		}
	}
}

func isMainWorktree(w *model.Worktree) bool {
	fi, err := os.Lstat(filepath.Join(w.Path, ".git"))
	return err == nil && fi.IsDir()
}

// measureAll sizes every artifact in parallel and classifies loose ones.
func (s *scanner) measureAll() {
	var arts []*model.Artifact
	for _, p := range s.projects {
		p.Artifacts = dropNested(p.Artifacts)
		if p.Worktree == nil {
			for _, a := range p.Artifacts {
				classify(a, false, gitinfo.Verdict{})
			}
		}
		arts = append(arts, p.Artifacts...)
	}
	// Artifacts nested inside another project's artifact are double counted.
	arts = dedupeAcross(s.projects, arts)

	var done atomic.Int32
	total := len(arts)
	s.parallel(total, func(i int) {
		a := arts[i]
		u := measure(s.ctx, a.Path, a.IsDir)
		a.Size = u.bytes
		if u.nestedGit && a.Safety == model.Safe {
			a.Safety = model.Caution
			a.Reason = "contains a nested git repository — may hold unpushed work"
		}
		s.emit(Event{Phase: PhaseSize, Done: int(done.Add(1)), Total: total, Current: a.Path})
	})
}

// classify turns git's verdict into a safety level. This is the core policy:
// tracked content is never clutter; only git-ignored paths (or unambiguous
// artifacts outside any repo) are safe by default.
func classify(a *model.Artifact, inGit bool, v gitinfo.Verdict) {
	switch {
	case v.Tracked > 0:
		a.Safety = model.Blocked
		a.Reason = fmt.Sprintf("git tracks %d file(s) inside — part of the project, not clutter", v.Tracked)
	case inGit && v.Err != nil:
		a.Safety = model.Caution
		a.Reason = "could not verify with git: " + v.Err.Error()
	case inGit && v.Ignored:
		a.Safety = model.Safe
		a.Reason = "gitignored, regenerable"
	case inGit:
		a.Safety = model.Caution
		a.Reason = "untracked but NOT gitignored — shows in git status, may be work you meant to commit"
	case a.Confidence == model.Strong:
		a.Safety = model.Safe
		a.Reason = "not in a git repo; unambiguous build artifact"
	default:
		a.Safety = model.Caution
		a.Reason = "not in a git repo and the name is ambiguous — check before deleting"
	}
}

func isWithin(child, parent string) bool {
	return strings.HasPrefix(child, parent+string(filepath.Separator))
}

func dropNested(arts []*model.Artifact) []*model.Artifact {
	out := arts[:0]
	for _, a := range arts {
		nested := false
		for _, b := range arts {
			if a != b && isWithin(a.Path, b.Path) {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, a)
		}
	}
	return out
}

// dedupeAcross removes artifacts that sit inside another project's artifact
// (e.g. a project discovered inside someone's build/ folder).
func dedupeAcross(projects []*model.Project, all []*model.Artifact) []*model.Artifact {
	var dirs []string
	for _, a := range all {
		if a.IsDir {
			dirs = append(dirs, a.Path)
		}
	}
	inside := func(p string) bool {
		for _, d := range dirs {
			if isWithin(p, d) {
				return true
			}
		}
		return false
	}
	var out []*model.Artifact
	for _, p := range projects {
		kept := p.Artifacts[:0]
		for _, a := range p.Artifacts {
			if !inside(a.Path) {
				kept = append(kept, a)
				out = append(out, a)
			}
		}
		p.Artifacts = kept
	}
	return out
}

func (s *scanner) parallel(n int, fn func(i int)) {
	sem := make(chan struct{}, s.opts.Workers)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		if s.ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer func() { <-sem; wg.Done() }()
			fn(i)
		}(i)
	}
	wg.Wait()
}

func sortResult(repos []*model.Repo, loose []*model.Project) {
	byArt := func(arts []*model.Artifact) {
		sort.SliceStable(arts, func(i, j int) bool { return arts[i].Size > arts[j].Size })
	}
	byProj := func(ps []*model.Project) {
		for _, p := range ps {
			byArt(p.Artifacts)
		}
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].Size() > ps[j].Size() })
	}
	for _, r := range repos {
		for _, w := range r.Worktrees {
			byProj(w.Projects)
		}
		sort.SliceStable(r.Worktrees, func(i, j int) bool {
			if r.Worktrees[i].Main != r.Worktrees[j].Main {
				return r.Worktrees[i].Main
			}
			return r.Worktrees[i].Path < r.Worktrees[j].Path
		})
	}
	sort.SliceStable(repos, func(i, j int) bool { return repos[i].Size() > repos[j].Size() })
	byProj(loose)
}

package tui

import "github.com/samishal1998/clutter-away/internal/model"

type rowKind int

const (
	rowRepo rowKind = iota
	rowLoose
	rowWorktree
	rowProject
	rowArtifact
)

// row is one visible line of the tree.
type row struct {
	kind  rowKind
	depth int
	key   string
	repo  *model.Repo
	wt    *model.Worktree
	proj  *model.Project
	art   *model.Artifact
	arts  []*model.Artifact // every artifact beneath this row
	loose []*model.Project
}

func (r row) expandable() bool { return r.kind != rowArtifact }

func projectVisible(p *model.Project, showEmpty bool) bool {
	return showEmpty || len(p.Artifacts) > 0
}

// A work tree stays visible when dirty, even with nothing to clean, so
// uncommitted work is never out of sight.
func worktreeVisible(w *model.Worktree, showEmpty bool) bool {
	if showEmpty || !w.Status.Clean() || w.Status.Ahead > 0 {
		return true
	}
	for _, p := range w.Projects {
		if projectVisible(p, showEmpty) {
			return true
		}
	}
	return false
}

func worktreeArts(w *model.Worktree) []*model.Artifact {
	var out []*model.Artifact
	for _, p := range w.Projects {
		out = append(out, p.Artifacts...)
	}
	return out
}

// buildRows flattens the result into visible rows given expansion state.
func buildRows(res *model.Result, expanded map[string]bool, showEmpty bool) []row {
	if res == nil {
		return nil
	}
	var rows []row
	addProject := func(p *model.Project, depth int) {
		if !projectVisible(p, showEmpty) {
			return
		}
		key := "p:" + p.Path
		rows = append(rows, row{kind: rowProject, depth: depth, key: key, proj: p, arts: p.Artifacts})
		if expanded[key] {
			for _, a := range p.Artifacts {
				rows = append(rows, row{kind: rowArtifact, depth: depth + 1, key: "a:" + a.Path, art: a, arts: []*model.Artifact{a}})
			}
		}
	}

	for _, r := range res.Repos {
		var visible []*model.Worktree
		var arts []*model.Artifact
		for _, w := range r.Worktrees {
			if worktreeVisible(w, showEmpty) {
				visible = append(visible, w)
				arts = append(arts, worktreeArts(w)...)
			}
		}
		if len(visible) == 0 {
			continue
		}
		key := "r:" + r.CommonDir
		rows = append(rows, row{kind: rowRepo, key: key, repo: r, arts: arts})
		if !expanded[key] {
			continue
		}
		for _, w := range visible {
			wkey := "w:" + w.Path
			rows = append(rows, row{kind: rowWorktree, depth: 1, key: wkey, wt: w, arts: worktreeArts(w)})
			if !expanded[wkey] {
				continue
			}
			for _, p := range w.Projects {
				addProject(p, 2)
			}
		}
	}

	var loose []*model.Project
	var looseArts []*model.Artifact
	for _, p := range res.Loose {
		if projectVisible(p, showEmpty) {
			loose = append(loose, p)
			looseArts = append(looseArts, p.Artifacts...)
		}
	}
	if len(loose) > 0 {
		rows = append(rows, row{kind: rowLoose, key: "loose", loose: loose, arts: looseArts})
		if expanded["loose"] {
			for _, p := range loose {
				addProject(p, 1)
			}
		}
	}
	return rows
}

// allKeys returns the keys of every expandable node, for expand-all.
func allKeys(res *model.Result) []string {
	var keys []string
	for _, r := range res.Repos {
		keys = append(keys, "r:"+r.CommonDir)
		for _, w := range r.Worktrees {
			keys = append(keys, "w:"+w.Path)
			for _, p := range w.Projects {
				keys = append(keys, "p:"+p.Path)
			}
		}
	}
	keys = append(keys, "loose")
	for _, p := range res.Loose {
		keys = append(keys, "p:"+p.Path)
	}
	return keys
}

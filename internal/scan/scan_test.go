package scan_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/samishal1998/clutter-away/internal/clean"
	"github.com/samishal1998/clutter-away/internal/model"
	"github.com/samishal1998/clutter-away/internal/scan"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func byName(res *model.Result) map[string]*model.Artifact {
	m := map[string]*model.Artifact{}
	for _, p := range res.Projects {
		for _, a := range p.Artifacts {
			rel, _ := filepath.Rel(filepath.Dir(res.Roots[0]), a.Path)
			m[filepath.ToSlash(rel)] = a
		}
	}
	return m
}

func run(t *testing.T, root string) *model.Result {
	t.Helper()
	res, err := scan.Run(context.Background(), scan.Options{Roots: []string{root}, FollowWorktrees: true})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestClassification(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	root := filepath.Join(tmp, "projects")

	// Node repo: node_modules ignored, dist untracked-not-ignored, build tracked.
	repo := filepath.Join(root, "web")
	write(t, filepath.Join(repo, "package.json"), `{"packageManager":"yarn@4.0.0"}`)
	write(t, filepath.Join(repo, ".gitignore"), "node_modules/\n")
	write(t, filepath.Join(repo, "build", "keep.json"), "{}")
	git(t, repo, "init", "-q")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "init")
	write(t, filepath.Join(repo, "node_modules", "x", "i.js"), "x")
	write(t, filepath.Join(repo, "dist", "o.js"), "x")

	// Rust repo with stamped target dir.
	crate := filepath.Join(root, "crate")
	write(t, filepath.Join(crate, "Cargo.toml"), "[package]\nname='c'\n")
	write(t, filepath.Join(crate, ".gitignore"), "/target\n")
	git(t, crate, "init", "-q")
	git(t, crate, "add", ".")
	git(t, crate, "commit", "-qm", "init")
	write(t, filepath.Join(crate, "target", "CACHEDIR.TAG"), "")

	// Loose projects.
	write(t, filepath.Join(root, "loose", "package.json"), "{}")
	write(t, filepath.Join(root, "loose", "node_modules", "a"), "a")
	write(t, filepath.Join(root, "loose", "dist", "a"), "a")

	// A symlinked node_modules must never be offered.
	write(t, filepath.Join(root, "linked", "package.json"), "{}")
	if err := os.Symlink(filepath.Join(root, "loose"), filepath.Join(root, "linked", "node_modules")); err != nil {
		t.Fatal(err)
	}

	res := run(t, root)
	arts := byName(res)
	want := map[string]model.Safety{
		"projects/web/node_modules":   model.Safe,
		"projects/web/dist":           model.Caution,
		"projects/web/build":          model.Blocked,
		"projects/crate/target":       model.Safe,
		"projects/loose/node_modules": model.Safe,
		"projects/loose/dist":         model.Caution,
	}
	for name, safety := range want {
		a, ok := arts[name]
		if !ok {
			t.Errorf("%s: not detected", name)
			continue
		}
		if a.Safety != safety {
			t.Errorf("%s: safety %s, want %s (%s)", name, a.Safety, safety, a.Reason)
		}
	}
	if _, ok := arts["projects/linked/node_modules"]; ok {
		t.Error("symlinked node_modules was offered for deletion")
	}
	if len(arts) != len(want) {
		t.Errorf("got %d artifacts, want %d: %v", len(arts), len(want), arts)
	}
	for _, p := range res.Projects {
		if p.Name == "web" && p.Manager != "yarn" {
			t.Errorf("web manager = %q, want yarn", p.Manager)
		}
	}

	// Commit something into node_modules after the scan: clean must refuse.
	git(t, repo, "add", "-f", "node_modules/x/i.js")
	git(t, repo, "commit", "-qm", "vendor")
	outs := clean.Run([]*model.Artifact{arts["projects/web/node_modules"], arts["projects/crate/target"], arts["projects/web/build"]}, clean.Options{})
	if outs[0].Err == nil {
		t.Error("deleted node_modules even though it became tracked after the scan")
	}
	if outs[1].Err != nil {
		t.Errorf("target: %v", outs[1].Err)
	}
	if outs[2].Err == nil {
		t.Error("deleted a blocked artifact")
	}
	for _, p := range []string{"web/node_modules/x/i.js", "web/build/keep.json"} {
		if _, err := os.Stat(filepath.Join(root, p)); err != nil {
			t.Errorf("%s was removed", p)
		}
	}
	if _, err := os.Stat(filepath.Join(crate, "target")); !os.IsNotExist(err) {
		t.Error("crate target was not removed")
	}
}

func TestWorktreesGroupedUnderOneRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(tmp, "projects", "app")
	write(t, filepath.Join(repo, "package.json"), "{}")
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "init")
	outside := filepath.Join(tmp, "elsewhere", "app-feature")
	git(t, repo, "worktree", "add", "-q", "-b", "feature", outside)

	res := run(t, filepath.Join(tmp, "projects"))
	if len(res.Repos) != 1 {
		t.Fatalf("got %d repos, want 1", len(res.Repos))
	}
	r := res.Repos[0]
	if len(r.Worktrees) != 2 {
		t.Fatalf("got %d worktrees, want 2 (outside worktree should be followed)", len(r.Worktrees))
	}
	if !r.Worktrees[0].Main || r.Worktrees[0].Branch != "main" || r.Worktrees[1].Branch != "feature" {
		t.Errorf("unexpected worktrees: %+v %+v", r.Worktrees[0], r.Worktrees[1])
	}
}

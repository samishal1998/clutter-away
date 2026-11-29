// Package gitinfo answers the git questions clutter-away needs: which work
// tree a path belongs to, how dirty that work tree is, which work trees a
// repo has, and whether a candidate artifact is tracked or ignored.
package gitinfo

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/samishal1998/clutter-away/internal/model"
)

const timeout = 30 * time.Second

func git(dir string, stdin []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// Never prompt, and don't take optional locks (we're read-only).
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, fmt.Errorf("%s", firstLine(msg))
		}
	}
	return out, err
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// Available reports whether a git binary is on PATH.
func Available() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

// FindWorktreeRoot walks up from dir to the nearest directory containing a
// .git entry (a directory for main work trees, a file for linked work trees
// and submodules). Returns "" when dir is not inside a work tree.
func FindWorktreeRoot(dir string) string {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// CommonDir resolves the shared git directory for a work tree root without
// spawning git, so every linked work tree maps to the same repository.
func CommonDir(root string) string {
	dotgit := filepath.Join(root, ".git")
	fi, err := os.Stat(dotgit)
	if err != nil {
		return dotgit
	}
	if fi.IsDir() {
		return filepath.Clean(dotgit)
	}
	b, err := os.ReadFile(dotgit)
	if err != nil {
		return dotgit
	}
	gitdir := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "gitdir:"))
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(root, gitdir)
	}
	if c, err := os.ReadFile(filepath.Join(gitdir, "commondir")); err == nil {
		common := strings.TrimSpace(string(c))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitdir, common)
		}
		return filepath.Clean(common)
	}
	return filepath.Clean(gitdir)
}

// Head describes what a work tree has checked out.
type Head struct {
	Branch string
	Oid    string
}

// Status runs `git status` and counts changes in the work tree.
func Status(root string) (model.GitStatus, Head) {
	var st model.GitStatus
	var head Head
	out, err := git(root, nil, "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=normal")
	if err != nil {
		st.Err = err.Error()
		return st, head
	}
	tokens := strings.Split(string(out), "\x00")
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		switch {
		case strings.HasPrefix(t, "# branch.head "):
			if b := strings.TrimPrefix(t, "# branch.head "); b != "(detached)" {
				head.Branch = b
			}
		case strings.HasPrefix(t, "# branch.oid "):
			head.Oid = strings.TrimPrefix(t, "# branch.oid ")
			if len(head.Oid) > 8 {
				head.Oid = head.Oid[:8]
			}
		case strings.HasPrefix(t, "# branch.upstream "):
			st.HasUpstream = true
		case strings.HasPrefix(t, "# branch.ab "):
			f := strings.Fields(strings.TrimPrefix(t, "# branch.ab "))
			if len(f) == 2 {
				st.Ahead, _ = strconv.Atoi(strings.TrimPrefix(f[0], "+"))
				st.Behind, _ = strconv.Atoi(strings.TrimPrefix(f[1], "-"))
			}
		case strings.HasPrefix(t, "1 "), strings.HasPrefix(t, "2 "):
			if len(t) >= 4 {
				if t[2] != '.' {
					st.Staged++
				}
				if t[3] != '.' {
					st.Unstaged++
				}
			}
			if t[0] == '2' {
				i++ // renames/copies carry the original path as an extra token
			}
		case strings.HasPrefix(t, "u "):
			st.Conflicted++
		case strings.HasPrefix(t, "? "):
			st.Untracked++
		}
	}
	return st, head
}

// WorktreeEntry is one line group of `git worktree list --porcelain`.
type WorktreeEntry struct {
	Path     string
	Branch   string
	Bare     bool
	Prunable bool
}

// Worktrees lists every work tree of the repository containing root.
func Worktrees(root string) ([]WorktreeEntry, error) {
	out, err := git(root, nil, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var list []WorktreeEntry
	var cur *WorktreeEntry
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			list = append(list, WorktreeEntry{Path: strings.TrimPrefix(line, "worktree ")})
			cur = &list[len(list)-1]
		case cur == nil:
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "bare":
			cur.Bare = true
		case strings.HasPrefix(line, "prunable"):
			cur.Prunable = true
		}
	}
	return list, nil
}

// Remote returns origin's URL shortened for display ("github.com/user/repo").
func Remote(root string) string {
	out, err := git(root, nil, "config", "--get", "remote.origin.url")
	if err != nil {
		return ""
	}
	return shortenRemote(strings.TrimSpace(string(out)))
}

func shortenRemote(u string) string {
	for _, p := range []string{"https://", "http://", "ssh://", "git://"} {
		u = strings.TrimPrefix(u, p)
	}
	// Drop userinfo (user@, user:token@) so credentials never reach the screen.
	host, _, _ := strings.Cut(u, "/")
	if at := strings.LastIndex(host, "@"); at >= 0 {
		u = u[at+1:]
	}
	if i := strings.Index(u, ":"); i >= 0 && !strings.Contains(u[:i], "/") {
		u = u[:i] + "/" + u[i+1:]
	}
	return strings.TrimSuffix(u, ".git")
}

// Verdict is git's opinion of one candidate path.
type Verdict struct {
	Tracked int  // number of tracked files at or under the path
	Ignored bool // matched by .gitignore / info/exclude / core.excludesFile
	Err     error
}

// Check asks git about every path (absolute, all inside root) in two
// batched calls: ls-files for tracked content, check-ignore for ignore rules.
func Check(root string, paths []string, isDir []bool) []Verdict {
	verdicts := make([]Verdict, len(paths))
	rels := make([]string, len(paths))
	for i, p := range paths {
		r, err := filepath.Rel(root, p)
		if err != nil || strings.HasPrefix(r, "..") {
			verdicts[i].Err = fmt.Errorf("path outside work tree")
			continue
		}
		rels[i] = filepath.ToSlash(r)
	}

	// Tracked files under each path. Chunk to keep argv bounded.
	const chunk = 200
	for start := 0; start < len(rels); start += chunk {
		end := min(start+chunk, len(rels))
		args := []string{"ls-files", "-z", "--"}
		for _, r := range rels[start:end] {
			if r != "" {
				args = append(args, ":(literal)"+r) // no glob magic in paths
			}
		}
		if len(args) == 3 {
			continue
		}
		out, err := git(root, nil, args...)
		if err != nil {
			for i := start; i < end; i++ {
				verdicts[i].Err = err
			}
			continue
		}
		for _, f := range strings.Split(string(out), "\x00") {
			if f == "" {
				continue
			}
			for i := start; i < end; i++ {
				if r := rels[i]; r != "" && (f == r || strings.HasPrefix(f, r+"/")) {
					verdicts[i].Tracked++
				}
			}
		}
	}

	// Ignore rules. A trailing slash lets "dir/" patterns match directories.
	var in bytes.Buffer
	query := map[string]int{}
	for i, r := range rels {
		if r == "" || verdicts[i].Err != nil {
			continue
		}
		q := r
		if isDir[i] {
			q += "/"
		}
		query[q] = i
		in.WriteString(q)
		in.WriteByte(0)
	}
	if in.Len() > 0 {
		out, err := git(root, in.Bytes(), "check-ignore", "-z", "--stdin")
		// Exit status 1 just means "nothing ignored".
		if ee, ok := err.(*exec.ExitError); err != nil && !(ok && ee.ExitCode() == 1) {
			for _, i := range query {
				verdicts[i].Err = err
			}
		}
		for _, q := range strings.Split(string(out), "\x00") {
			if i, ok := query[q]; ok {
				verdicts[i].Ignored = true
			}
		}
	}
	return verdicts
}

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/samishal1998/clutter-away/internal/model"
	"github.com/samishal1998/clutter-away/internal/style"
)

func scanCmd(ctx context.Context, sf *scanFlags) *cobra.Command {
	var asJSON, all bool
	cmd := &cobra.Command{
		Use:   "scan [path...]",
		Short: "Report projects, worktrees and reclaimable space without deleting anything",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := sf.options(args)
			if err != nil {
				return err
			}
			res, err := runScan(ctx, opts)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(os.Stdout, res)
			}
			printReport(os.Stdout, res, all)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "also list projects with nothing to clean")
	return cmd
}

func printReport(w io.Writer, res *model.Result, all bool) {
	printArts := func(indent string, p *model.Project) {
		for _, a := range p.Artifacts {
			fmt.Fprintf(w, "%s%s %-28s %10s  %s\n", indent, style.SafetyIcon(a.Safety),
				a.Name, model.HumanSize(a.Size), style.Dim.Render(a.Reason))
		}
	}
	printProject := func(indent string, p *model.Project) {
		if len(p.Artifacts) == 0 && !all {
			return
		}
		fmt.Fprintf(w, "%s%s %s  %s  %s\n", indent, style.Bold.Render(p.Name),
			style.Badge.Render(p.Label()), style.Size.Render(model.HumanSize(p.Size())),
			style.Dim.Render(projectLocation(p)))
		printArts(indent+"  ", p)
	}

	for _, r := range res.Repos {
		if r.Size() == 0 && !all && !anyDirty(r) {
			continue
		}
		head := style.Repo.Render(r.Name)
		if r.Remote != "" {
			head += "  " + style.Remote.Render(r.Remote)
		}
		fmt.Fprintf(w, "%s  %s\n", head, style.Size.Render(model.HumanSize(r.Size())))
		for _, wt := range r.Worktrees {
			kind := "worktree"
			if wt.Main {
				kind = "main"
			}
			fmt.Fprintf(w, "  %s %s  %s  %s\n", style.Branch.Render("⎇ "+wt.Label()),
				style.Dim.Render("("+kind+")"), style.GitBadge(wt.Status), style.Dim.Render(style.Tilde(wt.Path)))
			for _, p := range wt.Projects {
				printProject("    ", p)
			}
		}
		fmt.Fprintln(w)
	}
	if len(res.Loose) > 0 {
		fmt.Fprintln(w, style.Repo.Render("not in git"))
		for _, p := range res.Loose {
			printProject("  ", p)
		}
		fmt.Fprintln(w)
	}
	for _, e := range res.Errors {
		fmt.Fprintln(w, style.Danger.Render("warning: ")+e)
	}
	fmt.Fprintln(w, summary(res))
}

// projectLocation is the path inside its work tree (monorepo packages), or
// the full path for projects outside git.
func projectLocation(p *model.Project) string {
	if p.Worktree == nil {
		return style.Tilde(p.Path)
	}
	if rel, err := filepath.Rel(p.Worktree.Path, p.Path); err == nil && rel != "." {
		return rel
	}
	return ""
}

func anyDirty(r *model.Repo) bool {
	for _, w := range r.Worktrees {
		if !w.Status.Clean() {
			return true
		}
	}
	return false
}

func summary(res *model.Result) string {
	var safe, caution int64
	var blocked, dirty, trees int
	for _, a := range res.Artifacts() {
		switch a.Safety {
		case model.Safe:
			safe += a.Size
		case model.Caution:
			caution += a.Size
		case model.Blocked:
			blocked++
		}
	}
	for _, r := range res.Repos {
		for _, w := range r.Worktrees {
			trees++
			if !w.Status.Clean() {
				dirty++
			}
		}
	}
	parts := []string{
		fmt.Sprintf("%d projects, %d repos, %d worktrees", len(res.Projects), len(res.Repos), trees),
		style.OK.Render("safe " + model.HumanSize(safe)),
		style.Warn.Render("caution " + model.HumanSize(caution)),
	}
	if blocked > 0 {
		parts = append(parts, style.Danger.Render(fmt.Sprintf("%d blocked", blocked)))
	}
	if dirty > 0 {
		parts = append(parts, style.Warn.Render(fmt.Sprintf("%d worktree(s) with uncommitted changes", dirty)))
	}
	return lipgloss.NewStyle().Bold(true).Render("Total: ") + strings.Join(parts, " · ")
}

// --- JSON ---

type jsonArtifact struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	Ecosystem  string `json:"ecosystem"`
	Size       int64  `json:"size"`
	Safety     string `json:"safety"`
	Reason     string `json:"reason"`
	Regenerate string `json:"regenerate"`
}

type jsonProject struct {
	Path       string         `json:"path"`
	Name       string         `json:"name"`
	Ecosystems []string       `json:"ecosystems"`
	Manager    string         `json:"manager"`
	Size       int64          `json:"size"`
	Artifacts  []jsonArtifact `json:"artifacts"`
}

type jsonWorktree struct {
	Path     string          `json:"path"`
	Branch   string          `json:"branch"`
	Head     string          `json:"head"`
	Main     bool            `json:"main"`
	Clean    bool            `json:"clean"`
	Status   model.GitStatus `json:"status"`
	Projects []jsonProject   `json:"projects"`
}

type jsonRepo struct {
	Name      string         `json:"name"`
	Remote    string         `json:"remote"`
	CommonDir string         `json:"common_dir"`
	Size      int64          `json:"size"`
	Worktrees []jsonWorktree `json:"worktrees"`
}

func writeJSON(w io.Writer, res *model.Result) error {
	proj := func(p *model.Project) jsonProject {
		jp := jsonProject{Path: p.Path, Name: p.Name, Manager: p.Manager, Size: p.Size(), Artifacts: []jsonArtifact{}}
		for _, e := range p.Ecosystems {
			jp.Ecosystems = append(jp.Ecosystems, string(e))
		}
		for _, a := range p.Artifacts {
			jp.Artifacts = append(jp.Artifacts, jsonArtifact{a.Path, a.Name, string(a.Ecosystem), a.Size, a.Safety.String(), a.Reason, a.Regenerate})
		}
		return jp
	}
	out := struct {
		Roots  []string      `json:"roots"`
		Repos  []jsonRepo    `json:"repos"`
		Loose  []jsonProject `json:"loose"`
		Errors []string      `json:"errors"`
	}{Roots: res.Roots, Repos: []jsonRepo{}, Loose: []jsonProject{}, Errors: res.Errors}
	for _, r := range res.Repos {
		jr := jsonRepo{Name: r.Name, Remote: r.Remote, CommonDir: r.CommonDir, Size: r.Size()}
		for _, wt := range r.Worktrees {
			jw := jsonWorktree{Path: wt.Path, Branch: wt.Branch, Head: wt.Head, Main: wt.Main, Clean: wt.Status.Clean(), Status: wt.Status, Projects: []jsonProject{}}
			for _, p := range wt.Projects {
				jw.Projects = append(jw.Projects, proj(p))
			}
			jr.Worktrees = append(jr.Worktrees, jw)
		}
		out.Repos = append(out.Repos, jr)
	}
	for _, p := range res.Loose {
		out.Loose = append(out.Loose, proj(p))
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

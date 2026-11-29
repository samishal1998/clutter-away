package tui

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/samishal1998/clutter-away/internal/model"
	"github.com/samishal1998/clutter-away/internal/scan"
)

func fixture() *model.Result {
	repo := &model.Repo{CommonDir: "/p/app/.git", Name: "app", Remote: "github.com/me/app"}
	main := &model.Worktree{Path: "/p/app", Branch: "main", Main: true, Repo: repo}
	feat := &model.Worktree{Path: "/w/app-feat", Branch: "feat", Repo: repo, Status: model.GitStatus{Unstaged: 2, Untracked: 1}}
	repo.Worktrees = []*model.Worktree{main, feat}

	web := &model.Project{Path: "/p/app/packages/web", Name: "web", Ecosystems: []model.Ecosystem{model.Node}, Manager: "pnpm", Worktree: main}
	web.Artifacts = []*model.Artifact{
		{Path: "/p/app/packages/web/node_modules", Name: "node_modules", IsDir: true, Size: 900 << 20, Safety: model.Safe, Reason: "gitignored, regenerable", Regenerate: "pnpm install"},
		{Path: "/p/app/packages/web/dist", Name: "dist", IsDir: true, Size: 3 << 20, Safety: model.Caution, Reason: "untracked but NOT gitignored"},
		{Path: "/p/app/packages/web/build", Name: "build", IsDir: true, Size: 1 << 10, Safety: model.Blocked, Reason: "git tracks 1 file(s)"},
	}
	main.Projects = []*model.Project{web}
	fp := &model.Project{Path: "/w/app-feat", Name: "app-feat", Ecosystems: []model.Ecosystem{model.Node}, Manager: "pnpm", Worktree: feat}
	fp.Artifacts = []*model.Artifact{{Path: "/w/app-feat/node_modules", Name: "node_modules", IsDir: true, Size: 700 << 20, Safety: model.Safe}}
	feat.Projects = []*model.Project{fp}

	loose := &model.Project{Path: "/p/tool", Name: "tool", Ecosystems: []model.Ecosystem{model.Rust}, Manager: "cargo"}
	loose.Artifacts = []*model.Artifact{{Path: "/p/tool/target", Name: "target", IsDir: true, Size: 2 << 30, Safety: model.Safe}}

	return &model.Result{
		Roots:    []string{"/p"},
		Repos:    []*model.Repo{repo},
		Loose:    []*model.Project{loose},
		Projects: []*model.Project{web, fp, loose},
	}
}

func press(m *Model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "space":
			msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m.Update(msg)
	}
}

func TestBrowseFlow(t *testing.T) {
	m := newModel(scan.Options{Roots: []string{"/p"}})
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 30})
	m.Update(scanDoneMsg{res: fixture()})

	// Safe items are preselected; caution and blocked are not.
	if got := len(m.selection()); got != 3 {
		t.Fatalf("preselected %d, want 3 safe items", got)
	}

	// Rows: repo, wt main, web, wt feat, app-feat, loose, tool. Expand web.
	press(m, "j", "j", "l")
	if r, _ := m.current(); r.kind != rowProject || !m.expanded[r.key] {
		t.Fatalf("expected expanded project row, got %+v", r)
	}
	// Move to the blocked artifact and try to select it.
	press(m, "j", "j", "j", "space")
	if r, _ := m.current(); r.art == nil || r.art.Name != "build" {
		t.Fatalf("cursor not on build: %+v", r)
	} else if m.selected[r.art] {
		t.Fatal("blocked artifact became selected")
	}
	// Select the caution item explicitly.
	press(m, "k", "space")
	if !strings.Contains(m.flash, "caution") {
		t.Errorf("no caution warning: %q", m.flash)
	}
	if got := len(m.selection()); got != 4 {
		t.Fatalf("selection %d, want 4", got)
	}
	press(m, "d")
	if m.state != stConfirm {
		t.Fatal("d did not open confirmation")
	}
	confirm := m.View()
	if !strings.Contains(confirm, "caution item(s)") {
		t.Error("confirm dialog does not warn about caution items")
	}
	press(m, "esc")
	press(m, "n")
	if len(m.selection()) != 0 {
		t.Error("select none did not clear")
	}

	if os.Getenv("SHOW_VIEW") != "" {
		press(m, "a")
		t.Log("\n" + m.View())
		press(m, "d")
		t.Log("\n" + m.View())
	}
}

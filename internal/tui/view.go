package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/samishal1998/clutter-away/internal/model"
	"github.com/samishal1998/clutter-away/internal/scan"
	"github.com/samishal1998/clutter-away/internal/style"
)

const sizeCol = 10

var (
	cursorStyle = lipgloss.NewStyle().Foreground(style.Accent).Bold(true)
	checkOn     = lipgloss.NewStyle().Foreground(style.Accent).Bold(true)
	headerBar   = lipgloss.NewStyle().Bold(true).Foreground(style.Accent)
	boxStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(style.Accent).Padding(1, 2)
	dangerBox   = boxStyle.BorderForeground(style.Red)
)

func (m *Model) View() string {
	if m.width == 0 {
		return ""
	}
	switch m.state {
	case stScanning:
		return m.viewScanning()
	case stConfirm:
		return m.viewConfirm()
	case stCleaning:
		return m.viewCleaning()
	}
	if m.err != nil {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			dangerBox.Render(style.Danger.Render("Scan failed: ")+m.err.Error()+"\n\n"+style.Dim.Render("r rescan · q quit")))
	}
	return m.viewBrowse()
}

func (m *Model) roots() string {
	var rs []string
	if m.res != nil {
		for _, r := range m.res.Roots {
			rs = append(rs, style.Tilde(r))
		}
	} else {
		for _, r := range m.opts.Roots {
			rs = append(rs, style.Tilde(r))
		}
	}
	return strings.Join(rs, ", ")
}

func (m *Model) viewScanning() string {
	e := m.lastEvent
	line := fmt.Sprintf("%s %s  %s", m.spin.View(), headerBar.Render("clutter-away"), style.Dim.Render(m.roots()))
	status := fmt.Sprintf("%s… %d dirs · %d projects", e.Phase, e.Dirs, e.Projects)
	var bar string
	if e.Total > 0 && e.Phase != scan.PhaseDiscover {
		status = fmt.Sprintf("%s… %d / %d", e.Phase, e.Done, e.Total)
		bar = m.bar.ViewAs(float64(e.Done) / float64(e.Total))
	}
	cur := style.Dim.Render(ansi.Truncate(style.Tilde(e.Current), max(10, m.width-6), "…"))
	body := lipgloss.JoinVertical(lipgloss.Left, line, "", "  "+status, "  "+cur, "", "  "+bar)
	return lipgloss.Place(m.width, m.height, lipgloss.Left, lipgloss.Top,
		lipgloss.NewStyle().Padding(1, 2).Render(body+"\n\n"+style.Dim.Render("  q quit")))
}

func (m *Model) viewCleaning() string {
	body := fmt.Sprintf("%s\n\n%s\n\n%s",
		headerBar.Render("Cleaning…"),
		m.bar.View(),
		style.Dim.Render(fmt.Sprintf("%d / %d items", m.cleanDone, m.cleanTotal)))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, boxStyle.Render(body))
}

func (m *Model) viewConfirm() string {
	sel := m.selection()
	var total int64
	caution := 0
	for _, a := range sel {
		total += a.Size
		if a.Safety == model.Caution {
			caution++
		}
	}
	var b strings.Builder
	b.WriteString(style.Bold.Render(fmt.Sprintf("Delete %d item(s), %s?", len(sel), model.HumanSize(total))))
	b.WriteString("\n\n")
	show := min(len(sel), max(3, m.height-16))
	// Largest first in the preview.
	preview := append([]*model.Artifact(nil), sel...)
	sortBySize(preview)
	for _, a := range preview[:show] {
		path := ansi.Truncate(style.Tilde(a.Path), max(20, min(70, m.width-30)), "…")
		fmt.Fprintf(&b, "%s %9s  %s\n", style.SafetyIcon(a.Safety), model.HumanSize(a.Size), path)
	}
	if len(sel) > show {
		b.WriteString(style.Dim.Render(fmt.Sprintf("… and %d more\n", len(sel)-show)))
	}
	box := boxStyle
	if caution > 0 {
		box = dangerBox
		b.WriteString("\n" + style.Warn.Render(fmt.Sprintf("! %d caution item(s) are untracked but not gitignored.", caution)))
		b.WriteString("\n" + style.Warn.Render("  Make sure they are not work you meant to commit."))
	}
	b.WriteString("\n\n" + style.Dim.Render("Each item is re-checked with git just before deletion."))
	b.WriteString("\n\n" + style.KeyHint.Render("y") + " delete   " + style.KeyHint.Render("n/esc") + " cancel")
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box.Render(b.String()))
}

func sortBySize(a []*model.Artifact) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j].Size > a[j-1].Size; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// --- browse ---

func (m *Model) headerView() string {
	var selN int
	var selSize, safe, caution int64
	for _, a := range m.res.Artifacts() {
		if m.selected[a] {
			selN++
			selSize += a.Size
		}
		switch a.Safety {
		case model.Safe:
			safe += a.Size
		case model.Caution:
			caution += a.Size
		}
	}
	dirty := 0
	for _, r := range m.res.Repos {
		for _, w := range r.Worktrees {
			if !w.Status.Clean() {
				dirty++
			}
		}
	}
	title := headerBar.Render("clutter-away") + "  " + style.Dim.Render(m.roots())
	stats := []string{
		style.Bold.Render(fmt.Sprintf("selected %s", model.HumanSize(selSize))) + style.Dim.Render(fmt.Sprintf(" (%d)", selN)),
		style.OK.Render("safe " + model.HumanSize(safe)),
		style.Warn.Render("caution " + model.HumanSize(caution)),
		style.Dim.Render(fmt.Sprintf("%d projects · %d repos", len(m.res.Projects), len(m.res.Repos))),
	}
	if dirty > 0 {
		stats = append(stats, style.Warn.Render(fmt.Sprintf("%d dirty worktree(s)", dirty)))
	}
	return " " + title + "\n " + strings.Join(stats, style.Dim.Render("  ·  "))
}

func (m *Model) footerLines() int {
	h := 1
	if m.help.ShowAll {
		h = 7
	}
	return 3 + 1 + h // detail(2)+rule, flash, help
}

func (m *Model) listHeight() int {
	return max(3, m.height-3-m.footerLines())
}

func (m *Model) clampScroll() {
	h := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
	m.offset = max(0, min(m.offset, len(m.rows)-h))
}

func (m *Model) viewBrowse() string {
	var b strings.Builder
	b.WriteString(m.headerView())
	b.WriteString("\n\n")

	h := m.listHeight()
	if len(m.rows) == 0 {
		b.WriteString(style.Dim.Render("   Nothing to clean here. Press e to show empty projects, r to rescan."))
		b.WriteString(strings.Repeat("\n", h))
	} else {
		end := min(len(m.rows), m.offset+h)
		for i := m.offset; i < end; i++ {
			b.WriteString(m.renderRow(m.rows[i], i == m.cursor))
			b.WriteString("\n")
		}
		b.WriteString(strings.Repeat("\n", h-(end-m.offset)))
	}

	b.WriteString(style.Dim.Render(strings.Repeat("─", m.width)) + "\n")
	b.WriteString(m.detailView())
	b.WriteString("\n")
	b.WriteString(" " + ansi.Truncate(m.flash, m.width-2, "…") + "\n")
	b.WriteString(" " + m.help.View(m.keys))
	return b.String()
}

func (m *Model) checkbox(r row) string {
	if r.kind == rowArtifact {
		switch {
		case r.art.Safety == model.Blocked:
			return style.Danger.Render("[✗]")
		case m.selected[r.art]:
			return checkOn.Render("[x]")
		default:
			return style.Dim.Render("[ ]")
		}
	}
	selectable, sel := 0, 0
	for _, a := range r.arts {
		if a.Safety == model.Blocked {
			continue
		}
		selectable++
		if m.selected[a] {
			sel++
		}
	}
	switch {
	case selectable == 0:
		return "   "
	case sel == selectable:
		return checkOn.Render("[x]")
	case sel > 0:
		return checkOn.Render("[-]")
	}
	return style.Dim.Render("[ ]")
}

func sumSize(arts []*model.Artifact) int64 {
	var n int64
	for _, a := range arts {
		n += a.Size
	}
	return n
}

func (m *Model) renderRow(r row, isCursor bool) string {
	prefix := "  "
	if isCursor {
		prefix = cursorStyle.Render("❯ ")
	}
	arrow := " "
	if r.expandable() {
		arrow = style.Dim.Render("▸")
		if m.expanded[r.key] {
			arrow = style.Dim.Render("▾")
		}
	}

	var label string
	switch r.kind {
	case rowRepo:
		label = style.Repo.Render(r.repo.Name)
		if r.repo.Remote != "" {
			label += "  " + style.Remote.Render(r.repo.Remote)
		}
		if n := len(r.repo.Worktrees); n > 1 {
			label += style.Dim.Render(fmt.Sprintf("  %d worktrees", n))
		}
	case rowLoose:
		label = style.Repo.Render("not in git") + style.Dim.Render(fmt.Sprintf("  %d projects", len(r.loose)))
	case rowWorktree:
		kind := "worktree"
		if r.wt.Main {
			kind = "main"
		}
		label = style.Branch.Render("⎇ "+r.wt.Label()) + style.Dim.Render(" "+kind) + "  " +
			style.GitBadge(r.wt.Status) + "  " + style.Dim.Render(style.Tilde(r.wt.Path))
	case rowProject:
		label = style.Bold.Render(r.proj.Name) + " " + style.Badge.Render(r.proj.Label())
		if rel := m.projectRel(r.proj); rel != "" {
			label += "  " + style.Dim.Render(rel)
		}
	case rowArtifact:
		a := r.art
		label = style.SafetyIcon(a.Safety) + " " + a.Name + "  " + style.SafetyStyle(a.Safety).Faint(true).Render(a.Safety.String())
	}

	left := strings.Repeat("  ", r.depth) + arrow + " " + m.checkbox(r) + " " + label
	size := ""
	if total := sumSize(r.arts); total > 0 || r.kind == rowArtifact {
		size = model.HumanSize(total)
	}
	sizeStyled := style.Dim.Render(size)
	if r.kind != rowArtifact || m.selected[r.art] {
		sizeStyled = style.Size.Render(size)
	}

	avail := max(10, m.width-2-sizeCol-1)
	left = ansi.Truncate(left, avail, "…")
	pad := avail - lipgloss.Width(left)
	return prefix + left + strings.Repeat(" ", max(0, pad)) + " " +
		strings.Repeat(" ", max(0, sizeCol-lipgloss.Width(size))) + sizeStyled
}

// projectRel is the project's path relative to its work tree, for monorepos.
func (m *Model) projectRel(p *model.Project) string {
	if p.Worktree == nil {
		return style.Tilde(p.Path)
	}
	rel, err := filepath.Rel(p.Worktree.Path, p.Path)
	if err != nil || rel == "." {
		return ""
	}
	return rel
}

func (m *Model) detailView() string {
	r, ok := m.current()
	if !ok {
		return "\n"
	}
	var l1, l2 string
	switch r.kind {
	case rowRepo:
		l1 = style.Dim.Render("git dir ") + style.Tilde(r.repo.CommonDir)
		l2 = style.Dim.Render(fmt.Sprintf("%d worktree(s) · ", len(r.repo.Worktrees))) + model.HumanSize(r.repo.Size()) + style.Dim.Render(" of artifacts")
	case rowLoose:
		l1 = style.Dim.Render("Projects outside any git repository.")
		l2 = style.Dim.Render("Only unambiguous artifacts (node_modules, cargo target/) are marked safe here.")
	case rowWorktree:
		l1 = style.Dim.Render("path ") + style.Tilde(r.wt.Path)
		st := r.wt.Status
		if st.Clean() {
			l2 = style.OK.Render("Working tree clean") + style.Dim.Render(" — nothing staged, modified or untracked.")
		} else {
			l2 = style.Warn.Render(st.Summary()) + style.Dim.Render(" — uncommitted work is left untouched; only ignored artifacts are safe.")
		}
		if !st.HasUpstream && r.wt.Branch != "" {
			l2 += style.Dim.Render("  (no upstream)")
		}
	case rowProject:
		p := r.proj
		l1 = style.Dim.Render("path ") + style.Tilde(p.Path)
		l2 = fmt.Sprintf("%s %s  %s %s  %s %s",
			style.Dim.Render("manager"), p.Manager,
			style.OK.Render("safe"), model.HumanSize(p.SizeBySafety(model.Safe)),
			style.Warn.Render("caution"), model.HumanSize(p.SizeBySafety(model.Caution)))
	case rowArtifact:
		a := r.art
		l1 = style.Dim.Render("path ") + style.Tilde(a.Path)
		l2 = style.SafetyStyle(a.Safety).Render(a.Safety.String() + ": " + a.Reason)
		if a.Regenerate != "" {
			l2 += style.Dim.Render("  ·  regenerate: " + a.Regenerate)
		}
	}
	w := m.width - 2
	return " " + ansi.Truncate(l1, w, "…") + "\n " + ansi.Truncate(l2, w, "…")
}

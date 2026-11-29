// Package tui is the interactive bubbletea front end.
package tui

import (
	"context"
	"fmt"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/samishal1998/clutter-away/internal/clean"
	"github.com/samishal1998/clutter-away/internal/model"
	"github.com/samishal1998/clutter-away/internal/scan"
	"github.com/samishal1998/clutter-away/internal/style"
)

type state int

const (
	stScanning state = iota
	stBrowse
	stConfirm
	stCleaning
)

type (
	scanEventMsg scan.Event
	scanDoneMsg  struct {
		res *model.Result
		err error
	}
	cleanEventMsg struct {
		done, total int
		o           clean.Outcome
	}
	cleanDoneMsg struct{ outcomes []clean.Outcome }
)

type Model struct {
	opts   scan.Options
	keys   keyMap
	help   help.Model
	spin   spinner.Model
	bar    progress.Model
	state  state
	events chan tea.Msg
	cancel context.CancelFunc

	res       *model.Result
	err       error
	lastEvent scan.Event

	rows      []row
	cursor    int
	offset    int
	expanded  map[string]bool
	selected  map[*model.Artifact]bool
	showEmpty bool

	cleanDone, cleanTotal int
	flash                 string // one-line status message

	width, height int
}

// Run starts the TUI.
func Run(opts scan.Options) error {
	m := newModel(opts)
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if m.cancel != nil {
		m.cancel()
	}
	return err
}

func newModel(opts scan.Options) *Model {
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	sp.Style = style.Title
	h := help.New()
	return &Model{
		opts: opts,
		keys: newKeys(),
		help: h,
		spin: sp,
		bar:  progress.New(progress.WithDefaultGradient(), progress.WithoutPercentage()),
	}
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, m.startScan())
}

func (m *Model) listen() tea.Cmd {
	ch := m.events
	return func() tea.Msg { return <-ch }
}

func (m *Model) startScan() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.state = stScanning
	m.res, m.err = nil, nil
	m.lastEvent = scan.Event{}
	m.events = make(chan tea.Msg, 64)
	ch := m.events

	opts := m.opts
	opts.Progress = func(e scan.Event) {
		select { // never block the scanner on a slow UI
		case ch <- scanEventMsg(e):
		default:
		}
	}
	go func() {
		res, err := scan.Run(ctx, opts)
		ch <- scanDoneMsg{res, err}
	}()
	return m.listen()
}

func (m *Model) startClean(arts []*model.Artifact) tea.Cmd {
	m.state = stCleaning
	m.cleanDone, m.cleanTotal = 0, len(arts)
	m.events = make(chan tea.Msg, 64)
	ch := m.events
	go func() {
		outs := clean.Run(arts, clean.Options{Progress: func(done, total int, o clean.Outcome) {
			ch <- cleanEventMsg{done, total, o}
		}})
		ch <- cleanDoneMsg{outs}
	}()
	return m.listen()
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.Width = msg.Width
		m.bar.Width = min(60, max(10, msg.Width-20))
		m.clampScroll()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case progress.FrameMsg:
		pm, cmd := m.bar.Update(msg)
		m.bar = pm.(progress.Model)
		return m, cmd

	case scanEventMsg:
		m.lastEvent = scan.Event(msg)
		return m, m.listen()

	case scanDoneMsg:
		m.err = msg.err
		m.res = msg.res
		m.state = stBrowse
		if m.res != nil {
			m.initView()
		}
		return m, nil

	case cleanEventMsg:
		m.cleanDone = msg.done
		return m, tea.Batch(m.listen(), m.bar.SetPercent(float64(msg.done)/float64(max(1, msg.total))))

	case cleanDoneMsg:
		m.applyClean(msg.outcomes)
		m.state = stBrowse
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) initView() {
	m.expanded = map[string]bool{"loose": true}
	m.selected = map[*model.Artifact]bool{}
	for _, r := range m.res.Repos {
		m.expanded["r:"+r.CommonDir] = true
		for _, w := range r.Worktrees {
			m.expanded["w:"+w.Path] = true
		}
	}
	for _, a := range m.res.Artifacts() {
		if a.Safety == model.Safe {
			m.selected[a] = true
		}
	}
	m.cursor, m.offset = 0, 0
	m.refresh()
}

func (m *Model) refresh() {
	m.rows = buildRows(m.res, m.expanded, m.showEmpty)
	if m.cursor >= len(m.rows) {
		m.cursor = max(0, len(m.rows)-1)
	}
	m.clampScroll()
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := m.keys
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.state {
	case stScanning:
		if key.Matches(msg, k.Quit) || msg.String() == "esc" {
			return m, tea.Quit
		}
		return m, nil
	case stCleaning:
		return m, nil // deletions are not interrupted halfway
	case stConfirm:
		switch msg.String() {
		case "y", "Y", "enter":
			arts := m.selection()
			return m, tea.Batch(m.startClean(arts), m.bar.SetPercent(0))
		case "n", "N", "esc", "q":
			m.state = stBrowse
			m.flash = "Cancelled."
		}
		return m, nil
	}

	// Browse.
	if m.res == nil {
		if key.Matches(msg, k.Rescan) {
			return m, tea.Batch(m.spin.Tick, m.startScan())
		}
		if key.Matches(msg, k.Quit) {
			return m, tea.Quit
		}
		return m, nil
	}
	m.flash = ""
	page := max(1, m.listHeight()-1)
	switch {
	case key.Matches(msg, k.Quit):
		return m, tea.Quit
	case key.Matches(msg, k.Help):
		m.help.ShowAll = !m.help.ShowAll
	case key.Matches(msg, k.Up):
		m.move(-1)
	case key.Matches(msg, k.Down):
		m.move(1)
	case key.Matches(msg, k.PageUp):
		m.move(-page)
	case key.Matches(msg, k.PageDown):
		m.move(page)
	case key.Matches(msg, k.Top):
		m.move(-len(m.rows))
	case key.Matches(msg, k.Bottom):
		m.move(len(m.rows))
	case key.Matches(msg, k.Expand):
		if r, ok := m.current(); ok && r.expandable() {
			m.expanded[r.key] = true
			m.refresh()
		}
	case key.Matches(msg, k.Collapse):
		m.collapseOrParent()
	case key.Matches(msg, k.Toggle):
		if r, ok := m.current(); ok {
			if r.expandable() {
				m.expanded[r.key] = !m.expanded[r.key]
				m.refresh()
			} else {
				m.toggle(r)
			}
		}
	case key.Matches(msg, k.ExpandAll):
		for _, kk := range allKeys(m.res) {
			m.expanded[kk] = true
		}
		m.refresh()
	case key.Matches(msg, k.CollapseAll):
		for kk := range m.expanded {
			if kk[0] == 'p' || kk[0] == 'w' {
				delete(m.expanded, kk)
			}
		}
		m.refresh()
	case key.Matches(msg, k.Select):
		if r, ok := m.current(); ok {
			m.toggle(r)
		}
	case key.Matches(msg, k.SelectSafe):
		for _, a := range m.res.Artifacts() {
			if a.Safety == model.Safe {
				m.selected[a] = true
			}
		}
		m.flash = "Selected every safe item."
	case key.Matches(msg, k.SelectNone):
		m.selected = map[*model.Artifact]bool{}
		m.flash = "Selection cleared."
	case key.Matches(msg, k.ShowEmpty):
		m.showEmpty = !m.showEmpty
		m.refresh()
		if m.showEmpty {
			m.flash = "Showing projects and worktrees with nothing to clean."
		} else {
			m.flash = "Hiding projects with nothing to clean."
		}
	case key.Matches(msg, k.Rescan):
		return m, tea.Batch(m.spin.Tick, m.startScan())
	case key.Matches(msg, k.Clean):
		if len(m.selection()) == 0 {
			m.flash = style.Warn.Render("Nothing selected.")
		} else {
			m.state = stConfirm
		}
	}
	return m, nil
}

func (m *Model) current() (row, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return row{}, false
	}
	return m.rows[m.cursor], true
}

func (m *Model) move(d int) {
	m.cursor = max(0, min(len(m.rows)-1, m.cursor+d))
	m.clampScroll()
}

func (m *Model) collapseOrParent() {
	r, ok := m.current()
	if !ok {
		return
	}
	if r.expandable() && m.expanded[r.key] {
		m.expanded[r.key] = false
		m.refresh()
		return
	}
	for i := m.cursor - 1; i >= 0; i-- {
		if m.rows[i].depth < r.depth {
			m.cursor = i
			m.clampScroll()
			return
		}
	}
}

// toggle selects/deselects a row. On containers: if anything below is
// selected, clear it all; otherwise select the safe items only. Caution items
// must be picked one by one, and blocked items never.
func (m *Model) toggle(r row) {
	if r.kind == rowArtifact {
		a := r.art
		switch {
		case a.Safety == model.Blocked:
			m.flash = style.Danger.Render("✗ blocked: ") + a.Reason
		case m.selected[a]:
			delete(m.selected, a)
		default:
			m.selected[a] = true
			if a.Safety == model.Caution {
				m.flash = style.Warn.Render("! selected a caution item: ") + a.Reason
			}
		}
		return
	}
	anySel := false
	for _, a := range r.arts {
		if m.selected[a] {
			anySel = true
			break
		}
	}
	if anySel {
		for _, a := range r.arts {
			delete(m.selected, a)
		}
		return
	}
	n := 0
	for _, a := range r.arts {
		if a.Safety == model.Safe {
			m.selected[a] = true
			n++
		}
	}
	if n == 0 && len(r.arts) > 0 {
		m.flash = style.Warn.Render("No safe items here — expand and pick caution items individually.")
	}
}

// selection returns selected artifacts in display order.
func (m *Model) selection() []*model.Artifact {
	var out []*model.Artifact
	for _, a := range m.res.Artifacts() {
		if m.selected[a] && a.Safety != model.Blocked {
			out = append(out, a)
		}
	}
	return out
}

func (m *Model) applyClean(outs []clean.Outcome) {
	removed := map[*model.Artifact]bool{}
	var freed int64
	var failed []clean.Outcome
	for _, o := range outs {
		freed += o.Freed
		if o.Err != nil {
			failed = append(failed, o)
		} else {
			removed[o.Artifact] = true
		}
		delete(m.selected, o.Artifact)
	}
	for _, p := range m.res.Projects {
		kept := p.Artifacts[:0]
		for _, a := range p.Artifacts {
			if !removed[a] {
				kept = append(kept, a)
			}
		}
		p.Artifacts = kept
	}
	m.flash = style.OK.Render(fmt.Sprintf("✓ Freed %s from %d item(s).", model.HumanSize(freed), len(removed)))
	if len(failed) > 0 {
		m.flash += style.Danger.Render(fmt.Sprintf(" %d skipped — first: %s: %v",
			len(failed), style.Tilde(failed[0].Artifact.Path), failed[0].Err))
	}
	m.refresh()
}

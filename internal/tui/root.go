package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
	"github.com/sachincool/cruft/internal/runner"
)

type phase int

const (
	phaseScan phase = iota
	phaseSelect
	phaseConfirm
	phaseExecute
	phaseSummary
)

// Options carries CLI flags that change TUI behaviour.
type Options struct {
	// SkipConfirm jumps straight from select to execute (--yes).
	SkipConfirm bool
	// Notice is an extra warning line on the select screen ("" = none).
	Notice string
}

// Model is the bubbletea root model.
type Model struct {
	ctx      context.Context
	runner   *runner.Runner
	cleaners []cleaner.Cleaner
	opts     Options
	phase    phase
	scanRes  []runner.ScanResult
	execRes  []runner.ExecResult
	cursor   int // index into rows()
	// expanded holds the scanRes indices whose paths are listed.
	expanded map[int]bool
	beforeFS int64
	afterFS  int64
	// snapReclaimed is free space recovered by thinning Time Machine
	// local snapshots after a live run (bytes); 0 when none / dry-run.
	snapReclaimed int64
	width         int
	height        int
	scanDone      int
	scanTotal     int
	// Live-scan plumbing: cleaners stream their results back over scanCh
	// as they finish. scanIdx maps a cleaner name to its stable slot in
	// scanRes so the select view keeps a deterministic order.
	scanCh      chan runner.ScanResult
	scanIdx     map[string]int
	lastScanned string
	foundBytes  int64
	// Live-execute plumbing, same shape as the scan's.
	execCh       chan tea.Msg
	execDone     int
	execTotal    int
	lastExecuted string
	// helpFor is the cleaner whose Description is currently shown in
	// the help overlay (toggled by `?`). nil = panel hidden.
	helpFor cleaner.Cleaner
}

// NewModel returns the root TUI model. Pass the prepared runner and
// the slice of cleaners to scan.
func NewModel(ctx context.Context, r *runner.Runner, cs []cleaner.Cleaner, opts Options) *Model {
	return &Model{
		ctx:       ctx,
		runner:    r,
		cleaners:  cs,
		opts:      opts,
		phase:     phaseScan,
		expanded:  map[int]bool{},
		scanTotal: len(cs),
		beforeFS:  fsutil.FreeBytes("/"),
	}
}

func (m *Model) Init() tea.Cmd { return m.startScan() }

func (m *Model) startScan() tea.Cmd {
	// Pre-fill a slot per cleaner so results land in a stable order
	// regardless of which scanner finishes first.
	m.scanRes = make([]runner.ScanResult, len(m.cleaners))
	m.scanIdx = make(map[string]int, len(m.cleaners))
	for i, c := range m.cleaners {
		m.scanRes[i].Cleaner = c
		m.scanIdx[c.Name()] = i
	}
	m.scanCh = make(chan runner.ScanResult, len(m.cleaners))
	ch := m.scanCh
	go func() {
		// Each cleaner calls progress(res) exactly once as it finishes.
		_, _ = m.runner.Scan(m.ctx, m.cleaners, func(r runner.ScanResult) { ch <- r })
		close(ch)
	}()
	return waitForScan(ch)
}

// waitForScan blocks on the next streamed result, turning it into a
// message. A closed channel means the scan is done.
func waitForScan(ch chan runner.ScanResult) tea.Cmd {
	return func() tea.Msg {
		r, ok := <-ch
		if !ok {
			return scanCompleteMsg{}
		}
		return scanProgressMsg{Result: r}
	}
}

func (m *Model) startExecute() tea.Cmd {
	m.execTotal = 0
	for _, s := range m.scanRes {
		if slices.ContainsFunc(s.Findings, m.runner.WillRun) {
			m.execTotal++
		}
	}
	m.execCh = make(chan tea.Msg, m.execTotal+1)
	ch := m.execCh
	go func() {
		results := m.runner.Execute(m.ctx, m.scanRes, func(r runner.ExecResult) { ch <- execProgressMsg{r} })
		ch <- execCompleteMsg{Results: results, SnapReclaimed: m.runner.ReclaimSnapshots(m.ctx, results)}
	}()
	return waitForExec(ch)
}

func waitForExec(ch chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-ch }
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	case scanProgressMsg:
		if i, ok := m.scanIdx[msg.Result.Cleaner.Name()]; ok {
			m.scanRes[i] = msg.Result
		}
		m.scanDone++
		m.lastScanned = msg.Result.Cleaner.Name()
		m.foundBytes += msg.Result.TotalBytes
		return m, waitForScan(m.scanCh)
	case scanCompleteMsg:
		m.scanDone = m.scanTotal
		m.phase = phaseSelect
		return m, nil
	case execProgressMsg:
		m.execDone++
		m.lastExecuted = msg.Result.Cleaner.Name()
		return m, waitForExec(m.execCh)
	case execCompleteMsg:
		m.execRes = msg.Results
		m.snapReclaimed = msg.SnapReclaimed
		m.afterFS = fsutil.FreeBytes("/")
		m.phase = phaseSummary
		return m, nil
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// If the help panel is open, any key — including q — closes it.
	// This must run before the global quit handling: q on an open
	// panel means "close panel", not "exit the app".
	if m.helpFor != nil {
		m.helpFor = nil
		return m, nil
	}
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "q":
		// Deletions are in flight during execute; quitting there would
		// cut the run off with no summary or receipt. ctrl+c remains
		// the hard escape hatch.
		if m.phase != phaseExecute {
			return m, tea.Quit
		}
		return m, nil
	}
	switch m.phase {
	case phaseSelect:
		return m.handleSelectKey(msg)
	case phaseConfirm:
		switch msg.String() {
		case "y", "enter":
			m.phase = phaseExecute
			return m, m.startExecute()
		case "n", "esc":
			m.phase = phaseSelect
			return m, nil
		}
	case phaseSummary:
		switch msg.String() {
		case "enter", "esc":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *Model) handleSelectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	rows := m.rows()
	if len(rows) == 0 {
		if msg.String() == "enter" {
			return m, tea.Quit
		}
		return m, nil
	}
	switch msg.String() {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(rows)-1 {
			m.cursor++
		}
	case "?":
		// Open help panel for the focused cleaner. We surface the
		// cleaner's plain-language Description() so users learn what
		// "risky" / what each cleaner actually does without quitting.
		m.helpFor = m.scanRes[rows[m.cursor].scan].Cleaner
	case "tab", "right", "l", "left", "h":
		// List (or hide) the individual paths of the row's cleaner.
		r := rows[m.cursor]
		if len(m.scanRes[r.scan].Findings) < 2 {
			return m, nil
		}
		m.expanded[r.scan] = !m.expanded[r.scan]
		if r.finding >= 0 {
			m.cursor -= r.finding + 1 // back to the parent; the children are gone
		}
	case "d":
		// Toggle dry-run mid-session. Lets a user start with a real
		// confirm in mind, then drop to preview-only at the last second
		// (or vice versa) without quitting and re-launching.
		m.runner.SetDryRun(!m.runner.IsDryRun())
	case "s":
		// Toggle safe-mode (tombstone) mid-session. Surfaces a feature
		// users couldn't otherwise discover from inside the TUI.
		m.runner.SetSafe(!m.runner.UsesTombstone())
	case " ":
		// Toggle the path at the cursor, or all paths of the cleaner.
		r := rows[m.cursor]
		fs := m.scanRes[r.scan].Findings
		if r.finding >= 0 {
			fs = fs[r.finding : r.finding+1]
		}
		toggleApproved(fs)
	case "a":
		// Toggle approvedness across the whole list.
		var all [][]cleaner.Finding
		for _, s := range m.scanRes {
			all = append(all, s.Findings)
		}
		toggleApproved(all...)
	case "enter":
		// Nothing ticked → nothing to confirm; ignore rather than walk
		// the user through an empty "reclaim 0 B" confirm screen.
		if !m.anyToRun() {
			return m, nil
		}
		if m.opts.SkipConfirm {
			m.phase = phaseExecute
			return m, m.startExecute()
		}
		m.phase = phaseConfirm
	}
	return m, nil
}

// toggleApproved unticks all findings if any is ticked, else ticks them all.
func toggleApproved(groups ...[]cleaner.Finding) {
	anyApproved := slices.ContainsFunc(groups, func(fs []cleaner.Finding) bool {
		return slices.ContainsFunc(fs, func(f cleaner.Finding) bool { return f.Approved })
	})
	for _, fs := range groups {
		for i := range fs {
			fs[i].Approved = !anyApproved
		}
	}
}

// row is one selectable line: a cleaner (finding == -1) or, when that
// cleaner is expanded, one of its paths.
type row struct{ scan, finding int }

// rows returns the selectable lines in display order.
func (m *Model) rows() []row {
	var out []row
	for i, s := range m.scanRes {
		if len(s.Findings) == 0 {
			continue
		}
		out = append(out, row{i, -1})
		if m.expanded[i] {
			for j := range s.Findings {
				out = append(out, row{i, j})
			}
		}
	}
	return out
}

// anyToRun reports whether at least one finding would be acted on.
func (m *Model) anyToRun() bool {
	return slices.ContainsFunc(m.scanRes, func(s runner.ScanResult) bool {
		return slices.ContainsFunc(s.Findings, m.runner.WillRun)
	})
}

func (m *Model) selectedBytes() int64 {
	var n int64
	for _, s := range m.scanRes {
		for _, f := range s.Findings {
			if m.runner.WillRun(f) {
				n += f.Bytes
			}
		}
	}
	return n
}

func (m *Model) View() string {
	var b strings.Builder
	b.WriteString("  ")
	b.WriteString(StyleAccent.Render(BannerMark))
	b.WriteString(StyleDim.Render(BannerFade))
	b.WriteString("\n\n")

	// The help panel replaces the screen: there is rarely room for both.
	if m.helpFor != nil {
		b.WriteString(m.renderHelpPanel(m.helpFor))
		return b.String()
	}

	switch m.phase {
	case phaseScan:
		b.WriteString(renderScan(m))
	case phaseSelect:
		b.WriteString(renderSelect(m, lipgloss.Height(b.String())-1))
		b.WriteString("\n" + renderFooter(m))
	case phaseConfirm:
		b.WriteString(renderConfirm(m))
	case phaseExecute:
		b.WriteString(renderExecute(m))
	case phaseSummary:
		b.WriteString(renderSummary(m, lipgloss.Height(b.String())-1))
	}

	return b.String()
}

// wrap renders s in style, wrapped to the terminal width. Without it the
// terminal cuts long lines off, and with them warnings and key hints.
func (m *Model) wrap(style lipgloss.Style, s string) string {
	if m.width > 0 {
		style = style.Width(m.width - style.GetHorizontalBorderSize())
	}
	return style.Render(s)
}

// renderHelpPanel formats the focused cleaner's docs into a bordered
// block. Lead with risk if risky — that's the question users have.
func (m *Model) renderHelpPanel(c cleaner.Cleaner) string {
	var inner strings.Builder
	inner.WriteString(StyleTitle.Render(c.Name()))
	inner.WriteString(StyleMuted.Render("  · " + string(c.Category())))
	inner.WriteString("\n")
	if c.Risky() {
		reason := c.RiskReason()
		if reason == "" {
			reason = "unchecked by default"
		}
		inner.WriteString(StyleWarn.Render("⚠  risky · " + reason))
		inner.WriteString("\n")
	}
	inner.WriteString("\n")
	inner.WriteString(c.Description())
	inner.WriteString("\n\n")
	inner.WriteString(StyleMuted.Render("Keys\n" +
		"  space  pick            a  pick all or none\n" +
		"  tab    list folders    d  preview on/off\n" +
		"  enter  clean           s  undo on/off\n" +
		"  q      quit"))
	inner.WriteString("\n\n")
	inner.WriteString(StyleMuted.Render("press any key to close"))
	return m.wrap(StyleBanner, inner.String())
}

// renderFooter shows what enter would do, and the keys to get there. The
// less common keys are listed in the ? panel.
func renderFooter(m *Model) string {
	mode := StyleDanger.Render("deletes for good")
	if m.runner.UsesTombstone() {
		mode = StyleAccent.Render(fmt.Sprintf("can be undone for %d days", m.runner.RetentionDays()))
	}
	if m.runner.IsDryRun() {
		mode = StyleAccent.Render("preview, nothing is deleted")
	}
	return m.wrap(StyleFooter, "Selected "+StyleTitle.Render(HumanBytes(m.selectedBytes()))+" · "+mode+
		"\nspace pick · enter clean · ? help · q quit")
}

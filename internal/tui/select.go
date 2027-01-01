package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
	"github.com/sachincool/cruft/internal/runner"
)

// renderSelect draws the picker. above is the number of lines already on
// screen; the list scrolls inside what remains of the terminal height.
func renderSelect(m *Model, above int) string {
	head := StyleTitle.Render("What to clean") + "\n"
	var tail strings.Builder

	// rows() follows cleaner.Categories, so a heading goes wherever the
	// category changes.
	var lines []string
	var cursorLine int
	var category cleaner.Category
	for n, r := range m.rows() {
		s := m.scanRes[r.scan]
		if c := s.Cleaner.Category(); c != category {
			category = c
			lines = append(lines, "", StyleTitle.Render(strings.ToUpper(c.Title())))
		}
		cursor := "  "
		if n == m.cursor {
			cursor = "▶ "
			cursorLine = len(lines)
		}
		var line string
		if r.finding < 0 {
			line = fmt.Sprintf("%s%s %-20s %8s  %s", cursor, m.checkbox(s.Findings), s.Cleaner.Name(),
				HumanBytes(s.TotalBytes), m.hint(s))
		} else {
			f := s.Findings[r.finding]
			line = fmt.Sprintf("%s    %s %8s  %s", cursor, m.checkbox(s.Findings[r.finding:r.finding+1]),
				HumanBytes(f.Bytes), StyleMuted.Render(m.shortPath(f.Path)))
		}
		lines = append(lines, line)
	}

	// Say what is missing from the list and why; the rest was already clean
	// or is not installed, which needs no action.
	var busy, errored []string
	for _, s := range m.scanRes {
		switch {
		case s.BusyProcess != "":
			busy = append(busy, s.Cleaner.Name())
		case s.Err != nil && len(s.Findings) == 0:
			errored = append(errored, s.Cleaner.Name())
		}
	}
	if len(busy) > 0 {
		tail.WriteString("\n" + m.wrap(StyleMuted, "Skipped, in use: "+strings.Join(busy, ", ")))
	}
	if len(errored) > 0 {
		tail.WriteString("\n" + m.wrap(StyleWarn, "Scan failed: "+strings.Join(errored, ", ")))
	}
	if m.opts.Notice != "" {
		tail.WriteString("\n" + m.wrap(StyleWarn, m.opts.Notice))
	}

	// Give the list whatever height the fixed parts leave over.
	if m.height > 0 {
		room := m.height - above - lipgloss.Height(head) - lipgloss.Height(tail.String()) - lipgloss.Height(renderFooter(m))
		lines = window(lines, cursorLine, max(room, 3))
	}
	return head + strings.Join(lines, "\n") + "\n" + tail.String()
}

// shortPath fits path on an indented row by cutting its start: the end names
// the project, which is what tells rows apart.
func (m *Model) shortPath(path string) string {
	if rest, ok := strings.CutPrefix(path, fsutil.HomeDir()+"/"); ok {
		path = "~/" + rest
	}
	const indent = 38 // everything left of the path on a cleaner row
	w := lipgloss.Width(path)
	if room := max(m.width-indent, 20); m.width > 0 && w > room {
		return ansi.TruncateLeft(path, w-room+1, "…")
	}
	return path
}

// window returns at most n lines around the cursor line, replacing the
// first or last one with a marker when more lines exist beyond it.
func window(lines []string, cursor, n int) []string {
	if len(lines) <= n {
		return lines
	}
	start := min(max(cursor-n/2, 0), len(lines)-n)
	out := slices.Clone(lines[start : start+n])
	if start > 0 {
		out[0] = StyleMuted.Render("  ↑ more")
	}
	if start+n < len(lines) {
		out[n-1] = StyleMuted.Render("  ↓ more")
	}
	return out
}

// checkbox shows whether all, some, or none of fs will be acted on.
func (m *Model) checkbox(fs []cleaner.Finding) string {
	var n int
	for _, f := range fs {
		if m.runner.WillRun(f) {
			n++
		}
	}
	switch n {
	case 0:
		return "[ ]"
	case len(fs):
		return "[" + StyleAccent.Render("✓") + "]"
	}
	return "[" + StyleAccent.Render("~") + "]"
}

// hint is the short note after a cleaner's size. Most rows need none: the
// name says it, and ? has the details.
func (m *Model) hint(s runner.ScanResult) string {
	switch f := s.Findings[0]; {
	case f.Approved && !m.runner.WillRun(f):
		return StyleMuted.Render("skipped, can't be undone")
	case s.Cleaner.Risky():
		return StyleWarn.Render("risky")
	case len(s.Findings) > 1:
		return StyleMuted.Render(fmt.Sprintf("%d folders, tab to list", len(s.Findings)))
	case s.Cleaner.Category() == cleaner.CategoryProject || s.Cleaner.Category() == cleaner.CategoryIaC:
		return StyleMuted.Render(m.shortPath(f.Path))
	}
	return ""
}

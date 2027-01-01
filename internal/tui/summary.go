package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/sachincool/cruft/internal/runner"
)

// renderSummary draws the receipt. above is the number of lines already on
// screen; the table is cut to what remains of the terminal height.
func renderSummary(m *Model, above int) string {
	var head strings.Builder

	var totalFreed int64
	for _, r := range m.execRes {
		totalFreed += r.Result.BytesFreed
	}
	dry := m.runner.IsDryRun()
	safe := m.runner.UsesTombstone()
	total := StyleAccent.Render(HumanBytes(totalFreed))

	switch {
	case dry:
		head.WriteString(fmt.Sprintf("Would free %s. Nothing was deleted.\n\n", total))
	case safe:
		head.WriteString(fmt.Sprintf("Moved %s. The space frees up after %d days.\n\n", total, m.runner.RetentionDays()))
	default:
		head.WriteString(fmt.Sprintf("Deleted %s.\n\n", total))
	}

	// Per-cleaner table. Keep rows that did no work but were skipped or
	// errored (e.g. budget exhausted) — selected items must not silently
	// vanish from the receipt.
	var problems, done []string
	for _, r := range m.execRes {
		marker, note, show := ResultRow(r)
		if !show {
			continue
		}
		line := fmt.Sprintf("  %s %-22s %s", marker, r.Cleaner.Name(), StyleAccent.Render(HumanBytes(r.Result.BytesFreed)))
		if note != "" {
			problems = append(problems, line, StyleMuted.Render("      ↳ "+note))
		} else {
			done = append(done, line)
		}
	}
	var b strings.Builder
	if !dry && !safe {
		// Measured, so it can differ from the total above.
		b.WriteString(fmt.Sprintf("Free space: %s → %s\n", HumanBytes(m.beforeFS), StyleAccent.Render(HumanBytes(m.afterFS))))
	}
	if m.snapReclaimed > 0 {
		b.WriteString(m.wrap(StyleMuted, "Removed old Time Machine local snapshots to release "+HumanBytes(m.snapReclaimed)+".") + "\n")
	}
	if safe && !dry {
		b.WriteString("Undo: " + StyleAccent.Render("cruft restore") + "\n")
	}
	tail := "\n" + b.String() + StyleMuted.Render("Press enter to quit.")

	// Problems first: on a short terminal the rest is cut to fit, so the
	// headline stays on screen. `cruft last` has the full list.
	lines := append(problems, done...)
	room := max(m.height-above-lipgloss.Height(head.String())-lipgloss.Height(tail), 3)
	if m.height > 0 && len(lines) > room {
		rest := len(lines) - room + 1
		lines = append(lines[:room-1], StyleMuted.Render(fmt.Sprintf("  … %d more lines, see `cruft last`", rest)))
	}
	return head.String() + strings.Join(lines, "\n") + "\n" + tail
}

// ResultRow returns the status marker and, unless all went well, the reason
// for one cleaner's receipt line. show is false when it had nothing to do.
func ResultRow(r runner.ExecResult) (marker, note string, show bool) {
	res := r.Result
	if r.Err != nil {
		return StyleDanger.Render("✗"), "scan failed: " + r.Err.Error(), true
	}
	if len(res.Errors) > 0 {
		note = res.Errors[0].Error()
	}
	switch {
	case res.Failed > 0:
		marker = StyleDanger.Render("✗")
	case res.Skipped > 0:
		marker = StyleMuted.Render("⏸")
	case len(res.Errors) > 0:
		marker = StyleDanger.Render("✗")
	default:
		marker = StyleAccent.Render("✓")
	}
	return marker, note, res.Findings > 0 || res.Skipped > 0 || len(res.Errors) > 0
}

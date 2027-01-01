package tui

import (
	"fmt"
	"strings"
)

func renderExecute(m *Model) string {
	var b strings.Builder
	b.WriteString(StyleTitle.Render("Cleaning…"))
	b.WriteString("  ")
	b.WriteString(StyleMuted.Render(fmt.Sprintf("%d / %d cleaners", m.execDone, m.execTotal)))
	b.WriteString("\n\n")
	if m.lastExecuted != "" {
		b.WriteString(StyleMuted.Render("finished  ") + StyleTitle.Render(m.lastExecuted) + "\n")
	}
	if m.execDone == m.execTotal && m.runner.WillReclaimSnapshots() {
		b.WriteString(StyleMuted.Render("releasing space held by Time Machine local snapshots…") + "\n")
	}
	return b.String()
}

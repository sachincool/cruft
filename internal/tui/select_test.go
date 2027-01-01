package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/sachincool/cruft/internal/cleaner"
	_ "github.com/sachincool/cruft/internal/cleaner/all"
	"github.com/sachincool/cruft/internal/runner"
)

// pickerModel is a picker showing every real cleaner with two paths each.
func pickerModel(t *testing.T, opts runner.Options) *Model {
	t.Helper()
	r, err := runner.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	m := NewModel(context.Background(), r, cleaner.All(), Options{})
	for _, c := range cleaner.All() {
		m.scanRes = append(m.scanRes, runner.ScanResult{Cleaner: c, TotalBytes: 2, Findings: []cleaner.Finding{
			{Path: "/p/" + c.Name() + "/1", Bytes: 1, Approved: true},
			{Path: "/p/" + c.Name() + "/2", Bytes: 1, Approved: true},
		}})
	}
	m.phase = phaseSelect
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m
}

func press(m *Model, key string) {
	switch key {
	case "tab":
		m.Update(tea.KeyMsg{Type: tea.KeyTab})
	case " ":
		m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	default:
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	}
}

// Moving down must visit the rows in the order they are drawn, with the
// cursor and the title always on an 80x24 screen.
func TestPickerCursorStaysVisibleAndInOrder(t *testing.T) {
	m := pickerModel(t, runner.Options{})
	for i, c := range cleaner.All() {
		v := m.View()
		if h := lipgloss.Height(v); h > 24 {
			t.Fatalf("row %d: view is %d lines tall, terminal has 24", i, h)
		}
		if w := lipgloss.Width(v); w > 110 { // list rows may be cut, prose may not
			t.Fatalf("row %d: view is %d columns wide", i, w)
		}
		if !strings.Contains(v, "What to clean") || !strings.Contains(v, "q quit") {
			t.Fatalf("row %d: header is off screen:\n%s", i, v)
		}
		var at string
		for _, line := range strings.Split(v, "\n") {
			if strings.Contains(line, "▶") {
				at = line
			}
		}
		if !strings.Contains(at, " "+c.Name()+" ") {
			t.Fatalf("row %d: cursor is on %q, want %s", i, at, c.Name())
		}
		press(m, "j")
	}
}

func TestPickerTogglesSinglePath(t *testing.T) {
	m := pickerModel(t, runner.Options{})
	press(m, "tab")
	press(m, "j")
	if v := m.View(); !strings.Contains(v, m.scanRes[0].Findings[0].Path) {
		t.Fatalf("paths are not listed:\n%s", v)
	}
	press(m, " ")
	if f := m.scanRes[0].Findings; f[0].Approved || !f[1].Approved {
		t.Fatalf("want only the first path unticked, got %+v", f)
	}
	press(m, "tab")
	if m.cursor != 0 || len(m.rows()) != len(m.scanRes) {
		t.Fatalf("collapse: cursor=%d rows=%d", m.cursor, len(m.rows()))
	}
}

func TestSafeModeExcludesShellOuts(t *testing.T) {
	m := pickerModel(t, runner.Options{UseTombstone: true, TombstoneDir: t.TempDir()})
	all := m.selectedBytes()
	m.scanRes[0].Findings[0].ShellOut = true
	if got := m.selectedBytes(); got != all-1 {
		t.Fatalf("selectedBytes = %d, want %d", got, all-1)
	}
}

func TestSummaryFitsTerminal(t *testing.T) {
	m := pickerModel(t, runner.Options{})
	for _, s := range m.scanRes {
		m.execRes = append(m.execRes, runner.ExecResult{ScanResult: s, Result: cleaner.Result{Findings: 1, Succeeded: 1}})
	}
	m.execRes[50].Result = cleaner.Result{Findings: 1, Failed: 1, Errors: []error{fmt.Errorf("boom")}}
	m.phase = phaseSummary
	v := m.View()
	if lipgloss.Height(v) > 24 || !strings.Contains(v, "boom") {
		t.Fatalf("height %d, or the failure is hidden:\n%s", lipgloss.Height(v), v)
	}
}

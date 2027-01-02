package fsutil

import (
	"context"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// AnyProcessRunning returns the first name in names for which pgrep
// finds a live process, or "" if none are running.
//
// pgrep is part of macOS base; if it's missing for some reason, this
// degrades to "no process running" (returns "") — the runner will then
// proceed, which matches the user's intent on a non-standard system.
func AnyProcessRunning(ctx context.Context, names []string) string {
	// One check for the whole list: usually nothing runs, and each pgrep
	// costs about 12 ms. Only a hit needs the per-name checks.
	if len(names) == 0 || !isRunning(ctx, names...) {
		return ""
	}
	for _, n := range names {
		if isRunning(ctx, n) {
			return n
		}
	}
	return ""
}

// isRunning reports whether a process with any of the names is running.
func isRunning(ctx context.Context, names ...string) bool {
	return len(PIDs(ctx, names...)) > 0
}

// PIDs returns the processes with any of the names.
func PIDs(ctx context.Context, names ...string) []int {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = regexp.QuoteMeta(n)
	}
	any := "(" + strings.Join(quoted, "|") + ")"
	// -a includes our own ancestors, which pgrep hides by default: without
	// it, cruft run from an editor's terminal never sees that editor.
	// -x matches the full name as a regex, hence QuoteMeta.
	byName, _ := exec.CommandContext(ctx, "pgrep", "-a", "-x", "--", any).Output()
	asScript, _ := exec.CommandContext(ctx, "pgrep", "-a", "-f", "--", scriptPattern(any)).Output()
	var pids []int
	for line := range strings.Lines(string(byName) + string(asScript)) {
		// Linux pgrep prints the command line after the PID.
		pid, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.Atoi(pid); err == nil && !slices.Contains(pids, n) {
			pids = append(pids, n)
		}
	}
	return pids
}

// Process is one row of the process table.
type Process struct {
	PID, PPID int
	Command   string // with arguments
}

// Processes lists every running process.
func Processes(ctx context.Context) ([]Process, error) {
	out, err := exec.CommandContext(ctx, "ps", "-axww", "-o", "pid=,ppid=,command=").Output()
	if err != nil {
		return nil, err
	}
	var procs []Process
	for line := range strings.Lines(string(out)) {
		pid, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		ppid, command, _ := strings.Cut(strings.TrimSpace(rest), " ")
		p := Process{Command: strings.TrimSpace(command)}
		var err1, err2 error
		p.PID, err1 = strconv.Atoi(pid)
		p.PPID, err2 = strconv.Atoi(ppid)
		if err1 == nil && err2 == nil {
			procs = append(procs, p)
		}
	}
	return procs, nil
}

// scriptPattern matches the command line of a tool (names is a regex) that is a script (brew,
// pip, pod, …). Such a process is named after its interpreter. Only flags
// may sit between interpreter and script, so a tool name that appears as a
// later argument does not match.
func scriptPattern(names string) string {
	return `^([^ ]*/)?(ba|z|da)?(sh|ruby|[Pp]ython[0-9.]*|node|php|perl)( -[^ ]+)* ([^ ]*/)?` +
		names + `(\.(rb|sh|py|c?js))?( |$)`
}

// CommandExists returns true if name is on $PATH.
func CommandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

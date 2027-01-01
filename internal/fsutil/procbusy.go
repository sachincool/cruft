package fsutil

import (
	"context"
	"os/exec"
	"regexp"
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
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = regexp.QuoteMeta(n)
	}
	any := "(" + strings.Join(quoted, "|") + ")"
	// -a includes our own ancestors, which pgrep hides by default: without
	// it, cruft run from an editor's terminal never sees that editor.
	// -x matches the full name as a regex, hence QuoteMeta.
	return exec.CommandContext(ctx, "pgrep", "-a", "-x", "--", any).Run() == nil ||
		exec.CommandContext(ctx, "pgrep", "-a", "-f", "--", scriptPattern(any)).Run() == nil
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

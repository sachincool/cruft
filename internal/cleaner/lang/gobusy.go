package lang

import (
	"context"
	"os"
	"regexp"
	"strings"

	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
)

var _, _ cleaner.BusyChecker = goCacheCleaner{}, goModCleaner{}

// goBusy is AnyProcessRunning for the Go cleaners. It leaves out the `go`
// commands cruft runs itself, as cleaners work in parallel, and the
// telemetry helper those can leave running for a moment. harmless (optional) can clear
// further `go` processes; anything it can't vouch for counts as busy.
func goBusy(ctx context.Context, names []string, harmless func(pid int, procs []fsutil.Process) bool) string {
	for _, name := range names {
		pids := fsutil.PIDs(ctx, name)
		if len(pids) == 0 {
			continue
		}
		if name != "go" {
			return name
		}
		procs, err := fsutil.Processes(ctx)
		if err != nil {
			return name
		}
		for _, pid := range pids {
			if !isOurs(pid, procs) && (harmless == nil || !harmless(pid, procs)) {
				return name
			}
		}
	}
	return ""
}

func isOurs(pid int, procs []fsutil.Process) bool {
	for _, p := range procs {
		if p.PID == pid {
			return p.PPID == os.Getpid() || strings.HasSuffix(p.Command, "go ** telemetry **")
		}
	}
	return false
}

var (
	goRunCommand = regexp.MustCompile(`^([^ ]*/)?go run( |$)`)
	// Where `go run` links a program it does not take from the build cache.
	goRunProgram = regexp.MustCompile(`^[^ ]*/go-build[0-9]+/b[0-9]+/exe/`)
)

// onlyWaiting reports whether pid is a `go run` that is done compiling and
// stays open only until the program it started exits. It no longer uses the
// build cache, and deleting a running program's file does not disturb it.
func onlyWaiting(pid int, procs []fsutil.Process, cacheDir string) bool {
	isGoRun, started := false, false
	for _, p := range procs {
		if p.PID == pid {
			isGoRun = goRunCommand.MatchString(p.Command)
		}
		if p.PPID != pid {
			continue
		}
		fromCache := cacheDir != "" && strings.HasPrefix(p.Command, cacheDir+"/")
		if !fromCache && !goRunProgram.MatchString(p.Command) {
			return false // still compiling, or something we don't know
		}
		started = true
	}
	return isGoRun && started
}

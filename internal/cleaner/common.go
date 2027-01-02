package cleaner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sachincool/cruft/internal/fsutil"
	"github.com/sachincool/cruft/internal/tombstone"
)

// PathCleaner is a reusable building block for cleaners that just need
// to delete (or tombstone) a fixed set of directories under $HOME.
//
// Concrete cleaners embed it (or just construct one) and rely on the
// shared Scan/Execute implementation. Shell-out cleaners (brew, docker)
// use ExecuteEach directly instead.
type PathCleaner struct {
	NameValue     string
	CategoryValue Category
	Desc          string
	IsRisky       bool
	// RiskReasonValue is the short human-readable explanation of *why*
	// this cleaner is risky. Required when IsRisky=true; ignored otherwise.
	// Examples: "may corrupt VM if running", "forces multi-minute re-index".
	RiskReasonValue string
	// Paths is the set of absolute (or ~-prefixed) paths this cleaner
	// owns and is allowed to remove. Doubles as the SafeRemove whitelist.
	// A "*" matches one path element, e.g. "~/.gem/ruby/*/cache".
	Paths []string
	// DetectCmd, if non-empty, requires this command to be on $PATH
	// before Detect returns true.
	DetectCmd string
	// DetectAnyPath: if true, Detect returns true when ANY of Paths
	// exists (default false → all must exist).
	DetectAnyPath bool
	// BusyProcs are process names to check via pgrep.
	BusyProcs []string
	// Reason is the human-readable Finding.Reason.
	Reason string
}

func (p *PathCleaner) Name() string            { return p.NameValue }
func (p *PathCleaner) Category() Category      { return p.CategoryValue }
func (p *PathCleaner) Description() string     { return p.Desc }
func (p *PathCleaner) Risky() bool             { return p.IsRisky }
func (p *PathCleaner) RiskReason() string      { return p.RiskReasonValue }
func (p *PathCleaner) BusyProcesses() []string { return p.BusyProcs }

// BusyChecker is an optional interface for cleaners that need more than a
// process name to tell whether their tool is using the cache.
type BusyChecker interface {
	// Busy returns the name of the process in the way, or "".
	Busy(ctx context.Context) string
}

// Busy returns the process that should make c skip this run, or "".
func Busy(ctx context.Context, c Cleaner) string {
	if b, ok := c.(BusyChecker); ok {
		return b.Busy(ctx)
	}
	return fsutil.AnyProcessRunning(ctx, c.BusyProcesses())
}

// expandPaths resolves ~ and glob patterns in Paths.
func (p *PathCleaner) expandPaths() []string {
	var out []string
	for _, path := range p.Paths {
		if !strings.Contains(path, "*") {
			out = append(out, fsutil.Expand(path))
			continue
		}
		matches, _ := filepath.Glob(fsutil.Expand(path)) // only errors on a malformed pattern
		out = append(out, matches...)
	}
	return out
}

func (p *PathCleaner) Detect(ctx context.Context) bool {
	if p.DetectCmd != "" && !fsutil.CommandExists(p.DetectCmd) {
		return false
	}
	paths := p.expandPaths()
	if len(paths) == 0 {
		return false
	}
	if p.DetectAnyPath {
		for _, path := range paths {
			if fsutil.Exists(path) {
				return true
			}
		}
		return false
	}
	for _, path := range paths {
		if !fsutil.Exists(path) {
			return false
		}
	}
	return true
}

// Scan returns one Finding per path that exists and is non-empty.
func (p *PathCleaner) Scan(ctx context.Context, opts ScanOpts) ([]Finding, error) {
	var out []Finding
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, path := range p.expandPaths() {
		// A cache the user symlinked elsewhere (e.g. to an external drive)
		// is left alone: removing the link frees nothing and would send
		// the tool back to writing on the internal disk.
		if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink != 0 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			size, err := fsutil.Size(ctx, path)
			if err != nil || size == 0 {
				return
			}
			f := Finding{
				Path:   path,
				Bytes:  size,
				Reason: p.Reason,
				Risky:  p.IsRisky,
			}
			mu.Lock()
			out = append(out, f)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out, nil
}

// Execute deletes (or tombstones) each approved finding's Path.
func (p *PathCleaner) Execute(ctx context.Context, findings []Finding, opts ExecOpts) (Result, error) {
	whitelist := p.expandPaths()
	return ExecuteEach(ctx, p.NameValue, findings, opts, func(f Finding) error {
		return RemovePath(p.NameValue, f.Path, whitelist, opts)
	}), nil
}

// ExecuteEach runs remove once per finding and does the bookkeeping every
// cleaner needs: dry-run, cancellation, counters, and one audit entry each.
func ExecuteEach(ctx context.Context, name string, findings []Finding, opts ExecOpts, remove func(Finding) error) Result {
	res := Result{Findings: len(findings)}
	for _, f := range findings {
		if ctx.Err() != nil {
			break
		}
		entry := AuditEntry{
			Timestamp:  time.Now(),
			RunID:      opts.RunID,
			Cleaner:    name,
			Path:       f.Path,
			Bytes:      f.Bytes,
			DryRun:     opts.DryRun,
			Tombstoned: opts.UseTombstone,
		}
		if !opts.DryRun {
			if err := remove(f); err != nil {
				res.Failed++
				res.Errors = append(res.Errors, err)
				entry.Error = err.Error()
				opts.AuditLog.Record(entry)
				continue
			}
		}
		entry.Success = true
		opts.AuditLog.Record(entry)
		res.Succeeded++
		res.BytesFreed += f.Bytes
	}
	return res
}

// RemovePath deletes path, or moves it to the tombstone in safe mode,
// after checking that it still resolves inside whitelist.
func RemovePath(name, path string, whitelist []string, opts ExecOpts) error {
	if ok, err := fsutil.IsUnder(path, whitelist); err != nil || !ok {
		return fmt.Errorf("refused: %w: %s", fsutil.ErrOutsideWhitelist, path)
	}
	if opts.UseTombstone {
		_, err := tombstone.New(opts.TombstoneDir).Bury(opts.RunID, name, path)
		return err
	}
	return fsutil.SafeRemove(path, whitelist)
}

// ScanStale returns one Finding per stale dirName directory under the
// search roots. label prefixes the reason; skip (optional) vetoes a
// directory that holds something which cannot be regenerated.
func ScanStale(ctx context.Context, opts ScanOpts, dirName string, markers []string, label string, skip func(context.Context, string) bool) ([]Finding, error) {
	stale, err := fsutil.FindStaleDirs(ctx, opts.SearchRoots, dirName, markers, opts.StaleDays)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, d := range stale {
		if skip != nil && skip(ctx, d.Path) {
			continue
		}
		size, err := fsutil.Size(ctx, d.Path)
		if err != nil || size == 0 {
			continue
		}
		out = append(out, Finding{
			Path:   d.Path,
			Bytes:  size,
			Reason: fmt.Sprintf("%sproject untouched %dd in %s", label, d.AgeDays, d.ProjectDir),
		})
	}
	return out, nil
}

// ExecuteStale removes findings from ScanStale. The basename is re-checked
// so a finding can never point at anything but a directory of a known name.
func ExecuteStale(ctx context.Context, name string, wantBases []string, findings []Finding, opts ExecOpts) Result {
	return ExecuteEach(ctx, name, findings, opts, func(f Finding) error {
		if !slices.Contains(wantBases, filepath.Base(f.Path)) {
			return fmt.Errorf("refused: %s is not a known %s directory", f.Path, name)
		}
		return RemovePath(name, f.Path, []string{f.Path}, opts)
	})
}

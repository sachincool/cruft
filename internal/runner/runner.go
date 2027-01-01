// Package runner orchestrates the scan and execute phases.
//
// Phase order: Detect → BusyProcesses check → Scan (parallel) →
// (caller-driven Approve filter) → Execute (parallel) → Result.
package runner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/sachincool/cruft/internal/audit"
	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
	"github.com/sachincool/cruft/internal/tombstone"
)

// ScanResult is what one cleaner produced during the scan phase.
type ScanResult struct {
	Cleaner      cleaner.Cleaner
	Findings     []cleaner.Finding
	TotalBytes   int64
	Err          error
	NotInstalled bool
	BusyProcess  string // non-empty → skipped because this process is running
}

// ExecResult adds the execute outcome to a ScanResult.
type ExecResult struct {
	ScanResult
	Result cleaner.Result
}

// Options configures a Runner.
type Options struct {
	MaxParallel  int
	StaleDays    int
	SearchRoots  []string
	DryRun       bool
	UseTombstone bool
	TombstoneDir string
	// RetentionDays is how long --safe deletions stay restorable.
	RetentionDays int
	// ReclaimSnapshots thins local snapshots after a live run so deleted
	// space actually frees (--reclaim-snapshots).
	ReclaimSnapshots bool
	AuditDir         string
	Budget           int64 // bytes; 0 = unlimited
	// AutoApproveRisky controls whether findings from risky cleaners
	// are pre-approved for execute. Default false — risky cleaners are
	// still scanned (so they're visible in TUI/summary) but their
	// findings stay unapproved until the user toggles them in the TUI
	// or re-runs with --include-risky.
	AutoApproveRisky bool
}

// Runner is the orchestrator. One instance per `cruft` invocation.
type Runner struct {
	opts     Options
	runID    string
	auditLog *audit.Log
	budget   *Budget
}

// New constructs a runner. opts may be the zero value; sensible
// defaults are applied.
func New(opts Options) (*Runner, error) {
	if opts.MaxParallel <= 0 {
		opts.MaxParallel = 4
	}
	if opts.StaleDays <= 0 {
		opts.StaleDays = 30
	}
	if opts.RetentionDays <= 0 {
		opts.RetentionDays = 7
	}
	// Millisecond precision: two invocations in the same second must not
	// share an audit file or tombstone run dir.
	runID := time.Now().UTC().Format("20060102T150405.000Z")
	r := &Runner{
		opts:   opts,
		runID:  runID,
		budget: NewBudget(opts.Budget),
	}
	if opts.AuditDir != "" {
		log, err := audit.Open(opts.AuditDir, runID)
		if err != nil {
			return nil, fmt.Errorf("runner: open audit log: %w", err)
		}
		r.auditLog = log
	}
	return r, nil
}

// RunID is the timestamp identifier for this runner invocation.
func (r *Runner) RunID() string { return r.runID }

// AuditPath returns the audit-log file path ("" if disabled).
func (r *Runner) AuditPath() string {
	if r.auditLog == nil {
		return ""
	}
	return r.auditLog.Path()
}

// TombstoneRoot returns the per-run tombstone directory ("" unless in safe mode).
func (r *Runner) TombstoneRoot() string {
	if !r.opts.UseTombstone {
		return ""
	}
	return filepath.Join(r.opts.TombstoneDir, r.runID)
}

// Close releases the audit log.
func (r *Runner) Close() error {
	if r.auditLog != nil {
		return r.auditLog.Close()
	}
	return nil
}

// Scan runs Detect → busy-check → Scan for each cleaner in parallel.
// Per-cleaner errors are captured on the ScanResult; the function
// returns nil unless ctx is cancelled.
func (r *Runner) Scan(ctx context.Context, cleaners []cleaner.Cleaner, progress func(ScanResult)) ([]ScanResult, error) {
	results := make([]ScanResult, len(cleaners))
	pool := NewPool(r.opts.MaxParallel)
	var mu sync.Mutex
	idxByName := map[string]int{}
	for i, c := range cleaners {
		idxByName[c.Name()] = i
		results[i].Cleaner = c
	}
	for _, c := range cleaners {
		c := c
		pool.Go(ctx, func(ctx context.Context) error {
			res := ScanResult{Cleaner: c}
			defer func() {
				mu.Lock()
				results[idxByName[c.Name()]] = res
				mu.Unlock()
				if progress != nil {
					progress(res)
				}
			}()
			if !c.Detect(ctx) {
				res.NotInstalled = true
				return nil
			}
			if busy := fsutil.AnyProcessRunning(ctx, c.BusyProcesses()); busy != "" {
				res.BusyProcess = busy
				return nil
			}
			findings, err := c.Scan(ctx, cleaner.ScanOpts{
				StaleDays:   r.opts.StaleDays,
				SearchRoots: r.opts.SearchRoots,
			})
			if err != nil {
				res.Err = err
				return nil
			}
			// Default Approved=true for every non-Risky finding so
			// non-interactive flows work without an explicit approval step.
			// Risky findings stay unapproved unless AutoApproveRisky is on
			// (set by --include-risky or --profile aggressive). The TUI
			// can override either way per finding.
			for i := range findings {
				if r.opts.AutoApproveRisky {
					findings[i].Approved = true
				} else {
					findings[i].Approved = !findings[i].Risky
				}
				res.TotalBytes += findings[i].Bytes
			}
			res.Findings = findings
			return nil
		})
	}
	_ = pool.Wait()
	if err := ctx.Err(); err != nil {
		return results, err
	}
	return results, nil
}

// Execute runs each cleaner's approved findings in parallel. Each
// cleaner appears at most once in scans (registry names are unique), so
// no cleaner ever runs concurrently with itself.
//
// When a byte budget is set, execution is serialised: the budget is
// checked as each job starts, and with N jobs running in parallel all
// N would pass the check before any of them records freed bytes —
// overshooting a "stop once this much is reclaimed" cap by up to N
// full cleaners.
func (r *Runner) Execute(ctx context.Context, scans []ScanResult, progress func(ExecResult)) []ExecResult {
	results := make([]ExecResult, len(scans))
	for i, s := range scans {
		results[i].ScanResult = s
	}
	parallel := r.opts.MaxParallel
	if r.budget.Limited() {
		parallel = 1
	}
	pool := NewPool(parallel)
	var mu sync.Mutex

	// Filter scans down to those with at least one finding to run.
	type job struct {
		idx      int
		approved []cleaner.Finding
	}
	var jobs []job
	for i, s := range scans {
		if s.Err != nil || s.NotInstalled || s.BusyProcess != "" {
			continue
		}
		var ap []cleaner.Finding
		for _, f := range s.Findings {
			if r.WillRun(f) {
				ap = append(ap, f)
			} else if f.Approved {
				results[i].Result.Skipped++
				results[i].Result.Errors = []error{errNotRestorable}
			}
		}
		if len(ap) > 0 {
			jobs = append(jobs, job{idx: i, approved: ap})
		}
	}

	var auditSink cleaner.AuditSink = audit.NopSink{}
	if r.auditLog != nil {
		auditSink = r.auditLog
	}

	if r.opts.UseTombstone && !r.opts.DryRun && len(jobs) > 0 {
		// On failure the run still expires, by its modification time.
		_ = tombstone.New(r.opts.TombstoneDir).SetExpiry(r.runID, time.Now().AddDate(0, 0, r.opts.RetentionDays))
	}

	for _, j := range jobs {
		j := j
		pool.Go(ctx, func(ctx context.Context) error {
			if r.budget.Exhausted() {
				mu.Lock()
				results[j.idx].Result = cleaner.Result{
					Skipped: len(j.approved),
					Errors:  []error{errors.New("budget exhausted")},
				}
				mu.Unlock()
				if progress != nil {
					progress(results[j.idx])
				}
				return nil
			}
			// Scan checked this too, but the user may have started the tool
			// while the confirm prompt was waiting.
			if !r.opts.DryRun {
				if busy := fsutil.AnyProcessRunning(ctx, results[j.idx].Cleaner.BusyProcesses()); busy != "" {
					mu.Lock()
					results[j.idx].BusyProcess = busy
					results[j.idx].Result = cleaner.Result{
						Skipped: len(j.approved),
						Errors:  []error{fmt.Errorf("skipped: %s is running now", busy)},
					}
					mu.Unlock()
					if progress != nil {
						progress(results[j.idx])
					}
					return nil
				}
			}
			start := time.Now()
			res, err := results[j.idx].Cleaner.Execute(ctx, j.approved, cleaner.ExecOpts{
				DryRun:       r.opts.DryRun,
				UseTombstone: r.opts.UseTombstone,
				TombstoneDir: r.opts.TombstoneDir,
				AuditLog:     auditSink,
				RunID:        r.runID,
			})
			res.DurationMS = time.Since(start).Milliseconds()
			if err != nil {
				res.Errors = append(res.Errors, err)
			}
			r.budget.Add(res.BytesFreed)
			mu.Lock()
			results[j.idx].Result = res
			mu.Unlock()
			if progress != nil {
				progress(results[j.idx])
			}
			return nil
		})
	}
	_ = pool.Wait()
	return results
}

// errNotRestorable marks findings that safe mode skipped.
var errNotRestorable = errors.New("skipped: its own tool deletes the files, so --safe could not restore them")

// WillRun reports whether Execute would act on f. In safe mode, approved
// shell-out findings are left alone: the upstream tool deletes for good,
// and safe mode promises that everything it removes can be restored.
func (r *Runner) WillRun(f cleaner.Finding) bool {
	return f.Approved && !(r.opts.UseTombstone && f.ShellOut)
}

// ReclaimSnapshots thins local snapshots on / that still hold the space
// results freed, and returns the bytes recovered.
func (r *Runner) ReclaimSnapshots(ctx context.Context, results []ExecResult) int64 {
	if !r.WillReclaimSnapshots() {
		return 0
	}
	return fsutil.ReclaimLocalSnapshots(ctx, "/", snapshotTarget(results))
}

// WillReclaimSnapshots reports whether a run now would end by thinning
// snapshots. Dry runs free nothing, and safe mode only moves files.
func (r *Runner) WillReclaimSnapshots() bool {
	return r.opts.ReclaimSnapshots && !r.opts.DryRun && !r.opts.UseTombstone
}

// snapshotTarget sums what results freed on this volume.
func snapshotTarget(results []ExecResult) int64 {
	var freed int64
	for _, x := range results {
		if !slices.ContainsFunc(x.Findings, func(f cleaner.Finding) bool { return f.InVM }) {
			freed += x.Result.BytesFreed
		}
	}
	return freed
}

// RetentionDays is how long --safe deletions stay restorable.
func (r *Runner) RetentionDays() int { return r.opts.RetentionDays }

// IsDryRun reports whether the runner is in dry-run mode.
func (r *Runner) IsDryRun() bool { return r.opts.DryRun }

// UsesTombstone reports whether the runner moves files to tombstone
// rather than deleting them outright.
func (r *Runner) UsesTombstone() bool { return r.opts.UseTombstone }

// SetDryRun flips the runner's dry-run state. Used by the TUI to let
// users toggle preview-vs-real mid-session without quitting.
func (r *Runner) SetDryRun(b bool) { r.opts.DryRun = b }

// SetSafe enables/disables the tombstone safety net mid-session.
func (r *Runner) SetSafe(b bool) { r.opts.UseTombstone = b }

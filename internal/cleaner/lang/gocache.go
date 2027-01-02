package lang

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
)

type goCacheCleaner struct{}

func init() { cleaner.Register(&goCacheCleaner{}) }

func (goCacheCleaner) Name() string               { return "gocache" }
func (goCacheCleaner) Category() cleaner.Category { return cleaner.CategoryLangPkg }
func (goCacheCleaner) Description() string {
	return "Go build cache ($GOCACHE): compiled packages and cached test results. Keeps downloaded modules and fuzzing inputs. The next `go build` recompiles everything once, which can take minutes on large projects."
}
func (goCacheCleaner) Risky() bool        { return false }
func (goCacheCleaner) RiskReason() string { return "" }

// gopls and golangci-lint read files out of the build cache after the `go`
// process that wrote them has exited.
func (goCacheCleaner) BusyProcesses() []string { return []string{"go", "gopls", "golangci-lint"} }

func (c goCacheCleaner) Busy(ctx context.Context) string {
	return goBusy(ctx, c.BusyProcesses(), func(pid int, procs []fsutil.Process) bool {
		return onlyWaiting(pid, procs, buildCacheDir(ctx))
	})
}

func (goCacheCleaner) Detect(ctx context.Context) bool {
	return fsutil.CommandExists("go") && buildCacheDir(ctx) != ""
}

func buildCacheDir(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "go", "env", "GOCACHE").Output()
	if err != nil {
		return ""
	}
	dir := strings.TrimSpace(string(out))
	// GOCACHE=off is a setting, not a path.
	if !filepath.IsAbs(dir) || !fsutil.Exists(dir) {
		return ""
	}
	return dir
}

func (goCacheCleaner) Scan(ctx context.Context, opts cleaner.ScanOpts) ([]cleaner.Finding, error) {
	dir := buildCacheDir(ctx)
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	// `go clean -cache` only removes the 00–ff subdirectories, so count
	// just those: fuzz/ stays and must not show up as reclaimable.
	var size int64
	for _, e := range entries {
		if ok, _ := filepath.Match("[0-9a-f][0-9a-f]", e.Name()); !ok {
			continue
		}
		n, err := fsutil.Size(ctx, filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		size += n
	}
	if size == 0 {
		return nil, nil
	}
	return []cleaner.Finding{{
		Path:     dir,
		Bytes:    size,
		Reason:   "go build cache (recompiled on next build)",
		ShellOut: true, // `go clean -cache` can't be tombstoned
	}}, nil
}

func (goCacheCleaner) Execute(ctx context.Context, findings []cleaner.Finding, opts cleaner.ExecOpts) (cleaner.Result, error) {
	return cleaner.ExecuteEach(ctx, "gocache", findings, opts, func(f cleaner.Finding) error {
		cmd := exec.CommandContext(ctx, "go", "clean", "-cache")
		// Pin the directory the user approved.
		cmd.Env = append(os.Environ(), "GOCACHE="+f.Path)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("go clean -cache: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}), nil
}

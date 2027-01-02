package lang

import (
	"context"
	"os/exec"
	"strings"

	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
)

type goModCleaner struct{}

func init() { cleaner.Register(&goModCleaner{}) }

func (goModCleaner) Name() string               { return "gomod" }
func (goModCleaner) Category() cleaner.Category { return cleaner.CategoryLangPkg }
func (goModCleaner) Description() string {
	return "Go module download cache ($GOMODCACHE). Next `go build` re-downloads all modules — can be slow (5–20 GB common)."
}
func (goModCleaner) Risky() bool             { return false }
func (goModCleaner) RiskReason() string      { return "" }
func (goModCleaner) BusyProcesses() []string { return []string{"go", "gopls"} }

func (c goModCleaner) Busy(ctx context.Context) string {
	// A program started with `go run` may still read files from its modules.
	return goBusy(ctx, c.BusyProcesses(), nil)
}

func (goModCleaner) Detect(ctx context.Context) bool {
	if !fsutil.CommandExists("go") {
		return false
	}
	return modCacheDir(ctx) != ""
}

func modCacheDir(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "go", "env", "GOMODCACHE").Output()
	if err != nil {
		return ""
	}
	dir := strings.TrimSpace(string(out))
	if dir == "" || !fsutil.Exists(dir) {
		return ""
	}
	return dir
}

func (goModCleaner) Scan(ctx context.Context, opts cleaner.ScanOpts) ([]cleaner.Finding, error) {
	dir := modCacheDir(ctx)
	if dir == "" {
		return nil, nil
	}
	size, err := fsutil.Size(ctx, dir)
	if err != nil || size == 0 {
		return nil, err
	}
	return []cleaner.Finding{{
		Path:   dir,
		Bytes:  size,
		Reason: "go module cache (re-download next build)",
		// Cleaned via `go clean -modcache` (the cache is read-only on
		// disk), so it can never be tombstoned; the flag makes the
		// runner skip it in safe mode.
		ShellOut: true,
	}}, nil
}

func (goModCleaner) Execute(ctx context.Context, findings []cleaner.Finding, opts cleaner.ExecOpts) (cleaner.Result, error) {
	return cleaner.ExecuteEach(ctx, "gomod", findings, opts, func(cleaner.Finding) error {
		// Go modcache files are read-only; the cleanest way is `go clean -modcache`.
		return exec.CommandContext(ctx, "go", "clean", "-modcache").Run()
	}), nil
}

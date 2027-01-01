package iac

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/sachincool/cruft/internal/cleaner"
)

type tgCleaner struct{}

func init() { cleaner.Register(&tgCleaner{}) }

func (tgCleaner) Name() string               { return "terragrunt" }
func (tgCleaner) Category() cleaner.Category { return cleaner.CategoryIaC }
func (tgCleaner) Description() string {
	return "Stale .terragrunt-cache/ directories under projects you haven't touched in --stale-days. Caches that hold local Terraform state are kept."
}
func (tgCleaner) Risky() bool                     { return false }
func (tgCleaner) RiskReason() string              { return "" }
func (tgCleaner) BusyProcesses() []string         { return []string{"terragrunt", "terraform"} }
func (tgCleaner) Detect(ctx context.Context) bool { return true }

func (tgCleaner) Scan(ctx context.Context, opts cleaner.ScanOpts) ([]cleaner.Finding, error) {
	return cleaner.ScanStale(ctx, opts, ".terragrunt-cache", []string{".hcl"}, "", hasLocalState)
}

// hasLocalState reports whether dir holds real Terraform state. Without a
// remote backend, terragrunt runs terraform inside the cache, so the only
// copy of the state lives there. .terraform/terraform.tfstate is just a
// pointer to the backend and does not count. Unreadable entries count as
// state: when in doubt, keep the directory.
func hasLocalState(_ context.Context, dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		isState := err == nil && !d.IsDir() &&
			(strings.HasSuffix(p, ".tfstate") || strings.HasSuffix(p, ".tfstate.backup")) &&
			filepath.Base(filepath.Dir(p)) != ".terraform"
		if err != nil || isState {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func (tgCleaner) Execute(ctx context.Context, findings []cleaner.Finding, opts cleaner.ExecOpts) (cleaner.Result, error) {
	return cleaner.ExecuteStale(ctx, "terragrunt", []string{".terragrunt-cache"}, findings, opts), nil
}

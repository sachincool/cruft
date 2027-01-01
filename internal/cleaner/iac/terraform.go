package iac

import (
	"context"

	"github.com/sachincool/cruft/internal/cleaner"
)

type tfCleaner struct{}

func init() { cleaner.Register(&tfCleaner{}) }

func (tfCleaner) Name() string               { return "terraform" }
func (tfCleaner) Category() cleaner.Category { return cleaner.CategoryIaC }
func (tfCleaner) Description() string {
	return "Stale .terraform/ provider caches under projects you haven't touched in --stale-days. Real state is in your remote backend; only the local plugin cache is removed."
}
func (tfCleaner) Risky() bool             { return false }
func (tfCleaner) RiskReason() string      { return "" }
func (tfCleaner) BusyProcesses() []string { return []string{"terraform"} }

func (tfCleaner) Detect(ctx context.Context) bool {
	// We don't require the terraform binary — we're only cleaning
	// directories left behind by it.
	return true
}

func (tfCleaner) Scan(ctx context.Context, opts cleaner.ScanOpts) ([]cleaner.Finding, error) {
	return cleaner.ScanStale(ctx, opts, ".terraform", []string{".tf"}, "", nil)
}

func (tfCleaner) Execute(ctx context.Context, findings []cleaner.Finding, opts cleaner.ExecOpts) (cleaner.Result, error) {
	return cleaner.ExecuteStale(ctx, "terraform", []string{".terraform"}, findings, opts), nil
}

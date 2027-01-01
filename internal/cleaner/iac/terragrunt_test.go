package iac

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sachincool/cruft/internal/cleaner"
)

func TestTerragruntKeepsCachesWithLocalState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir()) // findings have resolved paths
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().AddDate(0, 0, -90)
	write := func(rel string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	write("local/terragrunt.hcl")
	write("local/.terragrunt-cache/a/b/terraform.tfstate")
	write("remote/terragrunt.hcl")
	write("remote/.terragrunt-cache/a/b/.terraform/terraform.tfstate") // backend pointer only

	got, err := tgCleaner{}.Scan(context.Background(), cleaner.ScanOpts{StaleDays: 30, SearchRoots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "remote", ".terragrunt-cache"); len(got) != 1 || got[0].Path != want {
		t.Fatalf("findings = %+v, want only %s", got, want)
	}
}

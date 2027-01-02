package lang

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sachincool/cruft/internal/cleaner"
)

type nopAudit struct{}

func (nopAudit) Record(cleaner.AuditEntry) {}

func TestGoCache(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOCACHE", dir)
	object := filepath.Join(dir, "0a", "object-d")
	fuzz := filepath.Join(dir, "fuzz", "example.com", "input")
	for _, f := range []string{object, fuzz} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ctx := context.Background()
	c := goCacheCleaner{}
	if !c.Detect(ctx) {
		t.Fatal("existing cache not detected")
	}
	found, err := c.Scan(ctx, cleaner.ScanOpts{})
	if err != nil || len(found) != 1 {
		t.Fatalf("Scan = %+v, %v; want one finding", found, err)
	}
	if f := found[0]; f.Path != dir || f.Bytes != 4 || !f.ShellOut {
		t.Fatalf("finding = %+v; want %s, 4 bytes (without fuzz/), ShellOut", f, dir)
	}

	if _, err := c.Execute(ctx, found, cleaner.ExecOpts{DryRun: true, AuditLog: nopAudit{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(object); err != nil {
		t.Fatal("dry run deleted the cache")
	}

	res, err := c.Execute(ctx, found, cleaner.ExecOpts{AuditLog: nopAudit{}})
	if err != nil || res.Succeeded != 1 || res.BytesFreed != 4 {
		t.Fatalf("Execute = %+v, %v", res, err)
	}
	if _, err := os.Stat(object); !os.IsNotExist(err) {
		t.Fatal("build cache entry was not deleted")
	}
	if _, err := os.Stat(fuzz); err != nil {
		t.Fatal("fuzzing input was deleted")
	}
	if found, err := c.Scan(ctx, cleaner.ScanOpts{}); err != nil || len(found) != 0 {
		t.Fatalf("Scan after cleaning = %+v, %v; want nothing", found, err)
	}
}

func TestGoCacheOff(t *testing.T) {
	t.Setenv("GOCACHE", "off")
	if (goCacheCleaner{}).Detect(context.Background()) {
		t.Fatal("GOCACHE=off must not be detected as a cache")
	}
}

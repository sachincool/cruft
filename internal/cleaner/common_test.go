package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

type sink struct{ entries []AuditEntry }

func (s *sink) Record(e AuditEntry) { s.entries = append(s.entries, e) }

func TestPathCleaner(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	real := filepath.Join(home, "cache")
	elsewhere := filepath.Join(home, "external")
	for _, d := range []string{real, elsewhere} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "f"), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(home, "linked")
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Fatal(err)
	}
	p := &PathCleaner{NameValue: "x", Paths: []string{"~/cache", "~/linked"}}
	ctx := context.Background()
	found, err := p.Scan(ctx, ScanOpts{})
	if err != nil || len(found) != 1 || found[0].Path != real {
		t.Fatalf("Scan = %+v, %v; want only the real directory", found, err)
	}

	log := &sink{}
	if res, _ := p.Execute(ctx, found, ExecOpts{DryRun: true, AuditLog: log}); res.Succeeded != 1 {
		t.Fatalf("dry run = %+v", res)
	}
	if _, err := os.Stat(real); err != nil {
		t.Fatal("dry run deleted the directory")
	}
	res, _ := p.Execute(ctx, append(found, Finding{Path: home}), ExecOpts{AuditLog: log})
	if _, err := os.Stat(real); !os.IsNotExist(err) {
		t.Fatal("approved directory was not deleted")
	}
	if _, err := os.Stat(home); err != nil || res.Succeeded != 1 || res.Failed != 1 {
		t.Fatalf("path outside the whitelist was not refused: %+v", res)
	}
	if len(log.entries) != 3 {
		t.Fatalf("audit entries = %d, want 3", len(log.entries))
	}
}

func TestPathCleanerGlob(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, d := range []string{"IDE1/caches", "IDE1/LocalHistory"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, d, "f"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &PathCleaner{NameValue: "x", Paths: []string{"~/*/caches", "~/*/index"}, DetectAnyPath: true}
	ctx := context.Background()
	if !p.Detect(ctx) {
		t.Fatal("not detected")
	}
	found, _ := p.Scan(ctx, ScanOpts{})
	if res, _ := p.Execute(ctx, found, ExecOpts{AuditLog: &sink{}}); res.Succeeded != 1 {
		t.Fatalf("Execute = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(home, "IDE1", "LocalHistory", "f")); err != nil {
		t.Fatal("a sibling of the matched directory was deleted")
	}
}

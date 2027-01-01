package project

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/sachincool/cruft/internal/cleaner"
)

func TestScanKeepsCommittedAndLibraryDirs(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir()) // findings have resolved paths
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	old := time.Now().AddDate(0, 0, -90)
	write := func(rel string) {
		t.Helper()
		p := filepath.Join(home, rel)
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
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", filepath.Join(home, "app")}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write("app/go.mod")
	write("app/package.json")
	write("app/vendor/lib/patched.go") // committed
	write("app/node_modules/a/i.js")   // not committed
	git("init", "-q")
	git("add", "go.mod", "package.json", "vendor")
	write("plain/package.json") // no repository at all
	write("plain/dist/out.js")
	write("Library/Application Support/SomeApp/package.json")
	write("Library/Application Support/SomeApp/node_modules/a/i.js")

	got, err := artifactsCleaner{}.Scan(context.Background(), cleaner.ScanOpts{StaleDays: 30, SearchRoots: []string{home}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		filepath.Join(home, "app", "node_modules"): true,
		filepath.Join(home, "plain", "dist"):       true,
	}
	for _, f := range got {
		if !want[f.Path] {
			t.Errorf("unexpected finding %s", f.Path)
		}
		delete(want, f.Path)
	}
	if len(want) != 0 {
		t.Errorf("missing findings: %v", want)
	}
}

package fsutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFindStaleDirsSkipsLibraryHoweverHomeIsSpelled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := time.Now().AddDate(0, 0, -90)
	for _, d := range []string{"Library/App", "code/app"} {
		if err := os.MkdirAll(filepath.Join(home, d, "node_modules"), 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(home, d, "package.json")
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	for _, root := range []string{"~", home, ".", "./code/..", link} {
		got, err := FindStaleDirs(context.Background(), []string{root}, "node_modules", []string{"package.json"}, 30)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || !filepath.IsAbs(got[0].Path) || !strings.HasSuffix(got[0].Path, "/code/app/node_modules") {
			t.Errorf("root %q: got %+v, want only code/app/node_modules", root, got)
		}
	}
}

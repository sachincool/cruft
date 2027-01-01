package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
	"github.com/sachincool/cruft/internal/runner"
	"github.com/sachincool/cruft/internal/tombstone"
)

// Stdin is not a terminal under `go test`, so these run as a script would.
func TestRunNeedsConfirmation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cache := filepath.Join(home, ".cache", "prisma")
	expired := filepath.Join(home, ".local", "share", "cruft", "tombstone", "old")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tombstone.New(filepath.Dir(expired)).SetExpiry("old", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) error {
		cmd := root()
		cmd.SetArgs(append([]string{"run", "--reclaim-snapshots=false"}, args...))
		return cmd.Execute()
	}

	if err := run("prisma"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("err = %v, want a refusal that names --yes", err)
	}
	if err := run("--all", "prisma", "--yes"); err == nil {
		t.Fatal("--all with cleaner names must be rejected")
	}
	if err := run("prisma", "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if !fsutil.Exists(cache) || !fsutil.Exists(expired) {
		t.Fatal("a refused or dry run changed something on disk")
	}
	if err := run("prisma", "--yes"); err != nil {
		t.Fatal(err)
	}
	if fsutil.Exists(cache) || fsutil.Exists(expired) {
		t.Fatal("--yes must delete the cache and sweep the expired run")
	}
}

func TestConfirmRun(t *testing.T) {
	r, err := runner.New(runner.Options{})
	if err != nil {
		t.Fatal(err)
	}
	scans := []runner.ScanResult{{
		Cleaner:  cleaner.ByName("npm"),
		Findings: []cleaner.Finding{{Path: "/some/path", Bytes: 1, Approved: true}},
	}}
	for in, want := range map[string]bool{"y\n": true, "YES\n": true, "\n": false, "n\n": false, "": false} {
		var out bytes.Buffer
		if got := confirmRun(r, scans, strings.NewReader(in), &out); got != want {
			t.Errorf("answer %q = %v, want %v", in, got, want)
		}
		if !strings.Contains(out.String(), "/some/path") {
			t.Error("prompt does not list the path")
		}
	}
}

func TestSummaryOffersOnlyRiskyCleanersNotOptedInto(t *testing.T) {
	r, err := runner.New(runner.Options{UseTombstone: true, TombstoneDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	summary := func(approved bool) string {
		scans := []runner.ScanResult{{
			Cleaner:  cleaner.ByName("docker-volumes"),
			Findings: []cleaner.Finding{{Bytes: 1, Risky: true, ShellOut: true, Approved: approved}},
		}}
		results := r.Execute(context.Background(), scans, nil)
		rd, wr, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		stdout := os.Stdout
		os.Stdout = wr
		printSummary(results, r, 0, 0, 0)
		os.Stdout = stdout
		wr.Close()
		out, err := io.ReadAll(rd)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	const offer = "Add `--include-risky`"
	if out := summary(true); strings.Contains(out, offer) || !strings.Contains(out, "--safe could not restore") {
		t.Errorf("already opted in, but the summary says:\n%s", out)
	}
	if out := summary(false); !strings.Contains(out, offer) {
		t.Errorf("not opted in, but there is no offer:\n%s", out)
	}
}

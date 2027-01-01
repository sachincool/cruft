package tombstone

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBuryAndRestoreFile(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(srcDir, "cache.txt")
	if err := os.WriteFile(src, []byte("cache"), 0o644); err != nil {
		t.Fatal(err)
	}

	store := New(filepath.Join(root, "tombstone"))
	dst, err := store.Bury("run-1", "test", src)
	if err != nil {
		t.Fatalf("Bury: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source should be moved, stat err=%v", err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("tombstone missing: %v", err)
	}

	restored, skipped, err := store.Restore("run-1")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if len(skipped) != 0 || len(restored) != 1 || restored[0] != src {
		t.Fatalf("restored=%v skipped=%v", restored, skipped)
	}
	got, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "cache" {
		t.Fatalf("restored content = %q", got)
	}
}

func TestRestoreSkipsExistingPath(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "cache.txt")
	if err := os.WriteFile(src, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := New(filepath.Join(root, "tombstone"))
	if _, err := store.Bury("run-1", "test", src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, skipped, err := store.Restore("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 1 || skipped[0] != src {
		t.Fatalf("skipped=%v", skipped)
	}
}

func TestRestoreContinuesPastBadEntry(t *testing.T) {
	root := t.TempDir()
	store := New(filepath.Join(root, "tombstone"))
	var dsts []string
	for _, n := range []string{"a", "b"} {
		src := filepath.Join(root, n)
		if err := os.WriteFile(src, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
		dst, err := store.Bury("run-1", "test", src)
		if err != nil {
			t.Fatal(err)
		}
		dsts = append(dsts, dst)
	}
	if err := os.Remove(dsts[0]); err != nil {
		t.Fatal(err)
	}
	restored, _, err := store.Restore("run-1")
	if err == nil || len(restored) != 1 || restored[0] != filepath.Join(root, "b") {
		t.Fatalf("restored=%v err=%v, want b restored and a reported", restored, err)
	}
}

func TestSweepHonoursRecordedExpiry(t *testing.T) {
	store := New(t.TempDir())
	now := time.Now()
	for run, expires := range map[string]time.Time{"keep": now.AddDate(0, 0, 20), "drop": now.Add(-time.Hour)} {
		if err := store.SetExpiry(run, expires); err != nil {
			t.Fatal(err)
		}
		old := now.AddDate(0, 0, -10)
		if err := os.Chtimes(filepath.Join(store.BaseDir, run), old, old); err != nil {
			t.Fatal(err)
		}
	}
	swept, err := store.Sweep(7 * 24 * time.Hour)
	if err != nil || len(swept) != 1 || swept[0] != "drop" {
		t.Fatalf("swept=%v err=%v, want only the expired run", swept, err)
	}
}

func TestLatestIsNewestRestorableRun(t *testing.T) {
	root := t.TempDir()
	store := New(filepath.Join(root, "tombstone"))
	if got := store.Latest(); got != "" {
		t.Fatalf("empty store: Latest = %q", got)
	}
	for _, run := range []string{"20260102T000000.000Z", "20260101T000000.000Z"} {
		src := filepath.Join(root, run)
		if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Bury(run, "test", src); err != nil {
			t.Fatal(err)
		}
	}
	// A run that only recorded its expiry moved nothing.
	if err := store.SetExpiry("20260103T000000.000Z", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := store.Latest(); got != "20260102T000000.000Z" {
		t.Fatalf("Latest = %q", got)
	}
}

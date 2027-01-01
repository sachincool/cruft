package audit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryReadsOldAndTruncatedLogs(t *testing.T) {
	dir := t.TempDir()
	log := `{"RunID":"r1","Cleaner":"npm","Bytes":5,"DryRun":true,"Success":true}
{"run_id":"r1","cleaner":"pip","bytes":3,"dry_run":true,"success":true}
{"run_id":"r1","clea`
	if err := os.WriteFile(filepath.Join(dir, "r1.jsonl"), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	runs, err := History(dir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs=%v err=%v", runs, err)
	}
	if r := runs[0]; r.Entries != 2 || r.BytesFreed != 8 || !r.DryRun || r.PerCleaner["npm"] != 5 {
		t.Fatalf("summary = %+v", r)
	}
}

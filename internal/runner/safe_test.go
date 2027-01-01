package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sachincool/cruft/internal/cleaner"
)

func TestSafeModeSkipsWhatItCannotRestore(t *testing.T) {
	r, err := New(Options{UseTombstone: true, TombstoneDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	scans := []ScanResult{{
		Cleaner:  fakeCleaner{name: "shell"},
		Findings: []cleaner.Finding{{Path: "docker:x", Bytes: 1, Approved: true, ShellOut: true}},
	}}
	calls := 0
	res := r.Execute(context.Background(), scans, func(ExecResult) { calls++ })
	if calls != 0 || res[0].Result.Skipped != 1 || res[0].Result.Findings != 0 {
		t.Fatalf("calls=%d result=%+v, want it skipped and reported", calls, res[0].Result)
	}
	r.SetSafe(false)
	r.Execute(context.Background(), scans, func(ExecResult) { calls++ })
	if calls != 1 {
		t.Fatal("finding must run once safe mode is off")
	}
}

func TestSnapshotTargetIgnoresVMs(t *testing.T) {
	got := snapshotTarget([]ExecResult{
		{ScanResult: ScanResult{Cleaner: fakeCleaner{name: "vm"}, Findings: []cleaner.Finding{{InVM: true}}}, Result: cleaner.Result{BytesFreed: 100}},
		{ScanResult: ScanResult{Cleaner: fakeCleaner{name: "npm"}}, Result: cleaner.Result{BytesFreed: 7}},
	})
	if got != 7 {
		t.Fatalf("snapshotTarget = %d, want 7", got)
	}
}

func TestWillReclaimSnapshots(t *testing.T) {
	for _, tc := range []struct {
		opts Options
		want bool
	}{
		{Options{ReclaimSnapshots: true}, true},
		{Options{}, false}, // --reclaim-snapshots=false
		{Options{ReclaimSnapshots: true, DryRun: true}, false},
		{Options{ReclaimSnapshots: true, UseTombstone: true}, false},
	} {
		r, err := New(tc.opts)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.WillReclaimSnapshots(); got != tc.want {
			t.Errorf("%+v: got %v, want %v", tc.opts, got, tc.want)
		}
	}
}

// busyCleaner is guarded by this test process, which is always running.
type busyCleaner struct{ fakeCleaner }

func (busyCleaner) BusyProcesses() []string { return []string{filepath.Base(os.Args[0])} }
func (busyCleaner) Execute(context.Context, []cleaner.Finding, cleaner.ExecOpts) (cleaner.Result, error) {
	panic("deleted a cache while its tool is running")
}

func TestExecuteRechecksBusyProcesses(t *testing.T) {
	r, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	// As if the scan found the tool idle and it was started afterwards.
	res := r.Execute(context.Background(), []ScanResult{{
		Cleaner:  busyCleaner{fakeCleaner{name: "busy"}},
		Findings: []cleaner.Finding{{Path: "/x", Bytes: 1, Approved: true}},
	}}, nil)
	if res[0].BusyProcess == "" || res[0].Result.Skipped != 1 {
		t.Fatalf("result = %+v, want it skipped as busy", res[0])
	}
}

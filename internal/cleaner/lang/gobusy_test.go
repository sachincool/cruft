package lang

import (
	"os"
	"testing"

	"github.com/sachincool/cruft/internal/fsutil"
)

func TestOnlyWaiting(t *testing.T) {
	const cache = "/Users/x y/Library/Caches/go-build"
	for _, tc := range []struct {
		name, parent string
		children     []string
		want         bool
	}{
		{"program in temp dir", "go run main.go", []string{"/var/folders/ab/T/go-build123/b001/exe/main"}, true},
		{"program in build cache", "/opt/homebrew/bin/go run .", []string{cache + "/0a/0abc-d/server -port 80"}, true},
		{"nothing started yet", "go run main.go", nil, false},
		{"compiling", "go run main.go", []string{"/usr/local/go/pkg/tool/darwin_arm64/compile -o /tmp/go-build1/b002/_pkg_.a"}, false},
		{"linking", "go run main.go", []string{"/usr/local/go/pkg/tool/darwin_arm64/link -o /tmp/go-build1/b001/exe/main"}, false},
		{"test", "go test ./...", []string{"/tmp/go-build1/b001/x.test"}, false},
		{"build", "go build ./...", nil, false},
		{"test of a package named run", "go test run", []string{"/tmp/go-build1/b001/exe/main"}, false},
	} {
		procs := []fsutil.Process{{PID: 10, PPID: 1, Command: tc.parent}, {PID: 99, PPID: 1, Command: "zsh"}}
		for i, c := range tc.children {
			procs = append(procs, fsutil.Process{PID: 11 + i, PPID: 10, Command: c})
		}
		if got := onlyWaiting(10, procs, cache); got != tc.want {
			t.Errorf("%s: onlyWaiting = %v, want %v", tc.name, got, tc.want)
		}
	}
	if onlyWaiting(10, nil, cache) {
		t.Error("a process that is not in the list must count as busy")
	}
}

func TestIsOurs(t *testing.T) {
	procs := []fsutil.Process{
		{PID: 1, PPID: 0, Command: "go build ./..."},
		{PID: 2, PPID: os.Getpid(), Command: "go clean -modcache"},
		{PID: 3, PPID: 1, Command: "/usr/local/go/bin/go ** telemetry **"},
	}
	for pid, want := range map[int]bool{1: false, 2: true, 3: true, 4: false} {
		if got := isOurs(pid, procs); got != want {
			t.Errorf("isOurs(%d) = %v, want %v", pid, got, want)
		}
	}
}

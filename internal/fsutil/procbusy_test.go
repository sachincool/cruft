package fsutil

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestIsRunningSeesAncestors(t *testing.T) {
	// pgrep is our child, so this process is its ancestor.
	if !isRunning(context.Background(), filepath.Base(os.Args[0])) {
		t.Fatal("an ancestor process was not detected")
	}
	self := filepath.Base(os.Args[0])
	if got := AnyProcessRunning(context.Background(), []string{"no-such (proc)", self}); got != self {
		t.Fatalf("AnyProcessRunning = %q, want %q", got, self)
	}
	if isRunning(context.Background(), "cruft-no-such-process") {
		t.Fatal("matched a process that does not exist")
	}
}

func TestScriptPattern(t *testing.T) {
	for _, tc := range []struct {
		name, cmdline string
		want          bool
	}{
		{"brew", "/bin/bash -p /opt/homebrew/bin/brew install jq", true},
		{"brew", "/opt/homebrew/Library/ruby -W1 --disable=gems,rubyopt /opt/homebrew/Library/Homebrew/brew.rb install", true},
		{"pip", "/usr/bin/python3.12 -m pip install x", true},
		{"pod", "ruby /usr/local/bin/pod install", true},
		{"pip", "sh -c cruft run pip", false},
		{"brew", "vim /opt/homebrew/bin/brew", false},
		{"pip", "python3 /usr/local/bin/pipx run x", false},
	} {
		if got := regexp.MustCompile(scriptPattern(tc.name)).MatchString(tc.cmdline); got != tc.want {
			t.Errorf("%s vs %q = %v, want %v", tc.name, tc.cmdline, got, tc.want)
		}
	}
}

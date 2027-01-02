package all_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sachincool/cruft/internal/cleaner"
	_ "github.com/sachincool/cruft/internal/cleaner/all"
)

func TestRegisteredCleanersHaveTrustMetadata(t *testing.T) {
	cleaners := cleaner.All()
	if len(cleaners) < 50 {
		t.Fatalf("registered cleaners = %d, want at least 50", len(cleaners))
	}

	seen := map[string]bool{}
	for _, c := range cleaners {
		if c.Name() == "" {
			t.Fatal("cleaner with empty name")
		}
		if seen[c.Name()] {
			t.Fatalf("duplicate cleaner name %q", c.Name())
		}
		seen[c.Name()] = true

		if c.Description() == "" {
			t.Fatalf("%s: empty description", c.Name())
		}
		switch c.Category() {
		case cleaner.CategoryLangPkg, cleaner.CategoryIaC, cleaner.CategoryContainer, cleaner.CategorySystem, cleaner.CategoryProject:
		default:
			t.Fatalf("%s: unknown category %q", c.Name(), c.Category())
		}
		if c.Risky() && c.RiskReason() == "" {
			t.Fatalf("%s: risky cleaner must explain why", c.Name())
		}
		if !c.Risky() && c.RiskReason() != "" {
			t.Fatalf("%s: non-risky cleaner should not have risk reason %q", c.Name(), c.RiskReason())
		}
	}
}

func TestExpectedCleanersAreRegistered(t *testing.T) {
	want := []string{
		"npm", "pnpm", "yarn", "pip", "cargo", "gomod", "gocache", "gem", "gradle", "maven",
		"terraform", "terragrunt", "pulumi",
		"docker", "docker-volumes", "colima",
		"homebrew", "xcode-derived", "xcode-archives", "xcode-simulators", "library-caches", "vscode", "jetbrains-caches", "slack", "trash",
		// cleardisk-parity cache cleaners
		"bun", "deno", "uv", "conda", "poetry", "pipenv", "cocoapods", "swiftpm", "carthage",
		"sbt", "gradle-wrapper", "composer", "bazel", "flutter-pub", "bundler", "nvm", "pyenv", "mise",
		"xcode-devicesupport", "xcode-caches", "android-sdk", "playwright", "puppeteer", "prisma",
		"ollama", "huggingface", "cursor", "windsurf", "unity", "godot", "aws-cli",
		// project artifact scanner
		"project-artifacts",
	}
	for _, name := range want {
		if cleaner.ByName(name) == nil {
			t.Fatalf("expected cleaner %q to be registered", name)
		}
	}
}

// These directories mix rebuildable caches with things users made or
// installed, so no cleaner may own them (or a parent) as a whole.
func TestNoCleanerOwnsMixedDirectories(t *testing.T) {
	for _, c := range cleaner.All() {
		p, ok := c.(*cleaner.PathCleaner)
		if !ok {
			continue
		}
		for _, path := range p.Paths {
			for _, mixed := range []string{".pub-cache", "Library/Caches/JetBrains", ".cargo", ".gradle"} {
				if strings.HasSuffix(strings.TrimRight(path, "/"), "/"+mixed) {
					t.Errorf("%s owns %s", c.Name(), path)
				}
			}
			if filepath.Base(path) == "LocalHistory" {
				t.Errorf("%s deletes JetBrains Local History", c.Name())
			}
		}
	}
}

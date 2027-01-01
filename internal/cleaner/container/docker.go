package container

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
)

type dockerCleaner struct{}

func init() { cleaner.Register(&dockerCleaner{}) }

func (dockerCleaner) Name() string               { return "docker" }
func (dockerCleaner) Category() cleaner.Category { return cleaner.CategoryContainer }
func (dockerCleaner) Description() string {
	return "Docker dangling images and build cache. Containers, networks and volumes are NOT touched (see docker-volumes). Skipped when the active Docker context is a remote host."
}
func (dockerCleaner) Risky() bool             { return false }
func (dockerCleaner) RiskReason() string      { return "" }
func (dockerCleaner) BusyProcesses() []string { return nil }

func (dockerCleaner) Detect(ctx context.Context) bool {
	return localDockerReady(ctx)
}

// localDockerReady reports whether docker talks to a running daemon on this
// machine. The CLI follows the active context, which may be a shared or
// production host; pruning that is never what a laptop cleaner should do.
func localDockerReady(ctx context.Context) bool {
	if !fsutil.CommandExists("docker") {
		return false
	}
	// A wedged daemon accepts the connection and never answers.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	host := os.Getenv("DOCKER_HOST")
	if host == "" {
		out, err := exec.CommandContext(ctx, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output()
		if err != nil {
			return false
		}
		host = strings.TrimSpace(string(out))
	}
	// docker info exits non-zero if the daemon isn't running.
	return strings.HasPrefix(host, "unix://") &&
		exec.CommandContext(ctx, "docker", "info").Run() == nil
}

// danglingImageBytes sums the sizes of dangling images — the only
// images `docker image prune -f` removes. Best effort; shared layers
// may be counted more than once.
func danglingImageBytes(ctx context.Context) int64 {
	out, err := exec.CommandContext(ctx, "docker", "images",
		"--filter", "dangling=true", "--format", "{{.Size}}").Output()
	if err != nil {
		return 0
	}
	var bytes int64
	for _, line := range strings.Split(string(out), "\n") {
		bytes += parseDockerSize(strings.TrimSpace(line))
	}
	return bytes
}

func (dockerCleaner) Scan(ctx context.Context, opts cleaner.ScanOpts) ([]cleaner.Finding, error) {
	out, err := exec.CommandContext(ctx, "docker", "system", "df", "--format", "{{json .}}").Output()
	if err != nil {
		return nil, nil
	}
	var bytes int64
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var item struct{ Type, Reclaimable string }
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		// Only count what Execute actually frees. The "Images" row counts
		// every unused image, but prune only removes dangling ones —
		// estimate those separately below.
		if item.Type != "Build Cache" {
			continue
		}
		// Reclaimable looks like "1.2GB" or "850MB (50%)".
		bytes += parseDockerSize(item.Reclaimable)
	}
	bytes += danglingImageBytes(ctx)
	if bytes <= 0 {
		return nil, nil
	}
	return []cleaner.Finding{{
		Path:     "docker:reclaimable",
		Bytes:    bytes,
		Reason:   "dangling images, build cache",
		ShellOut: true,
		InVM:     true,
	}}, nil
}

func (dockerCleaner) Execute(ctx context.Context, findings []cleaner.Finding, opts cleaner.ExecOpts) (cleaner.Result, error) {
	return cleaner.ExecuteEach(ctx, "docker", findings, opts, func(cleaner.Finding) error {
		// Not `system prune`: that also deletes stopped containers, and
		// with them any data written inside the container.
		if err := exec.CommandContext(ctx, "docker", "image", "prune", "-f").Run(); err != nil {
			return err
		}
		return exec.CommandContext(ctx, "docker", "builder", "prune", "-f").Run()
	}), nil
}

// parseDockerSize converts "1.2GB", "850MB (50%)" etc. to bytes.
func parseDockerSize(s string) int64 {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, " "); i > 0 {
		s = s[:i]
	}
	// Strip percentage in parens if no space, e.g. "1.2GB(50%)".
	if i := strings.Index(s, "("); i > 0 {
		s = s[:i]
	}
	return fsutil.ParseDecimalSize(s)
}

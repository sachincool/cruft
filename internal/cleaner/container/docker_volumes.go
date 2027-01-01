package container

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"

	"github.com/sachincool/cruft/internal/cleaner"
)

type dockerVolumesCleaner struct{}

func init() { cleaner.Register(&dockerVolumesCleaner{}) }

func (dockerVolumesCleaner) Name() string               { return "docker-volumes" }
func (dockerVolumesCleaner) Category() cleaner.Category { return cleaner.CategoryContainer }
func (dockerVolumesCleaner) Description() string {
	return "Anonymous Docker volumes not referenced by any container. These often hold database files — only enable if you know none of your stopped containers will be restarted."
}
func (dockerVolumesCleaner) Risky() bool { return true }
func (dockerVolumesCleaner) RiskReason() string {
	return "anonymous volumes often hold database/state — gone for good when pruned"
}
func (dockerVolumesCleaner) BusyProcesses() []string { return nil }

func (dockerVolumesCleaner) Detect(ctx context.Context) bool { return localDockerReady(ctx) }

func (dockerVolumesCleaner) Scan(ctx context.Context, opts cleaner.ScanOpts) ([]cleaner.Finding, error) {
	out, err := exec.CommandContext(ctx, "docker", "system", "df", "-v", "--format", "{{json .Volumes}}").Output()
	if err != nil {
		return nil, nil
	}
	bytes, err := anonymousVolumeBytes(out)
	if err != nil {
		return nil, err
	}
	if bytes <= 0 {
		return nil, nil
	}
	return []cleaner.Finding{{
		Path:     "docker:unused-volumes",
		Bytes:    bytes,
		Reason:   "anonymous volumes not in use by any container",
		Risky:    true,
		ShellOut: true,
		InVM:     true,
	}}, nil
}

// anonymousLabel marks anonymous volumes. Filtering prune by it protects
// named volumes on Docker older than 23, where a plain prune removes them.
const anonymousLabel = "com.docker.volume.anonymous"

// anonymousVolumeBytes sums the unused anonymous volumes.
func anonymousVolumeBytes(out []byte) (int64, error) {
	var vols []struct{ Size, Links, Labels string }
	if err := json.Unmarshal(out, &vols); err != nil {
		return 0, err
	}
	var bytes int64
	for _, v := range vols {
		if v.Links == "0" && strings.Contains(v.Labels, anonymousLabel) {
			bytes += parseDockerSize(v.Size)
		}
	}
	return bytes, nil
}

func (dockerVolumesCleaner) Execute(ctx context.Context, findings []cleaner.Finding, opts cleaner.ExecOpts) (cleaner.Result, error) {
	return cleaner.ExecuteEach(ctx, "docker-volumes", findings, opts, func(cleaner.Finding) error {
		return exec.CommandContext(ctx, "docker", "volume", "prune", "-f",
			"--filter", "label="+anonymousLabel).Run()
	}), nil
}

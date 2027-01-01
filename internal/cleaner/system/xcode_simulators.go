package system

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"

	"github.com/sachincool/cruft/internal/cleaner"
	"github.com/sachincool/cruft/internal/fsutil"
)

type xcodeSimsCleaner struct{}

func init() { cleaner.Register(&xcodeSimsCleaner{}) }

func (xcodeSimsCleaner) Name() string               { return "xcode-simulators" }
func (xcodeSimsCleaner) Category() cleaner.Category { return cleaner.CategorySystem }
func (xcodeSimsCleaner) Description() string {
	return "Removes Xcode simulators marked 'unavailable' (left over from old SDKs). Never deletes active simulators — your login state and app data are safe."
}
func (xcodeSimsCleaner) Risky() bool             { return false }
func (xcodeSimsCleaner) RiskReason() string      { return "" }
func (xcodeSimsCleaner) BusyProcesses() []string { return []string{"Simulator", "Xcode"} }

func (xcodeSimsCleaner) Detect(ctx context.Context) bool { return fsutil.CommandExists("xcrun") }

func (xcodeSimsCleaner) Scan(ctx context.Context, opts cleaner.ScanOpts) ([]cleaner.Finding, error) {
	out, err := exec.CommandContext(ctx, "xcrun", "simctl", "list", "devices", "unavailable", "-j").Output()
	if err != nil {
		return nil, nil
	}
	dirs, err := simulatorDirs(out)
	if err != nil {
		return nil, err
	}
	var bytes int64
	for _, d := range dirs {
		size, err := fsutil.Size(ctx, d)
		if err != nil {
			return nil, err
		}
		bytes += size
	}
	if bytes == 0 {
		return nil, nil
	}
	return []cleaner.Finding{{
		Path:     "xcode:unavailable-simulators",
		Bytes:    bytes,
		Reason:   fmt.Sprintf("%d unavailable simulators", len(dirs)),
		ShellOut: true,
	}}, nil
}

// simulatorDirs extracts each device's directory from `simctl list -j`.
// dataPath is <device dir>/data.
func simulatorDirs(out []byte) ([]string, error) {
	var list struct {
		Devices map[string][]struct {
			DataPath string `json:"dataPath"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	var dirs []string
	for _, devices := range list.Devices {
		for _, d := range devices {
			if d.DataPath != "" {
				dirs = append(dirs, filepath.Dir(d.DataPath))
			}
		}
	}
	return dirs, nil
}

func (xcodeSimsCleaner) Execute(ctx context.Context, findings []cleaner.Finding, opts cleaner.ExecOpts) (cleaner.Result, error) {
	return cleaner.ExecuteEach(ctx, "xcode-simulators", findings, opts, func(cleaner.Finding) error {
		return exec.CommandContext(ctx, "xcrun", "simctl", "delete", "unavailable").Run()
	}), nil
}

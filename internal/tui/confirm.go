package tui

import "fmt"

func renderConfirm(m *Model) string {
	size := HumanBytes(m.selectedBytes())
	style, text := StyleDangerBanner, fmt.Sprintf("Delete %s for good?", size)
	if m.runner.UsesTombstone() {
		style, text = StyleBanner, fmt.Sprintf("Clean %s? You can undo this for %d days.", size, m.runner.RetentionDays())
	}
	if m.runner.IsDryRun() {
		style, text = StyleBanner, fmt.Sprintf("Preview cleaning %s? Nothing will be deleted.", size)
	}
	out := m.wrap(style, text) + "\n\n"
	if m.runner.WillReclaimSnapshots() {
		out += m.wrap(StyleMuted, "Old Time Machine local snapshots may be removed to release the space.") + "\n\n"
	}
	return out + StyleTitle.Render("y yes   n back")
}

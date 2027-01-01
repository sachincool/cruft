package system

import "github.com/sachincool/cruft/internal/cleaner"

func init() {
	// Only the rebuildable subdirs. Each IDE's directory here also holds
	// LocalHistory, which people use to recover uncommitted work.
	cleaner.Register(&cleaner.PathCleaner{
		NameValue:     "jetbrains-caches",
		CategoryValue: cleaner.CategorySystem,
		Desc:          "JetBrains IDE caches and project indexes (caches/ and index/ under ~/Library/Caches/JetBrains). Regenerate on next IDE open (expect a re-index). Local History, settings, plugins, and licenses are NOT touched.",
		Paths:         []string{"~/Library/Caches/JetBrains/*/caches", "~/Library/Caches/JetBrains/*/index"},
		DetectAnyPath: true,
		BusyProcs:     []string{"idea", "pycharm", "rubymine", "phpstorm", "webstorm", "goland", "clion", "datagrip", "rider", "rustrover"},
		Reason:        "JetBrains caches",
	})
}

package system

import "github.com/sachincool/cruft/internal/cleaner"

func init() {
	cleaner.Register(&cleaner.PathCleaner{
		NameValue:     "vscode",
		CategoryValue: cleaner.CategorySystem,
		Desc:          "VS Code caches: Cache, CachedData, CachedExtensions, GPUCache. Settings, extensions, and project state are NOT touched.",
		Paths: []string{
			"~/Library/Application Support/Code/Cache",
			"~/Library/Application Support/Code/CachedData",
			"~/Library/Application Support/Code/CachedExtensions",
			"~/Library/Application Support/Code/GPUCache",
			"~/Library/Application Support/Code/logs",
		},
		DetectAnyPath: true,
		// VS Code's main process is "Code" in current releases and was
		// "Electron" in older ones.
		BusyProcs: []string{"Code", "Electron", "Code Helper (Renderer)", "Code Helper (GPU)", "Code Helper (Plugin)"},
		Reason:    "VS Code transient caches",
	})
}

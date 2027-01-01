package lang

import "github.com/sachincool/cruft/internal/cleaner"

func init() {
	cleaner.Register(&cleaner.PathCleaner{
		NameValue:     "flutter-pub",
		CategoryValue: cleaner.CategoryLangPkg,
		Desc:          "Dart/Flutter pub package cache + Flutter tool cache. Re-downloads on next `pub get`. Globally activated tools (~/.pub-cache/bin) are NOT touched.",
		Paths:         []string{"~/.pub-cache/hosted", "~/.pub-cache/git", "~/Library/Caches/flutter"},
		DetectAnyPath: true,
		BusyProcs:     []string{"dart", "flutter"},
		Reason:        "dart/flutter pub cache",
	})
}

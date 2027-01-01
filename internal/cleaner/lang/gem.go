package lang

import "github.com/sachincool/cruft/internal/cleaner"

func init() {
	// Only the per-version cache/ subdirs hold re-downloadable .gem
	// tarballs. ~/.gem/ruby/<version>/ itself is the user gem home —
	// installed gems, specifications, and executables — which must
	// never be deleted (it would uninstall every user gem).
	cleaner.Register(&cleaner.PathCleaner{
		NameValue:     "gem",
		CategoryValue: cleaner.CategoryLangPkg,
		Desc:          "RubyGems download cache (.gem tarballs and spec cache). Re-downloads on next `gem install`. Installed gems are NOT touched.",
		Paths:         []string{"~/.gem/ruby/*/cache", "~/.gem/specs"},
		DetectAnyPath: true,
		BusyProcs:     []string{"ruby", "gem", "bundle"},
		Reason:        "gem cache",
	})
}

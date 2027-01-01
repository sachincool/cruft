// Command cruft is a single-binary cleaner for dev-laptop mess.
//
// Run `cruft` for the interactive TUI. Use subcommands for scripting.
package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/sachincool/cruft/internal/audit"
	"github.com/sachincool/cruft/internal/cleaner"
	_ "github.com/sachincool/cruft/internal/cleaner/all"
	"github.com/sachincool/cruft/internal/fsutil"
	"github.com/sachincool/cruft/internal/profile"
	"github.com/sachincool/cruft/internal/runner"
	"github.com/sachincool/cruft/internal/tombstone"
	"github.com/sachincool/cruft/internal/tui"
)

var (
	flagDryRun        bool
	flagYes           bool
	flagMaxParallel   int
	flagStaleDays     int
	flagTombstoneDays int
	// flagSafe replaces the older flagNoTombstone. Default off — most
	// of what cruft cleans regenerates on next use, so the tombstone
	// safety net was theatre for the common case (and consumed disk
	// before its auto-sweep). Opt in with --safe when you want the
	// recoverable-for-N-days behaviour.
	flagSafe         bool
	flagBudget       string
	flagProfile      string
	flagAuditDir     string
	flagJSON         bool
	flagSearchRoots  []string
	flagIncludeRisky bool
	flagReclaimSnaps bool

	versionString = devVersion
)

const devVersion = "dev"

func main() {
	if err := root().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "cruft:", err)
		os.Exit(1)
	}
}

func root() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cruft",
		Short: "Reclaim disk from caches, build artifacts, and stale tool state.",
		Long: `cruft finds caches and old build files you can safely delete.
It asks before deleting.

  cruft                 pick what to clean
  cruft run --all       clean everything safe
  cruft restore         undo the last --safe run

Options for scripts and fine-tuning are in the README.`,
		RunE: runTUI,
		// Accept positional cleaner names (e.g. `cruft gomod pip`) and pass
		// them to runTUI. Without this, cobra rejects any non-subcommand arg
		// with "unknown command". Subcommands still match first.
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: completeCleanerNames,
		SilenceUsage:      true,
		SilenceErrors:     true,
		// Reject --profile typos up front: profile.Parse falls back to
		// balanced, so `--profile agressive` would otherwise silently run
		// a different scope than the user asked for.
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
			if !profile.Valid(flagProfile) {
				return fmt.Errorf("unknown --profile %q — use conservative, balanced, or aggressive", flagProfile)
			}
			if os.Geteuid() == 0 {
				return fsutil.ErrRefuseRoot
			}
			if flagStaleDays < 1 || flagTombstoneDays < 1 {
				return fmt.Errorf("--stale-days and --tombstone-days must be at least 1")
			}
			return nil
		},
	}
	cmd.PersistentFlags().BoolVar(&flagDryRun, "dry-run", false, "show what would be deleted, change nothing")
	cmd.PersistentFlags().BoolVarP(&flagYes, "yes", "y", false, "don't ask before deleting")
	cmd.PersistentFlags().IntVar(&flagMaxParallel, "max-parallel", runtime.NumCPU(), "concurrent cleaners")
	cmd.PersistentFlags().IntVar(&flagStaleDays, "stale-days", 30, "consider .terraform/ etc stale after this many idle days")
	cmd.PersistentFlags().IntVar(&flagTombstoneDays, "tombstone-days", 7, "how long --safe deletions stay recoverable")
	cmd.PersistentFlags().BoolVar(&flagSafe, "safe", false, "keep deleted files for 7 days so you can undo")
	cmd.PersistentFlags().StringVar(&flagBudget, "budget", "", "stop once this much is reclaimed (e.g. 5GB)")
	cmd.PersistentFlags().StringVar(&flagProfile, "profile", "balanced", "conservative (re-download only) | balanced (default; safe set) | aggressive (incl. risky)")
	cmd.PersistentFlags().StringVar(&flagAuditDir, "audit-dir", defaultAuditDir(), "where to write JSONL audit logs")
	cmd.PersistentFlags().BoolVar(&flagJSON, "json", false, "machine-readable output for non-TUI subcommands")
	cmd.PersistentFlags().StringSliceVar(&flagSearchRoots, "search-root", defaultSearchRoots(), "directories scanned for old .terraform/, node_modules/ etc")
	cmd.PersistentFlags().BoolVar(&flagIncludeRisky, "include-risky", false, "also clean things that are slow or impossible to get back")
	cmd.PersistentFlags().BoolVar(&flagReclaimSnaps, "reclaim-snapshots", true, "after a live run, thin Time Machine local snapshots so deleted space actually frees (macOS)")

	// Everyday use needs four flags. The rest keep working but stay out of
	// --help; the README documents them.
	for _, name := range []string{
		"max-parallel", "stale-days", "tombstone-days", "budget", "profile",
		"audit-dir", "json", "search-root", "reclaim-snapshots",
	} {
		_ = cmd.PersistentFlags().MarkHidden(name) // only fails for an unknown name
	}
	cmd.CompletionOptions.HiddenDefaultCmd = true
	// pflag prints "--safe[=true|false]"; plain "--safe" is how people use it.
	cobra.AddTemplateFunc("plain", func(s string) string { return strings.ReplaceAll(s, "[=true|false]", "") })
	cmd.SetUsageTemplate(strings.ReplaceAll(cmd.UsageTemplate(), "FlagUsages |", "FlagUsages | plain |"))

	hidden := func(c *cobra.Command) *cobra.Command {
		c.Hidden = true
		return c
	}
	cmd.AddCommand(
		cmdRun(), cmdRestore(), cmdLast(), cmdDoctor(), cmdExplain(), cmdVersion(),
		hidden(cmdList()), hidden(cmdHistory()), hidden(cmdGlossary()),
	)
	return cmd
}

func defaultAuditDir() string {
	return filepath.Join(fsutil.HomeDir(), ".local", "share", "cruft", "runs")
}

func defaultTombstoneDir() string {
	return filepath.Join(fsutil.HomeDir(), ".local", "share", "cruft", "tombstone")
}

func defaultSearchRoots() []string {
	candidates := []string{"~/Projects", "~/projects", "~/code", "~/work", "~/src", "~/dev"}
	var out []string
	var infos []os.FileInfo
	for _, c := range candidates {
		p := fsutil.Expand(c)
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		// On case-insensitive APFS ~/Projects and ~/projects are the same
		// directory; scanning both would double-count every finding and
		// then fail the second delete. Dedupe by identity, not by name.
		dup := false
		for _, seen := range infos {
			if os.SameFile(seen, info) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		infos = append(infos, info)
		out = append(out, p)
	}
	return out // may be empty: scanning all of ~ would hit installed apps
}

// buildRunner constructs a runner from the global flags.
func buildRunner() (*runner.Runner, error) {
	budget, err := runner.ParseSize(flagBudget)
	if err != nil {
		// Hide strconv internals — the only useful message is "this isn't a size".
		return nil, fmt.Errorf("invalid --budget %q — try a size like 5GB, 500MB, or 100000000 (bytes)", flagBudget)
	}
	autoRisky := flagIncludeRisky || profile.Parse(flagProfile) == profile.Aggressive
	return runner.New(runner.Options{
		MaxParallel:      flagMaxParallel,
		StaleDays:        flagStaleDays,
		SearchRoots:      flagSearchRoots,
		DryRun:           flagDryRun,
		UseTombstone:     flagSafe,
		TombstoneDir:     defaultTombstoneDir(),
		RetentionDays:    flagTombstoneDays,
		ReclaimSnapshots: flagReclaimSnaps,
		AuditDir:         flagAuditDir,
		Budget:           budget,
		AutoApproveRisky: autoRisky,
	})
}

// closeRunner closes the audit log and reports a failed write to it: an
// incomplete receipt must not pass silently.
func closeRunner(r *runner.Runner) {
	if err := r.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "cruft: audit log is incomplete:", err)
	}
}

// sweepTombstone deletes expired --safe runs. It happens on every launch,
// not just --safe ones, except dry runs, which must change nothing.
func sweepTombstone() {
	if !flagDryRun {
		_, _ = tombstone.New(defaultTombstoneDir()).Sweep(time.Duration(flagTombstoneDays) * 24 * time.Hour)
	}
}

// noRootsNotice explains why project scans found nothing ("" if they ran).
func noRootsNotice() string {
	if len(flagSearchRoots) > 0 {
		return ""
	}
	return "No project folder found, so old build folders were not scanned. Pass --search-root <dir> to include them."
}

// completeCleanerNames powers shell tab-completion for positional cleaner
// arguments (e.g. `cruft run <TAB>`, `cruft explain <TAB>`). It offers the
// registered cleaner names that aren't already on the command line.
func completeCleanerNames(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	chosen := map[string]bool{}
	for _, a := range args {
		chosen[a] = true
	}
	var names []string
	for _, c := range cleaner.All() {
		if !chosen[c.Name()] && strings.HasPrefix(c.Name(), toComplete) {
			names = append(names, c.Name())
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// pickCleaners resolves the cleaners to run from flags and positional args.
func pickCleaners(args []string) ([]cleaner.Cleaner, error) {
	all := cleaner.All()
	if len(args) > 0 {
		found, unknown := cleaner.ByNames(args)
		if len(unknown) > 0 {
			return nil, fmt.Errorf("unknown cleaner(s): %s", strings.Join(unknown, ", "))
		}
		return found, nil
	}
	p := profile.Parse(flagProfile)
	if flagIncludeRisky {
		p = profile.Aggressive
	}
	return profile.Filter(all, p), nil
}

func runTUI(_ *cobra.Command, args []string) error {
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("not a terminal — try `cruft run --all --dry-run`")
	}
	// Positional args scope the TUI to the named cleaners (same resolution
	// as `cruft run <cleaner>...`). With none, fall back to the --profile
	// set. Lets `cruft gomod pip` open the picker on just those.
	cleaners, err := pickCleaners(args)
	if err != nil {
		return err
	}
	r, err := buildRunner()
	if err != nil {
		return err
	}
	defer closeRunner(r)
	sweepTombstone()

	m := tui.NewModel(context.Background(), r, cleaners, tui.Options{
		SkipConfirm: flagYes,
		Notice:      noRootsNotice(),
	})
	prog := tea.NewProgram(m, tea.WithAltScreen())
	_, err = prog.Run()
	return err
}

// ---- subcommands ----

func cmdRun() *cobra.Command {
	var all bool
	c := &cobra.Command{
		Use:               "run [cleaner...]",
		Short:             "Clean without the picker.",
		ValidArgsFunction: completeCleanerNames,
		RunE: func(cc *cobra.Command, args []string) error {
			ctx := context.Background()
			if all && len(args) > 0 {
				return fmt.Errorf("--all runs every cleaner; drop it to run only: %s", strings.Join(args, ", "))
			}
			// Bare `cruft run` used to silently behave like `run --all` —
			// immediate live deletion for someone who typed it expecting
			// usage help. Make the full sweep an explicit opt-in.
			if !all && len(args) == 0 {
				return fmt.Errorf("specify cleaners to run (e.g. `cruft run npm gomod`) or pass --all")
			}
			cleaners, err := pickCleaners(args)
			if err != nil {
				return err
			}
			// Checked before the scan so a script fails at once.
			if !flagDryRun && !flagYes && !term.IsTerminal(int(os.Stdin.Fd())) {
				return fmt.Errorf("refusing to delete without confirmation — pass --yes, or --dry-run to preview")
			}
			r, err := buildRunner()
			if err != nil {
				return err
			}
			defer closeRunner(r)
			sweepTombstone()

			// Free space before and after the run. The Total below is a
			// sum of finding sizes (an estimate of what was removed); this
			// pair lets the summary show the *measured* disk delta, which
			// can be far smaller — e.g. Docker's sparse VM image doesn't
			// shrink on prune, and APFS/Time Machine snapshots can pin
			// freed blocks until they're thinned.
			beforeFS := fsutil.FreeBytes("/")
			scans, err := r.Scan(ctx, cleaners, nil)
			if err != nil {
				return err
			}
			if !flagDryRun && !flagYes && !confirmRun(r, scans, os.Stdin, os.Stderr) {
				fmt.Fprintln(os.Stderr, "cancelled, nothing was deleted")
				return nil
			}
			results := r.Execute(ctx, scans, nil)
			afterFS := fsutil.FreeBytes("/")

			// Reclaim snapshot-pinned space in the same run. Deletions can
			// "succeed" yet leave free space unchanged because Time Machine
			// local snapshots still reference the removed blocks. The thin
			// target is bounded by what this run freed, so older restore
			// points survive.
			snapReclaimed := r.ReclaimSnapshots(ctx, results)
			if snapReclaimed > 0 {
				afterFS = fsutil.FreeBytes("/")
			}

			if flagJSON {
				if err := json.NewEncoder(os.Stdout).Encode(runJSONOutput{
					RunID:              r.RunID(),
					AuditLog:           r.AuditPath(),
					Tombstone:          r.TombstoneRoot(),
					FreeBefore:         beforeFS,
					FreeAfter:          afterFS,
					ActualFreed:        afterFS - beforeFS,
					SnapshotsReclaimed: snapReclaimed,
					Results:            resultsToJSON(results),
				}); err != nil {
					return err
				}
				return failuresAsError(results)
			}
			printSummary(results, r, beforeFS, afterFS, snapReclaimed)
			// Scripted callers need the exit code to reflect failed
			// deletions; the summary alone is invisible to a script.
			return failuresAsError(results)
		},
	}
	c.Flags().BoolVar(&all, "all", false, "clean everything safe")
	return c
}

// confirmRun lists every path about to be removed and asks for a yes.
// Returns true without asking when there is nothing to remove.
func confirmRun(r *runner.Runner, scans []runner.ScanResult, in io.Reader, out io.Writer) bool {
	var total int64
	for _, s := range scans {
		for _, f := range s.Findings {
			if !r.WillRun(f) {
				continue
			}
			total += f.Bytes
			fmt.Fprintf(out, "  %-20s %8s  %s\n", s.Cleaner.Name(), tui.HumanBytes(f.Bytes), f.Path)
		}
	}
	if total == 0 {
		return true
	}
	size := tui.HumanBytes(total)
	if r.UsesTombstone() {
		fmt.Fprintf(out, "\nClean %s? You can undo this for %d days. [y/N] ", size, r.RetentionDays())
	} else {
		fmt.Fprintf(out, "\nDelete %s for good? [y/N] ", size)
	}
	answer, _ := bufio.NewReader(in).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

func cmdList() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List registered cleaners.",
		RunE: func(_ *cobra.Command, _ []string) error {
			all := cleaner.All()
			if flagJSON {
				rows := make([]listRow, 0, len(all))
				for _, c := range all {
					rows = append(rows, listRow{
						Name:     c.Name(),
						Category: string(c.Category()),
						Risky:    c.Risky(),
					})
				}
				return json.NewEncoder(os.Stdout).Encode(rows)
			}
			// Group by category so users see "Containers & VMs" / "IaC tool
			// state" instead of cryptic slugs. Inline the per-cleaner risk
			// reason so the (risky) tag stops being a mystery in the list view.
			fmt.Printf("%s  %s\n\n",
				tui.StyleTitle.Render(fmt.Sprintf("%d cleaners", len(all))),
				tui.StyleMuted.Render("· `cruft explain <name>` for details"),
			)
			byCat := map[cleaner.Category][]cleaner.Cleaner{}
			for _, c := range all {
				byCat[c.Category()] = append(byCat[c.Category()], c)
			}
			for _, cat := range cleaner.Categories {
				cs := byCat[cat]
				if len(cs) == 0 {
					continue
				}
				fmt.Println(tui.StyleAccent.Render(cat.Title()))
				for _, c := range cs {
					risky := ""
					if c.Risky() {
						risky = "  " + tui.StyleWarn.Render("risky")
						if r := c.RiskReason(); r != "" {
							risky += tui.StyleMuted.Render(" · " + r)
						}
					}
					fmt.Printf("  %-22s%s\n", c.Name(), risky)
				}
				fmt.Println()
			}
			return nil
		},
	}
}

func cmdDoctor() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Show what can be cleaned right now.",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx := context.Background()

			var notInstalled int
			for _, c := range cleaner.All() {
				if !c.Detect(ctx) {
					notInstalled++
					continue
				}
				status := tui.StyleAccent.Render("ready")
				if busy := fsutil.AnyProcessRunning(ctx, c.BusyProcesses()); busy != "" {
					status = tui.StyleMuted.Render("in use (" + busy + ")")
				} else if c.Risky() {
					status = tui.StyleWarn.Render("risky") + tui.StyleMuted.Render(" · "+c.RiskReason())
				}
				fmt.Printf("  %-22s %s\n", c.Name(), status)
			}
			fmt.Println()
			fmt.Println(tui.StyleMuted.Render(fmt.Sprintf("%d more not installed here.", notInstalled)))
			if n := noRootsNotice(); n != "" {
				fmt.Println(tui.StyleWarn.Render(n))
			}
			if size := tombstone.New(defaultTombstoneDir()).Size(); size > 0 {
				fmt.Println(tui.StyleMuted.Render(tui.HumanBytes(size) + " kept for undo."))
			}
			return nil
		},
	}
}

func cmdExplain() *cobra.Command {
	return &cobra.Command{
		Use:               "explain <cleaner>",
		Short:             "Say what one cleaner deletes.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeCleanerNames,
		RunE: func(_ *cobra.Command, args []string) error {
			c := cleaner.ByName(args[0])
			if c == nil {
				return fmt.Errorf("unknown cleaner: %s", args[0])
			}
			fmt.Println(tui.StyleTitle.Render(c.Name()))
			fmt.Println(tui.StyleMuted.Render(string(c.Category())))
			if c.Risky() {
				reason := c.RiskReason()
				if reason == "" {
					reason = "unchecked by default"
				}
				fmt.Println(tui.StyleWarn.Render("⚠  risky · " + reason))
			}
			fmt.Println()
			fmt.Println(c.Description())
			if procs := c.BusyProcesses(); len(procs) > 0 {
				fmt.Println()
				fmt.Println(tui.StyleMuted.Render("Skipped while these are running: " + strings.Join(procs, ", ")))
			}
			return nil
		},
	}
}

func cmdHistory() *cobra.Command {
	var limit int
	c := &cobra.Command{
		Use:   "history",
		Short: "Show past runs from the audit log.",
		RunE: func(_ *cobra.Command, _ []string) error {
			runs, err := audit.History(flagAuditDir)
			if err != nil {
				return err
			}
			if limit > 0 && len(runs) > limit {
				runs = runs[:limit]
			}
			if flagJSON {
				return json.NewEncoder(os.Stdout).Encode(runs)
			}
			if len(runs) == 0 {
				fmt.Println(tui.StyleMuted.Render("no runs yet — try `cruft run --all --dry-run` to see what's reclaimable"))
				return nil
			}
			for _, r := range runs {
				verb := "cleaned"
				if r.DryRun {
					verb = "would be cleaned (dry run)"
				}
				fmt.Printf("%s   %s %s   %d items\n",
					r.RunID, tui.StyleAccent.Render(tui.HumanBytes(r.BytesFreed)), verb, r.Successes,
				)
			}
			return nil
		},
	}
	c.Flags().IntVar(&limit, "limit", 20, "max runs to show")
	return c
}

func cmdLast() *cobra.Command {
	return &cobra.Command{
		Use:   "last",
		Short: "Show what the last run did.",
		RunE: func(_ *cobra.Command, _ []string) error {
			runs, err := audit.History(flagAuditDir)
			if err != nil {
				return err
			}
			if flagJSON {
				if len(runs) == 0 {
					fmt.Println("null")
					return nil
				}
				return json.NewEncoder(os.Stdout).Encode(runs[0])
			}
			if len(runs) == 0 {
				fmt.Println(tui.StyleMuted.Render("no runs yet — try `cruft run --all --dry-run` to see what's reclaimable"))
				return nil
			}
			r := runs[0]
			label := "Cleaned"
			if r.DryRun {
				label = "Dry run, nothing deleted. Would clean"
			}
			fmt.Println(tui.StyleTitle.Render(r.RunID))
			fmt.Printf("%s: %s   Items: %d   Failures: %d\n",
				label, tui.StyleAccent.Render(tui.HumanBytes(r.BytesFreed)),
				r.Successes, r.Failures,
			)
			fmt.Println()
			names := slices.SortedFunc(maps.Keys(r.PerCleaner), func(a, b string) int {
				return cmp.Or(cmp.Compare(r.PerCleaner[b], r.PerCleaner[a]), strings.Compare(a, b))
			})
			for _, name := range names {
				fmt.Printf("  %-22s  %s\n", name, tui.HumanBytes(r.PerCleaner[name]))
			}
			fmt.Println()
			fmt.Println(tui.StyleMuted.Render(r.Path))
			return nil
		},
	}
}

func cmdRestore() *cobra.Command {
	return &cobra.Command{
		Use:   "restore [run-id]",
		Short: "Undo the last --safe run.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			ts := tombstone.New(defaultTombstoneDir())
			runID := ts.Latest()
			if len(args) == 1 {
				runID = args[0]
			}
			if runID == "" {
				return fmt.Errorf("nothing to undo — only runs with --safe can be undone, for %d days", flagTombstoneDays)
			}
			restored, skipped, err := ts.Restore(runID)
			if err != nil {
				// Wrap raw filesystem errors so a noob sees actionable text
				// instead of "open /path/manifest.jsonl: no such file or directory".
				if os.IsNotExist(err) {
					return fmt.Errorf(
						"no recycled run with id %q.\n\n"+
							"Reasons this can happen:\n"+
							"  · the run id is wrong         (`cruft history` lists known runs)\n"+
							"  · the run didn't use --safe   (only --safe runs are recoverable)\n"+
							"  · the recycle window expired  (default %d days)",
						runID, flagTombstoneDays,
					)
				}
				if len(restored)+len(skipped) == 0 {
					return fmt.Errorf("restore failed: %w", err)
				}
			}
			fmt.Printf("Restored %d, skipped %d.\n", len(restored), len(skipped))
			for _, p := range skipped {
				fmt.Println(tui.StyleWarn.Render("  skipped (already exists): " + p))
			}
			if err != nil {
				return fmt.Errorf("some items could not be restored: %w", err)
			}
			return nil
		},
	}
}

func cmdVersion() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the cruft version.",
		Run: func(_ *cobra.Command, _ []string) {
			v := versionString
			// `go install` sets no ldflags, but records the module version.
			if bi, ok := debug.ReadBuildInfo(); ok && v == devVersion && bi.Main.Version != "" {
				v = bi.Main.Version
			}
			fmt.Println(v)
		},
	}
}

// failuresAsError converts failed deletions into a non-nil error so the
// process exits 1 when any approved finding could not be cleaned.
func failuresAsError(results []runner.ExecResult) error {
	var failed int
	for _, x := range results {
		failed += x.Result.Failed
		if x.Err != nil {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d scan(s) or deletion(s) failed — see the summary above or the audit log", failed)
	}
	return nil
}

// ---- output helpers ----

type listRow struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Risky    bool   `json:"risky"`
}

type runJSONOutput struct {
	RunID              string          `json:"run_id"`
	AuditLog           string          `json:"audit_log"`
	Tombstone          string          `json:"tombstone"`
	FreeBefore         int64           `json:"free_before_bytes"`
	FreeAfter          int64           `json:"free_after_bytes"`
	ActualFreed        int64           `json:"actual_freed_bytes"`
	SnapshotsReclaimed int64           `json:"snapshots_reclaimed_bytes,omitempty"`
	Results            []runResultJSON `json:"results"`
}

type runResultJSON struct {
	Cleaner      string   `json:"cleaner"`
	Findings     int      `json:"findings"`
	BytesFreed   int64    `json:"bytes_freed"`
	Succeeded    int      `json:"succeeded"`
	Failed       int      `json:"failed"`
	DurationMS   int64    `json:"duration_ms"`
	NotInstalled bool     `json:"not_installed,omitempty"`
	BusyProcess  string   `json:"busy_process,omitempty"`
	Errors       []string `json:"errors,omitempty"`
}

func resultsToJSON(rs []runner.ExecResult) []runResultJSON {
	out := make([]runResultJSON, 0, len(rs))
	for _, r := range rs {
		var errs []string
		if r.Err != nil {
			errs = append(errs, "scan failed: "+r.Err.Error())
		}
		for _, e := range r.Result.Errors {
			errs = append(errs, e.Error())
		}
		out = append(out, runResultJSON{
			Cleaner:      r.Cleaner.Name(),
			Findings:     r.Result.Findings,
			BytesFreed:   r.Result.BytesFreed,
			Succeeded:    r.Result.Succeeded,
			Failed:       r.Result.Failed,
			DurationMS:   r.Result.DurationMS,
			NotInstalled: r.NotInstalled,
			BusyProcess:  r.BusyProcess,
			Errors:       errs,
		})
	}
	return out
}

func printSummary(results []runner.ExecResult, r *runner.Runner, beforeFS, afterFS, snapReclaimed int64) {
	var total, riskyBytes int64
	var busy, risky []string
	fmt.Println()
	for _, x := range results {
		total += x.Result.BytesFreed
		if x.BusyProcess != "" {
			busy = append(busy, x.Cleaner.Name()+" ("+x.BusyProcess+")")
			continue
		}
		// Findings nobody approved are the risky ones not opted into.
		// Approved ones that did not run say why in their own row.
		if len(x.Findings) > 0 && !slices.ContainsFunc(x.Findings, func(f cleaner.Finding) bool { return f.Approved }) {
			risky = append(risky, x.Cleaner.Name())
			riskyBytes += x.TotalBytes
		}
		// Rows that did no work but were skipped or errored (e.g. budget
		// exhausted) stay: selected items must not vanish from the receipt.
		marker, note, show := tui.ResultRow(x)
		if !show {
			continue
		}
		fmt.Printf("  %s %-22s %s\n", marker, x.Cleaner.Name(), tui.HumanBytes(x.Result.BytesFreed))
		if note != "" {
			fmt.Println(tui.StyleMuted.Render("      ↳ " + note))
		}
	}

	size := tui.StyleAccent.Render(tui.HumanBytes(total))
	fmt.Println()
	switch {
	case r.IsDryRun():
		fmt.Printf("Would free %s. Nothing was deleted.\n", size)
	case r.UsesTombstone():
		fmt.Printf("Moved %s. Undo with `cruft restore` within %d days; the space frees up after that.\n", size, r.RetentionDays())
	default:
		fmt.Printf("Deleted %s. Free space: %s → %s\n", size, tui.HumanBytes(beforeFS), tui.HumanBytes(afterFS))
		if snapReclaimed > 0 {
			fmt.Println(tui.StyleMuted.Render("Removed old Time Machine local snapshots to release " + tui.HumanBytes(snapReclaimed) + "."))
		}
		// The measured gain can lag the deleted total: Docker never shrinks
		// its disk image, and an active backup pins snapshots.
		if total >= 1<<30 && afterFS-beforeFS < total/2 {
			fmt.Println(tui.StyleWarn.Render("Some space isn't free yet: Docker or a running Time Machine backup may still hold it."))
		}
	}
	if len(risky) > 0 {
		fmt.Println(tui.StyleWarn.Render(fmt.Sprintf("Risky, not cleaned: %s (%s). Add `--include-risky` to clean them.",
			strings.Join(risky, ", "), tui.HumanBytes(riskyBytes))))
	}
	if len(busy) > 0 {
		fmt.Println(tui.StyleMuted.Render("Skipped, in use: " + strings.Join(busy, ", ")))
	}
	if n := noRootsNotice(); n != "" {
		fmt.Println(tui.StyleWarn.Render(n))
	}
}

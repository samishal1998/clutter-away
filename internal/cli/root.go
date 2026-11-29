// Package cli wires the cobra commands.
package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/samishal1998/clutter-away/internal/detect"
	"github.com/samishal1998/clutter-away/internal/model"
	"github.com/samishal1998/clutter-away/internal/scan"
	"github.com/samishal1998/clutter-away/internal/tui"
)

type scanFlags struct {
	depth       int
	ecosystems  []string
	noWorktrees bool
	workers     int
}

func (f *scanFlags) register(cmd *cobra.Command) {
	cmd.PersistentFlags().IntVarP(&f.depth, "depth", "d", 6, "how many directory levels below each root to search for projects")
	cmd.PersistentFlags().StringSliceVarP(&f.ecosystems, "eco", "e", nil, "limit to ecosystems (node,rust)")
	cmd.PersistentFlags().BoolVar(&f.noWorktrees, "no-worktrees", false, "don't follow linked git worktrees outside the given roots")
	cmd.PersistentFlags().IntVar(&f.workers, "workers", 8, "parallel workers for git and size measurement")
}

func (f *scanFlags) options(roots []string) (scan.Options, error) {
	if len(roots) == 0 {
		roots = []string{"."}
	}
	for _, e := range f.ecosystems {
		if e != string(model.Node) && e != string(model.Rust) {
			return scan.Options{}, fmt.Errorf("unknown ecosystem %q (supported: node, rust)", e)
		}
	}
	return scan.Options{
		Roots:           roots,
		MaxDepth:        f.depth,
		FollowWorktrees: !f.noWorktrees,
		Detectors:       detect.ByName(f.ecosystems),
		Workers:         f.workers,
	}, nil
}

// Execute runs the CLI.
func Execute(version string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var sf scanFlags
	root := &cobra.Command{
		Use:   "clutter-away [path...]",
		Short: "Find and clear build artifacts and caches across your projects",
		Long: `clutter-away scans directories for Node and Rust projects, groups them by
git repository and worktree, and clears regenerable artifacts like
node_modules and target/.

Safety rules:
  ✓ safe     gitignored (or an unambiguous artifact outside git) — selected by default
  ! caution  untracked but not gitignored, or an ambiguous name outside git — opt-in
  ✗ blocked  contains git-tracked files — never deleted

With no subcommand it opens the interactive TUI.`,
		Args:          cobra.ArbitraryArgs,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := sf.options(args)
			if err != nil {
				return err
			}
			return tui.Run(opts)
		},
	}
	sf.register(root)
	root.AddCommand(scanCmd(ctx, &sf), cleanCmd(ctx, &sf), statusCmd(ctx, &sf))

	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// runScan scans with a one-line progress indicator on stderr when it is a TTY.
func runScan(ctx context.Context, opts scan.Options) (*model.Result, error) {
	tty := isatty.IsTerminal(os.Stderr.Fd())
	var mu sync.Mutex
	var last time.Time
	if tty {
		opts.Progress = func(e scan.Event) {
			mu.Lock()
			defer mu.Unlock()
			if time.Since(last) < 80*time.Millisecond {
				return
			}
			last = time.Now()
			msg := fmt.Sprintf("%s… %d dirs, %d projects", e.Phase, e.Dirs, e.Projects)
			if e.Total > 0 {
				msg = fmt.Sprintf("%s… %d/%d", e.Phase, e.Done, e.Total)
			}
			fmt.Fprintf(os.Stderr, "\r\033[2K%s", msg)
		}
	}
	res, err := scan.Run(ctx, opts)
	if tty {
		fmt.Fprint(os.Stderr, "\r\033[2K")
	}
	return res, err
}

func confirm(prompt string) bool {
	fmt.Fprintf(os.Stderr, "%s [y/N] ", prompt)
	var ans string
	fmt.Scanln(&ans)
	ans = strings.ToLower(strings.TrimSpace(ans))
	return ans == "y" || ans == "yes"
}

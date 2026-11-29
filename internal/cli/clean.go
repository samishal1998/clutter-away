package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/samishal1998/clutter-away/internal/clean"
	"github.com/samishal1998/clutter-away/internal/model"
	"github.com/samishal1998/clutter-away/internal/style"
)

func cleanCmd(ctx context.Context, sf *scanFlags) *cobra.Command {
	var dryRun, yes, includeCaution bool
	var minSize string
	var kinds []string
	cmd := &cobra.Command{
		Use:   "clean [path...]",
		Short: "Delete safe artifacts (asks for confirmation unless --yes)",
		Example: `  clutter-away clean ~/projects --dry-run
  clutter-away clean ~/projects --eco rust --min-size 500MB
  clutter-away clean . --kind node_modules -y`,
		RunE: func(cmd *cobra.Command, args []string) error {
			min, err := model.ParseSize(minSize)
			if err != nil {
				return err
			}
			opts, err := sf.options(args)
			if err != nil {
				return err
			}
			res, err := runScan(ctx, opts)
			if err != nil {
				return err
			}
			targets := filterKinds(clean.Selectable(res.Artifacts(), includeCaution, min), kinds)
			if len(targets) == 0 {
				fmt.Println("Nothing to clean.")
				return nil
			}

			var total int64
			for _, a := range targets {
				total += a.Size
				fmt.Printf("%s %10s  %s\n", style.SafetyIcon(a.Safety), model.HumanSize(a.Size), style.Tilde(a.Path))
			}
			skippedCaution := 0
			for _, a := range res.Artifacts() {
				if a.Safety == model.Caution && !includeCaution {
					skippedCaution++
				}
			}
			fmt.Printf("\n%d item(s), %s\n", len(targets), style.Size.Render(model.HumanSize(total)))
			if skippedCaution > 0 {
				fmt.Println(style.Dim.Render(fmt.Sprintf("%d caution item(s) skipped — review with `clutter-away scan`, include with --include-caution", skippedCaution)))
			}
			if dryRun {
				fmt.Println(style.Dim.Render("dry run: nothing deleted"))
				return nil
			}
			if !yes && !confirm("Delete these?") {
				fmt.Println("Aborted.")
				return nil
			}

			var freed int64
			failed := 0
			for _, o := range clean.Run(targets, clean.Options{}) {
				if o.Err != nil {
					failed++
					fmt.Fprintf(os.Stderr, "%s %s: %v\n", style.Danger.Render("skipped"), style.Tilde(o.Artifact.Path), o.Err)
				}
				freed += o.Freed
			}
			fmt.Printf("%s freed %s", style.OK.Render("✓"), style.Size.Render(model.HumanSize(freed)))
			if failed > 0 {
				fmt.Printf(", %d skipped", failed)
			}
			fmt.Println()
			return nil
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be deleted")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	cmd.Flags().BoolVar(&includeCaution, "include-caution", false, "also delete caution items (untracked but not gitignored)")
	cmd.Flags().StringVar(&minSize, "min-size", "", "skip artifacts smaller than this (e.g. 100MB)")
	cmd.Flags().StringSliceVarP(&kinds, "kind", "k", nil, "only these artifact names (e.g. node_modules,target)")
	return cmd
}

func filterKinds(arts []*model.Artifact, kinds []string) []*model.Artifact {
	if len(kinds) == 0 {
		return arts
	}
	want := map[string]bool{}
	for _, k := range kinds {
		want[k] = true
	}
	var out []*model.Artifact
	for _, a := range arts {
		if want[a.Name] {
			out = append(out, a)
		}
	}
	return out
}

func statusCmd(ctx context.Context, sf *scanFlags) *cobra.Command {
	var dirtyOnly bool
	cmd := &cobra.Command{
		Use:   "status [path...]",
		Short: "Show git state of every repo and worktree found",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := sf.options(args)
			if err != nil {
				return err
			}
			res, err := runScan(ctx, opts)
			if err != nil {
				return err
			}
			for _, r := range res.Repos {
				if dirtyOnly && !anyDirty(r) && !anyAhead(r) {
					continue
				}
				head := style.Repo.Render(r.Name)
				if r.Remote != "" {
					head += "  " + style.Remote.Render(r.Remote)
				}
				fmt.Println(head)
				for _, w := range r.Worktrees {
					fmt.Printf("  %-30s %s  %s\n", style.Branch.Render("⎇ "+w.Label()), style.GitBadge(w.Status), style.Dim.Render(style.Tilde(w.Path)))
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dirtyOnly, "dirty", false, "only repos with uncommitted or unpushed work")
	return cmd
}

func anyAhead(r *model.Repo) bool {
	for _, w := range r.Worktrees {
		if w.Status.Ahead > 0 {
			return true
		}
	}
	return false
}

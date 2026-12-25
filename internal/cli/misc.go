package cli

import (
	"fmt"
	goruntime "runtime"

	"github.com/spf13/cobra"
)

func (a *App) newVersionCmd(flags *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print CLI version and build metadata",
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.initRuntime(cmd, flags)
			if err != nil {
				return err
			}
			info := map[string]string{
				"version": a.Build.Version,
				"commit":  a.Build.Commit,
				"date":    a.Build.Date,
				"go":      goruntime.Version(),
				"os":      goruntime.GOOS,
				"arch":    goruntime.GOARCH,
			}
			if r.p.JSON {
				return r.p.WriteJSON(info)
			}
			fmt.Fprintf(r.p.Out, "modelpod %s (commit %s, built %s, %s/%s)\n",
				a.Build.Version, a.Build.Commit, a.Build.Date, goruntime.GOOS, goruntime.GOARCH)
			return nil
		},
	}
}

func (a *App) newCompletionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:       "completion [bash|zsh|fish|powershell]",
		Short:     "Generate shell completion scripts",
		ValidArgs: []string{"bash", "zsh", "fish", "powershell"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := cmd.Root()
			switch args[0] {
			case "bash":
				return root.GenBashCompletionV2(a.Out, true)
			case "zsh":
				return root.GenZshCompletion(a.Out)
			case "fish":
				return root.GenFishCompletion(a.Out, true)
			case "powershell":
				return root.GenPowerShellCompletionWithDesc(a.Out)
			default:
				return fmt.Errorf("unsupported shell %q", args[0])
			}
		},
	}
	return cmd
}

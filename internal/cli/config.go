package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/modelpod/cli/internal/config"
	"github.com/modelpod/cli/internal/exitcode"
)

func (a *App) newConfigCmd(flags *globalFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Read or update local CLI settings",
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List all settings and config file path",
			RunE: func(cmd *cobra.Command, args []string) error {
				r, err := a.initRuntime(cmd, flags)
				if err != nil {
					return err
				}
				items := make(map[string]string, len(config.Keys()))
				rows := make([][]string, 0, len(config.Keys()))
				for _, k := range config.Keys() {
					v, _ := r.cfg.Get(k)
					items[k] = v
					if v == "" {
						rows = append(rows, []string{k, "(unset)"})
					} else {
						rows = append(rows, []string{k, v})
					}
				}
				if r.p.JSON {
					return r.p.WriteJSON(map[string]any{
						"path":   config.Path(r.cfgDir),
						"values": items,
					})
				}
				fmt.Fprintf(r.p.Out, "Config file: %s\n\n", config.Path(r.cfgDir))
				r.p.Table([]string{"KEY", "VALUE"}, rows)
				return nil
			},
		},
		&cobra.Command{
			Use:   "get <key>",
			Short: "Get one setting value",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				r, err := a.initRuntime(cmd, flags)
				if err != nil {
					return err
				}
				v, err := r.cfg.Get(args[0])
				if err != nil {
					return exitcode.Wrap(exitcode.Validation, err)
				}
				if r.p.JSON {
					return r.p.WriteJSON(map[string]string{"key": args[0], "value": v})
				}
				fmt.Fprintln(r.p.Out, v)
				return nil
			},
		},
		&cobra.Command{
			Use:   "set <key> <value>",
			Short: "Update one setting value",
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				r, err := a.initRuntime(cmd, flags)
				if err != nil {
					return err
				}
				if err := r.cfg.Set(args[0], args[1]); err != nil {
					return exitcode.Wrap(exitcode.Validation, err)
				}
				if err := config.Save(r.cfgDir, r.cfg); err != nil {
					return err
				}
				if r.p.JSON {
					return r.p.WriteJSON(map[string]string{"key": args[0], "value": args[1]})
				}
				fmt.Fprintf(r.p.Out, "Set %s = %s\n", args[0], args[1])
				return nil
			},
		},
	)

	return cmd
}

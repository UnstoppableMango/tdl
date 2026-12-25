package cli

import (
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/unstoppablemango/tdl/internal/config"
	"github.com/unstoppablemango/tdl/internal/sema"
)

func newCheckCmd() *cobra.Command {
	var allowLossy []string
	cmd := &cobra.Command{
		Use:   "check <file>...",
		Short: "Parse and lower a TDL file and report every problem found",
		Args:  cobra.MinimumNArgs(1),

		ValidArgsFunction: tdlFiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			return eachFile(cmd, args, func(path string) error {
				file, err := loadFile(cmd, path)
				if err != nil {
					return err
				}
				cfg, err := config.Find(filepath.Dir(path))
				if err != nil {
					return err
				}
				reader := foreignReader{cmd.Context(), cfg, allowLossy, map[string]string{}}
				if _, diags := sema.Lower(file, sema.WithLoader(sema.FSLoader{}), sema.WithReader(reader)); len(diags) > 0 {
					return diags
				}
				return nil
			})
		},
	}
	cmd.Flags().StringSliceVar(&allowLossy, "allow-lossy", nil, "silence foreign import warnings with these loss codes")
	registerCompletion(cmd, "allow-lossy", completeLossCodes)
	return cmd
}

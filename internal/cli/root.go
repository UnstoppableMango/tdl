// Package cli wires up the tdl command-line interface.
package cli

import "github.com/spf13/cobra"

// Execute builds and runs the tdl root command.
func Execute() error {
	return newRootCmd().Execute()
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "tdl",
		Short:         "tdl compiles Type Description Language source into other structured formats",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newAstCmd())
	root.AddCommand(newCheckCmd())
	root.AddCommand(newFmtCmd())
	root.AddCommand(newGenCmd())
	root.AddCommand(newImportCmd())
	root.AddCommand(newIrCmd())
	root.AddCommand(newLspCmd())
	root.AddCommand(newPlayCmd())
	root.AddCommand(newRequestCmd())
	root.AddCommand(newSkillsCmd())
	root.AddCommand(newTokensCmd())
	root.AddCommand(newVersionCmd())
	return root
}

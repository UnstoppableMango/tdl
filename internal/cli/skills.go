package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/unstoppablemango/tdl/skills"
)

// skillMarker marks a skill folder tdl installed, holding toolVersion, so
// a later install may replace it.
const skillMarker = ".tdl-skill"

// agentDirs are the skill folders of each --agent value, relative to the
// project root or the home directory.
var agentDirs = map[string][]string{
	"claude": {filepath.Join(".claude", "skills")},
	"agents": {filepath.Join(".agents", "skills")},
	"all":    {filepath.Join(".claude", "skills"), filepath.Join(".agents", "skills")},
}

func newSkillsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "List or install the agent skills built into tdl",
	}
	cmd.AddCommand(newSkillsListCmd(), newSkillsInstallCmd())
	return cmd
}

func newSkillsListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "Print each skill's name and description",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			list, err := skills.List()
			for _, s := range list {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", s.Name, s.Description)
			}
			return err
		},
	}
}

func newSkillsInstallCmd() *cobra.Command {
	var agent, dir string
	var global, force bool
	cmd := &cobra.Command{
		Use:   "install [name...]",
		Short: "Install every skill, or the named ones, into agents' skill folders",
		Long: `Install writes each skill into .claude/skills and .agents/skills at the
git root, or in the current directory outside a repository. A folder tdl
installed is replaced; another of the same name is refused without --force.`,
		ValidArgsFunction: completeSkills,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dir != "" && (global || cmd.Flags().Changed("agent")) {
				return errors.New("--dir cannot be combined with --global or --agent")
			}
			names, err := skillNames(args)
			if err != nil {
				return err
			}
			parents, err := skillParents(agent, dir, global)
			if err != nil {
				return err
			}
			for _, p := range parents {
				for _, name := range names {
					if err := checkSkillDest(filepath.Join(p, name), force); err != nil {
						return err
					}
				}
			}
			for _, p := range parents {
				for _, name := range names {
					dest := filepath.Join(p, name)
					if err := installSkill(name, dest); err != nil {
						return err
					}
					fmt.Fprintln(cmd.OutOrStdout(), dest)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&agent, "agent", "all", "agent folders to write: claude, agents, or all")
	cmd.Flags().BoolVar(&global, "global", false, "write under the home directory instead of the project")
	cmd.Flags().StringVar(&dir, "dir", "", "write into this one folder instead")
	cmd.Flags().BoolVar(&force, "force", false, "replace a same-named folder tdl did not install")
	registerCompletion(cmd, "agent", cobra.FixedCompletions([]cobra.Completion{"all", "claude", "agents"}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

// skillNames is every embedded skill, or the named ones, refusing a name
// none has.
func skillNames(args []string) ([]string, error) {
	entries, err := fs.ReadDir(skills.FS, ".")
	if err != nil {
		return nil, err
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	if len(args) == 0 {
		return all, nil
	}
	for _, a := range args {
		if !slices.Contains(all, a) {
			return nil, fmt.Errorf("no skill named %q; tdl skills list prints them", a)
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(args))), nil
}

// skillParents is the folders each skill is written into.
func skillParents(agent, dir string, global bool) ([]string, error) {
	if dir != "" {
		return []string{dir}, nil
	}
	rels, ok := agentDirs[agent]
	if !ok {
		return nil, fmt.Errorf("--agent is %q, want claude, agents, or all", agent)
	}
	var base string
	var err error
	if global {
		base, err = os.UserHomeDir()
	} else {
		base, err = projectRoot()
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rels {
		out = append(out, filepath.Join(base, r))
	}
	return out, nil
}

// projectRoot is the nearest directory holding .git, or the current one.
func projectRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d, nil
		}
		if filepath.Dir(d) == d {
			return wd, nil
		}
	}
}

// checkSkillDest refuses a folder tdl did not install, unless forced.
func checkSkillDest(dest string, force bool) error {
	if _, err := os.Stat(dest); errors.Is(err, fs.ErrNotExist) || force {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dest, skillMarker)); err != nil {
		return fmt.Errorf("%s exists and tdl did not install it; pass --force to replace it", dest)
	}
	return nil
}

// installSkill replaces dest with the embedded skill and its marker.
func installSkill(name, dest string) error {
	sub, err := fs.Sub(skills.FS, name)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.CopyFS(dest, sub); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, skillMarker), []byte(toolVersion+"\n"), 0o644)
}

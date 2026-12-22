package cli

import (
	"bytes"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/skills"
)

// Shell completion is cobra's: `tdl completion <shell>` writes a script
// that calls the hidden __complete command, so every shell is offered the
// values below. Completion never starts a plugin.

// tdlFiles completes a positional argument to .tdl files and directories.
func tdlFiles(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return []cobra.Completion{"tdl"}, cobra.ShellCompDirectiveFilterFileExt
}

// oneTDLFile is tdlFiles for a command taking at most one file.
func oneTDLFile(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return tdlFiles(cmd, args, toComplete)
}

// completeTargets offers every built-in backend and every plugin on PATH.
func completeTargets(_ *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return backendChoices(gen.BuiltinNames(), toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeImporters offers the built-in backends that import and every
// plugin on PATH, which is asked whether it imports only when it runs.
func completeImporters(_ *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return backendChoices(gen.ReverseNames(), toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeDeclaredTargets offers the targets the files named so far
// declare, as gen lowers them. With no file yet, or one that does not
// lower, it offers what request does.
func completeDeclaredTargets(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	names, ok := declaredTargets(args)
	if !ok {
		return completeTargets(cmd, args, toComplete)
	}
	plugins := gen.PathPlugins()
	var out []cobra.Completion
	for _, name := range names {
		if strings.HasPrefix(name, toComplete) {
			out = append(out, describe(name, plugins))
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

// declaredTargets lowers each file and returns the names of its target
// blocks, sorted. A target block may name what an import declares, so
// each file lowers with the loader gen uses.
func declaredTargets(paths []string) ([]string, bool) {
	if len(paths) == 0 {
		return nil, false
	}
	var names []string
	for _, path := range paths {
		if isStdin(path) {
			return nil, false
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, false
		}
		file, err := parser.Parse(path, bytes.NewReader(data))
		if err != nil {
			return nil, false
		}
		model, diags := sema.Lower(file, sema.WithLoader(sema.FSLoader{}))
		if len(diags) > 0 {
			return nil, false
		}
		for _, b := range model.GetTargets() {
			names = append(names, b.GetMeta().GetName())
		}
	}
	if len(names) == 0 {
		return nil, false
	}
	slices.Sort(names)
	return slices.Compact(names), true
}

// backendChoices offers builtins, described "built in", then every plugin
// on PATH, described by its path.
func backendChoices(builtins []string, toComplete string) []cobra.Completion {
	plugins := gen.PathPlugins()
	var out []cobra.Completion
	for _, name := range slices.Concat(builtins, slices.Sorted(maps.Keys(plugins))) {
		if strings.HasPrefix(name, toComplete) {
			out = append(out, describe(name, plugins))
		}
	}
	return out
}

// describe names a target's backend: "built in", the plugin's path, or
// nothing for a target no backend serves.
func describe(name string, plugins map[string]string) cobra.Completion {
	if _, builtin := gen.Builtin(name); builtin {
		return cobra.CompletionWithDesc(name, "built in")
	}
	if path, ok := plugins[name]; ok {
		return cobra.CompletionWithDesc(name, path)
	}
	return name
}

// commaList completes a comma-separated flag value: each word offered
// follows what is already typed, leaves out the words already given, and
// takes no space after it, so another comma can follow. A word in first
// is offered only as the first value, and nothing follows it.
func commaList(words, first []string) cobra.CompletionFunc {
	return func(_ *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		directive := cobra.ShellCompDirectiveNoSpace | cobra.ShellCompDirectiveNoFileComp
		given, word := "", toComplete
		if i := strings.LastIndex(toComplete, ","); i >= 0 {
			given, word = toComplete[:i+1], toComplete[i+1:]
		}
		have := strings.Split(strings.TrimSuffix(given, ","), ",")
		candidates := words
		if given == "" {
			candidates = slices.Concat(first, words)
		} else if slices.ContainsFunc(have, func(w string) bool { return slices.Contains(first, w) }) {
			return nil, directive
		}

		var out []cobra.Completion
		for _, w := range candidates {
			if strings.HasPrefix(w, word) && !slices.Contains(have, w) {
				out = append(out, given+w)
			}
		}
		return out, directive
	}
}

// completeLossCodes completes --allow-lossy.
var completeLossCodes = commaList(host.LossCodes, nil)

// registerCompletion attaches a flag's completion. It fails only for a
// flag the command lacks, which the tests would catch.
func registerCompletion(cmd *cobra.Command, flag string, f cobra.CompletionFunc) {
	if err := cmd.RegisterFlagCompletionFunc(flag, f); err != nil {
		panic(err)
	}
}

// completeSkills offers the embedded skills not already named, described
// by their frontmatter.
func completeSkills(_ *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	list, _ := skills.List()
	var out []cobra.Completion
	for _, s := range list {
		if strings.HasPrefix(s.Name, toComplete) && !slices.Contains(args, s.Name) {
			out = append(out, cobra.CompletionWithDesc(s.Name, s.Description))
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

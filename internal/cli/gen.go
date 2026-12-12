package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/unstoppablemango/tdl/internal/config"
	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/plugin"
)

func newGenCmd() *cobra.Command {
	return genWith(gen.Open)
}

// genCmd builds the command over a resolver, so a test can serve a
// backend tdl does not compile in.
func genCmd(resolve func(string) (plugin.Backend, error)) *cobra.Command {
	return genWith(func(_ context.Context, name string, _ bool) (plugin.Backend, error) { return resolve(name) })
}

func genWith(resolve func(ctx context.Context, name string, watch bool) (plugin.Backend, error)) *cobra.Command {
	r := &genRun{resolve: resolve}

	cmd := &cobra.Command{
		Use:   "gen <file>...",
		Short: "Generate code from a TDL file",
		Long: "Generate code from a TDL file.\n\n" +
			"Every target block in the file runs. A target block exists, so it\n" +
			"generates; --target narrows a run to one backend.\n\n" +
			"A target tdl has no backend for resolves to tdl-gen-<name> on\n" +
			"PATH. Both kinds speak the same protocol.\n\n" +
			"Where output goes comes from the block's own `out` directive,\n" +
			"relative to the file declaring the block, and -o, relative to the\n" +
			"working directory, overrides it for one invocation.\n\n" +
			"--verify generates and compares against disk without writing,\n" +
			"exiting non-zero when they differ. --clean first removes the files\n" +
			"an earlier run wrote, which .tdl-output in the directory lists.\n" +
			"A file there that tdl did not write is never overwritten or removed.\n\n" +
			"--make <target> writes a make dependency file at <target> once\n" +
			"every file has generated, or verified, with no error: a rule naming\n" +
			"<target> and every file the run read, imports and tdl.toml included,\n" +
			"then an empty rule for each, as gcc -MD -MP writes. A Makefile\n" +
			"passes $@ and -includes the file. A failed run leaves it alone.\n\n" +
			"--watch regenerates when the file changes, holding open any\n" +
			"plugin that declared it can serve more than one request. It\n" +
			"takes a single file, since it does not return.\n\n" +
			"A warning naming a loss code, such as lossy.collection, is\n" +
			"silenced by the [lossy] table of the nearest tdl.toml above the\n" +
			"file, or by --allow-lossy.\n\n" +
			"--strict exits non-zero when any warning survives that silencing,\n" +
			"with or without a loss code, once every file has run; files are\n" +
			"still written. [lossy] strict = true in tdl.toml turns it on for\n" +
			"the files below it, and --strict=false turns it off.\n\n" +
			"A target block's post directive names commands from the [post]\n" +
			"table of that tdl.toml, which run over each file before it is\n" +
			"compared or written: each reads the content on stdin and writes\n" +
			"the new content to stdout, runs in the directory holding\n" +
			"tdl.toml, and has {file} in its command line replaced with the\n" +
			"file's destination relative to there. Its check directive names\n" +
			"commands from [check], which run in a temporary copy of the\n" +
			"processed output beside the output directory, and a failure\n" +
			"writes nothing; --verify runs no check.",
		Args: cobra.MinimumNArgs(1),

		ValidArgsFunction: tdlFiles,
		RunE: func(cmd *cobra.Command, args []string) error {
			if r.watch && r.verify {
				return fmt.Errorf("--watch regenerates, so it cannot be combined with --verify")
			}
			if r.watch && len(args) > 1 {
				return fmt.Errorf("--watch takes a single file, got %d", len(args))
			}
			if cmd.Flags().Changed("make") && r.makeTarget == "" {
				return fmt.Errorf("--make needs a target to name in the dependency file")
			}
			if r.watch && r.makeTarget != "" {
				return fmt.Errorf("--watch does not finish, so it cannot be combined with --make")
			}
			if r.verify && r.clean {
				return fmt.Errorf("--verify writes nothing, so it cannot be combined with --clean")
			}

			// Imports resolve next to the importing file, and stdin has no
			// directory.
			for _, path := range args {
				if isStdin(path) {
					return fmt.Errorf("gen needs a file on disk: an import resolves next to it, and %s has no directory", stdinName)
				}
			}

			r.cmd = cmd
			r.backends = map[string]plugin.Backend{}
			defer r.close()

			if !r.watch {
				r.cleaned, r.expected = map[string]bool{}, map[string]map[string]bool{}
				r.read, r.outputs = map[string]bool{}, map[string]bool{}
				if err := eachFile(cmd, args, r.generate); err != nil {
					return errors.Join(err, strictError(r.warned))
				}
				if err := r.orphans(); err != nil {
					return errors.Join(err, strictError(r.warned))
				}
				if err := strictError(r.warned); err != nil {
					return err
				}
				return r.depFile()
			}

			// Errors are reported and the watch continues.
			path := args[0]
			save := func() {
				// Each save is its own run for --clean.
				r.cleaned, r.warned = map[string]bool{}, 0
				err := r.generate(path)
				if err := errors.Join(err, strictError(r.warned)); err != nil {
					fmt.Fprintln(cmd.ErrOrStderr(), err)
				}
			}
			// Read before the first run, so a save during it is not missed.
			last, _ := os.ReadFile(path)
			save()
			fmt.Fprintf(cmd.ErrOrStderr(), "watching %s\n", path)
			gen.WatchFrom(cmd.Context().Done(), path, last, save)
			return nil
		},
	}

	cmd.Flags().StringVar(&r.target, "target", "", "generate only this target")
	cmd.Flags().StringVarP(&r.out, "out", "o", "", "write here instead of the target block's out directive")
	cmd.Flags().BoolVar(&r.verify, "verify", false, "generate and compare against disk without writing")
	cmd.Flags().BoolVar(&r.clean, "clean", false, "remove the files tdl wrote before writing")
	cmd.Flags().BoolVar(&r.watch, "watch", false, "regenerate when the file changes")
	cmd.Flags().StringVar(&r.makeTarget, "make", "", "after a successful run, write a make dependency file for this target")
	cmd.Flags().StringSliceVar(&r.allowLossy, "allow-lossy", nil, "silence warnings with these loss codes")
	cmd.Flags().BoolVar(&r.strict, "strict", false, strictUsage)
	registerCompletion(cmd, "target", completeDeclaredTargets)
	registerCompletion(cmd, "allow-lossy", completeLossCodes)
	return cmd
}

// genRun is one invocation of gen and the state it keeps across files or
// saves.
type genRun struct {
	cmd    *cobra.Command
	target string
	out    string
	verify bool
	clean  bool
	watch  bool

	// makeTarget is the make target --make writes a dependency file for.
	makeTarget string

	// read holds every file the run read, and outputs every file it wrote
	// or verified, for --make.
	read    map[string]bool
	outputs map[string]bool

	// allowLossy holds the loss codes --allow-lossy silences, beside those
	// tdl.toml allows.
	allowLossy []string

	// strict is --strict, and warned counts the warnings printed for
	// files under it, by the flag or by their tdl.toml.
	strict bool
	warned int

	// cleaned holds the output directories --clean has emptied in this run.
	// Each is emptied once, since -o applies to every file given.
	cleaned map[string]bool

	// expected holds, per output directory, every path --verify found a
	// target would write there, known only once every file has run.
	expected map[string]map[string]bool

	// resolve finds the backend serving a target name, holding a plugin
	// open under --watch.
	resolve func(ctx context.Context, name string, watch bool) (plugin.Backend, error)

	// backends caches each resolved backend. Under --watch a plugin that
	// declared reuse is held open here across saves.
	backends map[string]plugin.Backend
}

// backend resolves the backend serving a target, once per name.
func (r *genRun) backend(ctx context.Context, name string) (plugin.Backend, error) {
	if b, ok := r.backends[name]; ok {
		return b, nil
	}

	b, err := r.resolve(ctx, name, r.watch)
	if err != nil {
		return nil, err
	}
	r.backends[name] = b
	return b, nil
}

func (r *genRun) close() {
	for _, b := range r.backends {
		if c, ok := b.(io.Closer); ok {
			_ = c.Close()
		}
	}
}

// generate runs every target block in one file.
func (r *genRun) generate(path string) error {
	cmd := r.cmd
	file, err := loadFile(cmd, path)
	if err != nil {
		return err
	}

	loader := &sema.Recording{Loader: sema.FSLoader{}}
	model, diags := sema.Lower(file, sema.WithLoader(loader))
	if len(diags) > 0 {
		return diags
	}

	cfg, err := config.Find(filepath.Dir(path))
	if err != nil {
		return err
	}
	if r.makeTarget != "" {
		r.read[path] = true
		for _, name := range loader.Names() {
			r.read[name] = true
		}
		if cfg.Path != "" {
			r.read[cfg.Path] = true
		}
	}

	strict := strictFor(cmd, cfg, r.strict)
	report := func(diags []*plugin.Diagnostic) {
		reportDiagnostics(cmd, diags)
		if strict {
			r.warned += countWarnings(diags)
		}
	}

	targets, err := gen.Targets(model, r.out)
	if err != nil {
		return err
	}
	if len(targets) == 0 {
		return fmt.Errorf("%s declares no target blocks", path)
	}

	ran, stale := 0, 0
	for _, t := range targets {
		if r.target != "" && t.Name != r.target {
			continue
		}

		mode := gen.ModeWrite
		out := filepath.Clean(t.Out)
		switch {
		case r.verify:
			mode = gen.ModeVerify
			if r.expected[out] == nil {
				r.expected[out] = map[string]bool{}
			}
		case r.clean && !r.cleaned[out]:
			mode = gen.ModeClean
		}

		backend, err := r.backend(cmd.Context(), t.Name)
		if err != nil {
			return err
		}

		// Checked before running so a mistyped directive fails with a
		// position instead of after some files are written.
		problems := host.CheckDirectives(t.Name, model, backend.Describe())
		report(problems)
		if host.Fatal(problems) {
			return fmt.Errorf("target %s uses a directive incorrectly", t.Name)
		}

		if t.Post, err = gen.ResolvePost(t.Block, cfg); err != nil {
			return err
		}
		if t.Checks, err = host.ResolveChecks(t.Block, cfg); err != nil {
			return err
		}
		t.Loader = loader

		result, err := gen.Run(cmd.Context(), backend, t, model, mode)
		// A directory counts as cleaned once Clean has run on it, or once a
		// run reusing kept output succeeds; a failure before then, such as
		// a check, leaves it for the next file to clean.
		if mode == gen.ModeClean && (result.Cleaned || err == nil) {
			r.cleaned[out] = true
		}
		report(host.Silence(result.Diagnostics, slices.Concat(cfg.Allowed(t.Name), r.allowLossy)))
		if err != nil {
			return err
		}
		for _, removed := range result.Removed {
			fmt.Fprintln(cmd.OutOrStdout(), "removed "+removed)
		}
		for _, w := range result.Written {
			fmt.Fprintln(cmd.OutOrStdout(), w)
		}
		if r.makeTarget != "" {
			for _, p := range slices.Concat(result.Written, result.Expected, result.Kept) {
				r.outputs[p] = true
			}
			for _, p := range result.Read {
				r.read[p] = true
			}
		}
		for _, p := range result.Expected {
			r.expected[out][p] = true
		}
		for _, s := range result.Stale {
			fmt.Fprintf(cmd.ErrOrStderr(), "%s: %s\n", s.Path, s.Reason)
		}
		stale += len(result.Stale)
		ran++
	}

	if ran == 0 {
		return fmt.Errorf("no target named %s in %s", r.target, path)
	}
	if stale > 0 {
		return fmt.Errorf("%d file(s) would change; run without --verify to update them", stale)
	}
	return nil
}

// orphans reports, after --verify has run every file, each file tdl wrote
// into an output directory that nothing given would write any more.
func (r *genRun) orphans() error {
	stale := 0
	for _, out := range slices.Sorted(maps.Keys(r.expected)) {
		orphans, err := gen.Orphaned(out, r.expected[out])
		if err != nil {
			return err
		}
		for _, s := range orphans {
			fmt.Fprintf(r.cmd.ErrOrStderr(), "%s: %s\n", s.Path, s.Reason)
		}
		stale += len(orphans)
	}
	if stale > 0 {
		return fmt.Errorf("%d file(s) would change; run without --verify to update them", stale)
	}
	return nil
}

// depFile writes the dependency file --make names, once every file has run
// with no error. A path is cleaned and written relative to the working
// directory, as make sees it, unless it lies outside it, so a file named
// two ways is listed once.
func (r *genRun) depFile() error {
	if r.makeTarget == "" {
		return nil
	}
	if err := r.checkMakeTarget(); err != nil {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	prereqs := make([]string, 0, len(r.read))
	for path := range r.read {
		path = filepath.Clean(path)
		if filepath.IsAbs(path) {
			if rel, err := filepath.Rel(wd, path); err == nil && filepath.IsLocal(rel) {
				path = rel
			}
		}
		prereqs = append(prereqs, filepath.ToSlash(path))
	}
	return gen.WriteDepFile(r.makeTarget, prereqs)
}

// checkMakeTarget refuses a --make target that is a file the run read or
// wrote, which the dependency file would replace. Each is compared by
// identity, so another spelling of the same path is caught too.
func (r *genRun) checkMakeTarget() error {
	target, err := os.Stat(r.makeTarget)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	for _, files := range []map[string]bool{r.read, r.outputs} {
		for path := range files {
			if info, err := os.Stat(path); err == nil && os.SameFile(target, info) {
				return fmt.Errorf("--make %s names %s, which the dependency file would replace", r.makeTarget, path)
			}
		}
	}
	return nil
}

const strictUsage = "exit non-zero when a warning remains after silencing"

// strictFor reports whether a file under cfg is strict: --strict when it
// was given, and [lossy] strict otherwise.
func strictFor(cmd *cobra.Command, cfg *config.Config, flag bool) bool {
	if cmd.Flags().Changed("strict") {
		return flag
	}
	return cfg.Strict
}

// strictError reports the n warnings --strict, or a tdl.toml's [lossy]
// strict, counted over a run.
func strictError(n int) error {
	if n == 0 {
		return nil
	}
	return fmt.Errorf("%d warning(s) remain under --strict", n)
}

// countWarnings counts the diagnostics that are warnings.
func countWarnings(diags []*plugin.Diagnostic) int {
	n := 0
	for _, d := range diags {
		if d.GetSeverity() == plugin.Severity_SEVERITY_WARNING {
			n++
		}
	}
	return n
}

// reportDiagnostics prints backend or directive diagnostics in the
// compiler's diagnostic format.
func reportDiagnostics(cmd *cobra.Command, diags []*plugin.Diagnostic) {
	for _, d := range diags {
		severity := "error"
		if d.GetSeverity() == plugin.Severity_SEVERITY_WARNING {
			severity = "warning"
		}
		msg := d.GetMessage()
		if code := d.GetCode(); code != "" {
			msg += " (" + code + ")"
		}
		pos := d.GetPosition()
		fmt.Fprintf(cmd.ErrOrStderr(), "%s:%d:%d: %s: %s\n",
			pos.GetFilename(), pos.GetLine(), pos.GetColumn(), severity, msg)
	}
}

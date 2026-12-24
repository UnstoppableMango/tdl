package gen

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/internal/output"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// Target is one job with what runs around its backend.
type Target struct {
	Job

	// Post is what runs over each returned file before anything is
	// compared or written, from [ResolvePost]; nil runs nothing.
	Post *Post

	// Checks is what runs over a staged copy of the output directory, with
	// those files written into it, before anything is written, from
	// [host.ResolveChecks]; nil runs nothing. A verify run runs none.
	Checks *host.Checks
}

// Out reads a block's `out("...")` directive, relative to the file
// declaring the block, or returns "" when the block has none.
func Out(block *ir.TargetBlock) string {
	for _, d := range block.GetDirectives() {
		if d.GetName() != host.OutDirective || len(d.GetArgs()) == 0 {
			continue
		}
		out := d.GetArgs()[0].GetText()
		if file := block.GetMeta().GetPosition().GetFilename(); out != "" && file != "" && !host.Rooted(out) {
			out = filepath.Join(filepath.Dir(file), out)
		}
		return out
	}
	return ""
}

// Mode is what a run does with the files a backend returns.
type Mode int

const (
	// ModeWrite writes them.
	ModeWrite Mode = iota
	// ModeVerify compares them against disk and writes nothing.
	ModeVerify
	// ModeClean empties the output directory first, unless a run earlier
	// in the invocation did, then writes.
	ModeClean
)

// Result is what one target produced.
type Result struct {
	Target   string
	Written  []string
	Removed  []string
	Stale    []output.Stale
	Expected []string // what a verify run would write
	Reused   []string // what a nondeterministic backend wrote before, reused

	Diagnostics []*plugin.Diagnostic
}

// Run generates one target's request and does what mode says with the
// result, opening its output directory through dirs.
func Run(ctx context.Context, backend plugin.Backend, target Target, mode Mode, dirs *output.Dirs) (Result, error) {
	req, name, out := target.Request, target.Request.GetTarget(), target.Request.GetOut()
	req.DryRun = mode == ModeVerify
	dir, err := dirs.Open(out)
	if err != nil {
		return Result{Target: name}, fmt.Errorf("target %s: %w", name, err)
	}

	var hash string
	if backend.Describe().Nondeterministic {
		if hash, err = RequestHash(req); err != nil {
			return Result{Target: name}, fmt.Errorf("target %s: %w", name, err)
		}
		if result, done, err := reuse(name, out, dir, hash, mode); done || err != nil {
			return result, err
		}
	}

	resp, err := backend.Generate(ctx, req)
	if err != nil {
		return Result{Target: name}, fmt.Errorf("target %s: %w", name, err)
	}

	result := Result{Target: name, Diagnostics: resp.GetDiagnostics()}
	if host.Fatal(resp.GetDiagnostics()) {
		return result, fmt.Errorf("target %s reported errors", name)
	}

	files, err := target.Post.Apply(ctx, out, resp.GetFiles())
	if err != nil {
		return result, fmt.Errorf("target %s: %w", name, err)
	}

	if mode == ModeVerify {
		want := map[string]string{}
		for _, f := range files {
			want[f.GetPath()] = output.Digest(f.GetContent())
		}
		result.Stale, err = dir.Stale(want)
		result.Expected = joined(out, want)
		if err != nil {
			return result, fmt.Errorf("target %s: %w", name, err)
		}
		return result, nil
	}

	plan, err := dir.Plan(files, mode == ModeClean)
	if err != nil {
		return result, fmt.Errorf("target %s: %w", name, err)
	}
	// Checked before anything is cleaned, written, or marked, so a failing
	// check leaves the directory as it was.
	if err := target.Checks.Run(ctx, out, files, plan.Removes()); err != nil {
		return result, fmt.Errorf("target %s: %w", name, err)
	}
	var record *output.Reuse
	if hash != "" {
		record = &output.Reuse{Target: name, Request: hash, Diagnostics: resp.GetDiagnostics()}
	}
	// Written files are listed even when writing fails part way.
	result.Written, result.Removed, err = dir.Commit(plan, record)
	if err != nil {
		return result, fmt.Errorf("target %s: %w", name, err)
	}
	return result, nil
}

// reuse decides, for a nondeterministic backend, whether the files it wrote
// for the same request still stand, so the request need not be sent. A
// verify run never sends it: a backend that answers differently each time
// would always differ, so a changed request is stale without asking.
// A clean run always regenerates.
func reuse(name, out string, dir *output.Dir, hash string, mode Mode) (Result, bool, error) {
	result := Result{Target: name}
	if mode == ModeClean {
		return result, false, nil
	}
	record, ok := dir.Reused(name)
	same := ok && record.Request == hash
	var stale []output.Stale
	// A verify run compares even a changed record's files, so they are
	// expected rather than orphans.
	if same || mode == ModeVerify {
		var err error
		if stale, err = dir.Stale(record.Files); err != nil {
			return result, true, fmt.Errorf("target %s: %w", name, err)
		}
	}
	if same {
		// Reused files are reported with the warnings they were written with.
		result.Diagnostics = record.Diagnostics
	}

	switch {
	case mode == ModeVerify && !ok:
		result.Stale = []output.Stale{{Path: out, Reason: "target " + name + " has never been generated here"}}
	case mode == ModeVerify && !same:
		result.Stale = []output.Stale{{Path: out, Reason: "target " + name + "'s request changed since its files were generated"}}
		result.Expected = joined(out, record.Files)
	case mode == ModeVerify:
		result.Stale, result.Expected = stale, joined(out, record.Files)
	case same && len(stale) == 0:
		result.Reused = joined(out, record.Files)
	default:
		// A changed request, or a reused file edited or removed: regenerate.
		return result, false, nil
	}
	return result, true, nil
}

// joined is each slash-separated path in files joined to out, sorted.
func joined(out string, files map[string]string) []string {
	var paths []string
	for _, path := range slices.Sorted(maps.Keys(files)) {
		paths = append(paths, filepath.Join(out, filepath.FromSlash(path)))
	}
	return paths
}

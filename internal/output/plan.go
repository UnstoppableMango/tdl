package output

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"

	"github.com/unstoppablemango/tdl/plugin"
)

// Plan is a response's files checked against the directory, and what a
// clean would remove first, before anything is written.
type Plan struct {
	files []*plugin.File
	rels  []string // each file's path for the root

	clean   bool
	removes map[string]bool
}

// Plan checks a response's files before anything is written: a path that
// is empty, rooted, or leaves the directory, by ".." or through a symlink,
// and an existing file the marker does not list are refused. Under clean
// the commit first removes the files the marker lists, unless a commit has
// already emptied the directory in this invocation.
func (d *Dir) Plan(files []*plugin.File, clean bool) (*Plan, error) {
	p := &Plan{files: files, rels: make([]string, len(files)), clean: clean && !d.cleaned}
	for i, f := range files {
		rel, err := d.local(f.GetPath(), "write")
		if err != nil {
			return nil, err
		}
		if d.root != nil && !d.owned[filepath.ToSlash(rel)] {
			if _, err := d.root.Stat(rel); err == nil {
				return nil, fmt.Errorf("%s: tdl did not write this file, so it will not overwrite it", d.path(f.GetPath()))
			}
		}
		p.rels[i] = rel
	}
	if p.clean {
		p.removes = map[string]bool{}
		for path := range d.owned {
			p.removes[d.path(path)] = true
		}
	}
	return p, nil
}

// Removes is what the plan's clean removes, as paths joined to the
// directory, or nil when it cleans nothing.
func (p *Plan) Removes() map[string]bool { return p.removes }

// Commit carries out a plan: it removes what the clean removes, and any
// directory that leaves empty, writes the files, then writes the marker
// once, listing every file that landed even when writing failed part way.
// Under reuse it records the plan's files, with their digests, as the
// target's reused output, but only when every file was written; reuse's
// own Files are ignored. It returns what it wrote and removed, as
// paths joined to the directory.
func (d *Dir) Commit(p *Plan, reuse *Reuse) (written, removed []string, err error) {
	if p.clean {
		removed, err = d.clean()
	}
	if err == nil {
		written, err = d.write(p)
	}
	if reuse != nil {
		delete(d.reuse, reuse.Target)
		if err == nil {
			r := *reuse
			r.Files = map[string]string{}
			for i, f := range p.files {
				r.Files[filepath.ToSlash(p.rels[i])] = Digest(f.GetContent())
			}
			d.reuse[r.Target] = r
		}
	}
	return written, removed, errors.Join(err, d.writeMarker())
}

// clean removes the files the marker lists and forgets every reused
// output. A listed path leaving the directory through a symlink is not
// followed: it is reported and stays listed, so the next clean reports it
// again, and the rest are still removed.
func (d *Dir) clean() ([]string, error) {
	d.cleaned = true
	clear(d.reuse)
	var removed []string
	var refused []error
	for _, path := range slices.Sorted(maps.Keys(d.owned)) {
		rel, err := d.local(path, "remove")
		if err != nil {
			refused = append(refused, err)
			continue
		}
		delete(d.owned, path)
		if d.root == nil {
			continue
		}
		switch err := d.root.Remove(rel); {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			d.owned[path] = true
			return removed, errors.Join(append(refused, fmt.Errorf("removing %s: %w", d.path(path), err))...)
		}
		removed = append(removed, d.path(path))
		d.pruneEmpty(filepath.Dir(rel))
	}
	return removed, errors.Join(refused...)
}

// pruneEmpty removes dir and each parent below the directory that removing
// it leaves empty. Removing refuses a directory still holding something, and
// a symlink is never removed, since the directory it names is not emptied.
func (d *Dir) pruneEmpty(dir string) {
	for dir != "." {
		if info, err := d.root.Lstat(dir); err != nil || !info.IsDir() || d.root.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

func (d *Dir) write(p *Plan) ([]string, error) {
	if len(p.files) == 0 {
		return nil, nil
	}
	if err := d.create(); err != nil {
		return nil, err
	}
	written := make([]string, 0, len(p.files))
	for i, f := range p.files {
		path := d.path(f.GetPath())
		if err := d.root.MkdirAll(filepath.Dir(p.rels[i]), 0o755); err != nil {
			return written, fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
		}
		if err := d.root.WriteFile(p.rels[i], f.GetContent(), 0o644); err != nil {
			return written, fmt.Errorf("writing %s: %w", path, err)
		}
		d.owned[filepath.ToSlash(p.rels[i])] = true
		written = append(written, path)
	}
	return written, nil
}

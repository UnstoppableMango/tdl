// Package output owns the output directory: the files tdl writes there, its
// marker, and the reused output the marker records.
package output

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/unstoppablemango/tdl/internal/host"
)

// Stale describes one way an output directory disagrees with what a
// backend would write.
type Stale struct {
	Path   string
	Reason string
}

// Digest is the hash the marker records a file's content under.
func Digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Dirs is the output directories one `tdl gen` invocation reads and
// writes, each opened once. The zero value is ready to use.
type Dirs struct {
	dirs map[string]*Dir
}

// Open returns the directory at dir, opening it and reading its marker the
// first time it is asked for.
func (ds *Dirs) Open(dir string) (*Dir, error) {
	dir = filepath.Clean(dir)
	if d, ok := ds.dirs[dir]; ok {
		return d, nil
	}
	d := &Dir{dir: dir}
	root, err := os.OpenRoot(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("opening %s: %w", dir, err)
	default:
		d.root = root
	}
	if err := d.readMarker(); err != nil {
		d.close()
		return nil, err
	}
	if ds.dirs == nil {
		ds.dirs = map[string]*Dir{}
	}
	ds.dirs[dir] = d
	return d, nil
}

// Close closes every directory opened.
func (ds *Dirs) Close() {
	for _, d := range ds.dirs {
		d.close()
	}
	ds.dirs = nil
}

// Dir is one output directory, opened as an [os.Root] so that nothing tdl
// reads, writes, or removes under it leaves it, through a symlink or
// otherwise. A directory that is itself a symlink opens at its target.
type Dir struct {
	dir  string
	root *os.Root // nil while dir does not exist

	owned   map[string]bool  // the files the marker lists, slash-separated
	reuse   map[string]Reuse // by target
	cleaned bool             // whether a commit emptied it in this invocation
	writes  int              // how many times the marker was written

	// expected holds every path [Dir.Stale] was asked about; nil until it
	// is first asked.
	expected map[string]bool
}

func (d *Dir) close() {
	if d.root != nil {
		d.root.Close()
	}
}

// path joins a slash-separated path to the directory.
func (d *Dir) path(rel string) string {
	return filepath.Join(d.dir, filepath.FromSlash(rel))
}

// Join joins path, slash-separated and relative to the directory out, to
// out, refusing an empty or rooted path and one leaving out by "..".
func Join(out, path string) (string, error) {
	rel, err := lexical(path, "write")
	if err != nil {
		return "", err
	}
	return filepath.Join(out, rel), nil
}

func lexical(path, verb string) (string, error) {
	switch {
	case path == "":
		return "", errors.New("the backend returned a file with no path")
	// A leading backslash is refused on every OS rather than read as a
	// name on Unix and a root on Windows.
	case host.Rooted(path) || strings.HasPrefix(path, `\`):
		return "", fmt.Errorf("%s: a backend may not write an absolute path", path)
	}
	rel := filepath.Clean(filepath.FromSlash(path))
	if !filepath.IsLocal(rel) {
		return "", outside(path, verb)
	}
	return rel, nil
}

func outside(path, verb string) error {
	return fmt.Errorf("%s: tdl will not %s a file outside the output directory", path, verb)
}

// local is [Join]'s check for a path under the directory, also refusing
// one that leaves it through a symlink, returning the path for the root;
// verb says what tdl would have done.
func (d *Dir) local(path, verb string) (string, error) {
	rel, err := lexical(path, verb)
	if err == nil && d.root != nil && escapes(d.root, rel) {
		err = outside(path, verb)
	}
	return rel, err
}

// escapes reports whether rel passes through a symlink that resolves outside
// root. The root refuses such a path itself; asking first gives a clear
// error, and lets a write refuse before it writes anything.
func escapes(root *os.Root, rel string) bool {
	prefix := ""
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		prefix = filepath.Join(prefix, part)
		info, err := root.Lstat(prefix)
		if err != nil {
			// Nothing further exists, or the operation itself reports why.
			return false
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			continue
		}
		if _, err := root.Stat(prefix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

// Read reads the file at a slash-separated path under the directory.
func (d *Dir) Read(path string) ([]byte, error) {
	rel, err := d.local(path, "read")
	if err != nil {
		return nil, err
	}
	return d.read(rel, path)
}

func (d *Dir) read(rel, path string) ([]byte, error) {
	if d.root == nil {
		return nil, &fs.PathError{Op: "open", Path: d.path(path), Err: fs.ErrNotExist}
	}
	return d.root.ReadFile(rel)
}

// Stale compares want, each slash-separated path's [Digest], with what is
// on disk, and records the paths as expected, for [Dirs.Orphans].
func (d *Dir) Stale(want map[string]string) ([]Stale, error) {
	if d.expected == nil {
		d.expected = map[string]bool{}
	}
	var stale []Stale
	for _, path := range slices.Sorted(maps.Keys(want)) {
		rel, err := d.local(path, "read")
		if err != nil {
			return nil, err
		}
		d.expected[filepath.ToSlash(rel)] = true
		switch content, err := d.read(rel, path); {
		case errors.Is(err, fs.ErrNotExist):
			stale = append(stale, Stale{Path: d.path(path), Reason: "missing"})
		case err != nil:
			return nil, fmt.Errorf("reading %s: %w", d.path(path), err)
		case Digest(content) != want[path]:
			stale = append(stale, Stale{Path: d.path(path), Reason: "differs"})
		}
	}
	return stale, nil
}

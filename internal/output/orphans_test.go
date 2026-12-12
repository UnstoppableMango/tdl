package output_test

import (
	"path/filepath"
	"testing"

	"github.com/unstoppablemango/tdl/internal/output"
	"github.com/unstoppablemango/tdl/plugin"
)

// A file tdl wrote that nothing would write any more is an orphan. A file
// the marker does not list was never tdl's, and a directory never compared
// has none.
func TestOrphans(t *testing.T) {
	out, other := t.TempDir(), t.TempDir()
	write(t, out, &plugin.File{Path: "gone.txt"}, &plugin.File{Path: "here.txt"})
	write(t, other, &plugin.File{Path: "dep.txt"})
	handwrite(t, filepath.Join(out, "theirs.txt"))

	dirs, d := openDirs(t, out)
	if _, err := d.Stale(map[string]string{"here.txt": output.Digest(nil)}); err != nil {
		t.Fatal(err)
	}
	if _, err := dirs.Open(other); err != nil {
		t.Fatal(err)
	}
	orphans, err := dirs.Orphans()
	if err != nil || len(orphans) != 1 || orphans[0].Path != filepath.Join(out, "gone.txt") {
		t.Errorf("orphans = %+v, %v; want only gone.txt", orphans, err)
	}
}

func TestOrphansRefusesASymlinkLeavingTheTree(t *testing.T) {
	out, outside := escapingLink(t)
	handwrite(t, filepath.Join(outside, "x.txt"))
	marker(t, out, "link/x.txt\n")
	dirs, d := openDirs(t, out)
	if _, err := d.Stale(nil); err != nil {
		t.Fatal(err)
	}
	_, err := dirs.Orphans()
	assertLeaves(t, err, "link/x.txt")
}

// openDirs opens out through a fresh invocation's directories.
func openDirs(t *testing.T, out string) (*output.Dirs, *output.Dir) {
	t.Helper()
	dirs := &output.Dirs{}
	t.Cleanup(dirs.Close)
	d, err := dirs.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	return dirs, d
}

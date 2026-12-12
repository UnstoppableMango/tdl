package output

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/unstoppablemango/tdl/plugin"
)

// MarkerName is the file tdl drops in a directory it writes to, listing
// the files it wrote there. A file it does not list is someone else's, and
// tdl neither overwrites nor removes it.
const MarkerName = ".tdl-output"

const markerHeader = "# Written by `tdl gen`, which owns the files listed below.\n" +
	"# `tdl gen --clean` removes them; anything else here is left alone.\n"

// legacyMarker is the content of a marker that claimed its whole directory
// rather than listing files, so every file present is read as listed.
const legacyMarker = "This directory is written by `tdl gen`.\n" +
	"`tdl gen --clean` will delete its contents.\n"

// reusePrefix starts a marker line recording a target's reused output. A
// nondeterministic backend may answer one request with different files
// each time, so tdl reuses what it wrote while the request is unchanged
// (docs/adr/0002-host-reuses-nondeterministic-output.md):
//
//	#@ yolo request <sha256>
//	#@ yolo file <sha256> lib/order.ex
//	#@ yolo diagnostics <base64 of a Response holding only diagnostics>
//
// A request line may end in a file count, which is ignored.
const reusePrefix = "#@ "

// Reuse is what the marker records about one nondeterministic target's
// last generation: the hash of the request, each file it wrote, by
// slash-separated path, with its [Digest], and the diagnostics it
// reported, which a run reusing the files reports again.
type Reuse struct {
	Target      string
	Request     string
	Files       map[string]string
	Diagnostics []*plugin.Diagnostic
}

// Reused returns what the marker records about target, and whether it
// records anything.
func (d *Dir) Reused(target string) (Reuse, bool) {
	r, ok := d.reuse[target]
	return r, ok
}

// readMarker reads the files the marker lists and the reused output it
// records. A directory with no marker owns nothing.
func (d *Dir) readMarker() error {
	d.owned, d.reuse = map[string]bool{}, map[string]Reuse{}
	if d.root == nil {
		return nil
	}
	content, err := d.root.ReadFile(MarkerName)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("reading %s: %w", d.path(MarkerName), err)
	case string(content) == legacyMarker:
		return d.readLegacy()
	}

	for line := range strings.Lines(string(content)) {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, reusePrefix); ok {
			d.readReuse(rest)
		} else if line != "" && !strings.HasPrefix(line, "#") {
			d.owned[line] = true
		}
	}
	return nil
}

// readLegacy lists every file under the directory but the marker and its
// temporary copy.
func (d *Dir) readLegacy() error {
	err := fs.WalkDir(d.root.FS(), ".", func(path string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && !strings.HasPrefix(path, MarkerName) {
			d.owned[path] = true
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("walking %s: %w", d.dir, err)
	}
	return nil
}

func (d *Dir) readReuse(line string) {
	target, rest, _ := strings.Cut(line, " ")
	kind, rest, _ := strings.Cut(rest, " ")
	r := d.reuse[target]
	r.Target = target
	switch kind {
	case "request":
		r.Request, _, _ = strings.Cut(rest, " ")
	case "file":
		sum, path, _ := strings.Cut(rest, " ")
		if r.Files == nil {
			r.Files = map[string]string{}
		}
		r.Files[path] = sum
	case "diagnostics":
		var resp plugin.Response
		if b, err := base64.StdEncoding.DecodeString(rest); err == nil && proto.Unmarshal(b, &resp) == nil {
			r.Diagnostics = resp.GetDiagnostics()
		}
	default:
		return
	}
	d.reuse[target] = r
}

package output

import (
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/unstoppablemango/tdl/plugin"
	"google.golang.org/protobuf/proto"
)

const markerHeader = "# Written by `tdl gen`, which owns the files listed below.\n" +
	"# `tdl gen --clean` removes them; anything else here is left alone.\n"

// marker is the marker's content: every file listed, then each target's
// reused output.
func (d *Dir) marker() []byte {
	var b strings.Builder
	b.WriteString(markerHeader)
	for _, path := range slices.Sorted(maps.Keys(d.owned)) {
		b.WriteString(path + "\n")
	}
	for _, target := range slices.Sorted(maps.Keys(d.reuse)) {
		r := d.reuse[target]
		if r.Request == "" {
			continue
		}
		fmt.Fprintf(&b, "%s%s request %s\n", reusePrefix, target, r.Request)
		for _, path := range slices.Sorted(maps.Keys(r.Files)) {
			fmt.Fprintf(&b, "%s%s file %s %s\n", reusePrefix, target, r.Files[path], path)
		}
		if len(r.Diagnostics) > 0 {
			if enc, err := (proto.MarshalOptions{Deterministic: true}).Marshal(&plugin.Response{Diagnostics: r.Diagnostics}); err == nil {
				fmt.Fprintf(&b, "%s%s diagnostics %s\n", reusePrefix, target, base64.StdEncoding.EncodeToString(enc))
			}
		}
	}
	return []byte(b.String())
}

// writeMarker replaces the marker in one rename, so a reader never sees
// half of it.
func (d *Dir) writeMarker() error {
	if err := d.create(); err != nil {
		return err
	}
	tmp := MarkerName + ".tmp"
	if err := d.root.WriteFile(tmp, d.marker(), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", d.path(MarkerName), err)
	}
	if err := d.root.Rename(tmp, MarkerName); err != nil {
		return fmt.Errorf("writing %s: %w", d.path(MarkerName), err)
	}
	d.writes++
	return nil
}

// create makes the directory if it does not exist yet.
func (d *Dir) create() error {
	if d.root != nil {
		return nil
	}
	if err := os.MkdirAll(d.dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", d.dir, err)
	}
	root, err := os.OpenRoot(d.dir)
	if err != nil {
		return fmt.Errorf("opening %s: %w", d.dir, err)
	}
	d.root = root
	return nil
}

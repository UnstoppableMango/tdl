package output

import (
	"maps"
	"slices"
)

// Orphans lists, in each directory [Dir.Stale] was asked about, the files
// its marker lists that are still there and that [Dir.Stale] was not asked
// about. A file the marker does not list is not tdl's.
func (ds *Dirs) Orphans() ([]Stale, error) {
	var stale []Stale
	for _, dir := range slices.Sorted(maps.Keys(ds.dirs)) {
		d := ds.dirs[dir]
		if d.expected == nil {
			continue
		}
		for _, rel := range slices.Sorted(maps.Keys(d.owned)) {
			if d.expected[rel] {
				continue
			}
			local, err := d.local(rel, "read")
			if err != nil {
				return nil, err
			}
			if d.root != nil {
				if _, err := d.root.Stat(local); err == nil {
					stale = append(stale, Stale{Path: d.path(rel), Reason: "no longer generated"})
				}
			}
		}
	}
	return stale, nil
}

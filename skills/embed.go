// Package skills embeds the skill library, so tdl installs the skills
// matching its own release.
package skills

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

//go:embed tdl-*
var files embed.FS

// FS holds each skill's folder at its root.
var FS fs.FS = files

// Skill is one skill's frontmatter.
type Skill struct{ Name, Description string }

// List reads every skill's frontmatter, in name order.
func List() ([]Skill, error) {
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		return nil, err
	}
	var out []Skill
	for _, e := range entries {
		data, err := fs.ReadFile(FS, path.Join(e.Name(), "SKILL.md"))
		if err != nil {
			return nil, err
		}
		fields, err := Frontmatter(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out = append(out, Skill{e.Name(), fields["description"]})
	}
	return out, nil
}

// Frontmatter reads the key: value lines between the --- lines opening a
// SKILL.md.
func Frontmatter(data []byte) (map[string]string, error) {
	head, ok := strings.CutPrefix(string(data), "---\n")
	if !ok {
		return nil, errors.New("SKILL.md does not open with frontmatter")
	}
	head, _, ok = strings.Cut(head, "\n---\n")
	if !ok {
		return nil, errors.New("frontmatter is not closed")
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(head, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("frontmatter line %q is not a key and a value", line)
		}
		fields[k] = strings.TrimSpace(v)
	}
	return fields, nil
}

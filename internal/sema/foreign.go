package sema

import (
	"fmt"
	"path"
	"strings"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/internal/unlower"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

// Reader reads a foreign file, one in a target language, into a model, as
// `tdl import` would. Lowering sends a foreign import through it, so
// lowering itself runs no backend.
type Reader interface {
	// Read returns the model target's reverse backend reads from file,
	// and the diagnostics it reported that the user does not allow.
	Read(target string, file *plugin.File) (*ir.Model, []*plugin.Diagnostic, error)
}

// WithReader supplies the [Reader] for foreign imports. Without one, a
// foreign import is a diagnostic.
func WithReader(r Reader) Option {
	return func(c *config) { c.reader = r }
}

var foreignTargets = map[string]string{
	".go":    "go",
	".proto": "protobuf",
}

// parseImport turns an imported file into the parse tree lowering binds:
// a .tdl or extensionless file parsed, or a foreign file read and
// unlowered. It reports false once it has reported why it failed.
func (l *lowerer) parseImport(imp *ast.ImportDecl, name, src string) (*ast.File, bool) {
	ext := path.Ext(name)
	if ext == ".tdl" || ext == "" {
		dep, err := parser.Parse(name, strings.NewReader(src))
		if err != nil {
			l.diags.add(imp, "import %q does not parse: %v", imp.Path, err)
			return nil, false
		}
		return dep, true
	}

	target, ok := foreignTargets[ext]
	switch {
	case !ok:
		l.diags.add(imp, "no backend reads %s files: %q", ext, imp.Path)
		return nil, false
	case l.cfg.reader == nil:
		l.diags.add(imp, "foreign imports need a reader: %q", imp.Path)
		return nil, false
	}

	m, diags, err := l.cfg.reader.Read(target, &plugin.File{Path: name, Content: []byte(src)})
	for _, d := range diags {
		msg := d.GetMessage()
		if d.GetCode() != "" {
			msg += " (" + d.GetCode() + ")"
		}
		l.diags.add(imp, "%s reading %q: %s: %s", target, imp.Path, at(d.GetPosition(), name), msg)
	}
	if err != nil {
		l.diags.add(imp, "%s cannot read %q: %v", target, imp.Path, err)
		return nil, false
	}
	if m == nil {
		if len(diags) == 0 {
			l.diags.add(imp, "%s read no model from %q", target, imp.Path)
		}
		return nil, false
	}

	// A reader stands a declaration of another file in with a `foreign`
	// directive for its target.
	for _, decl := range m.GetDecls() {
		for _, d := range decl.GetDirectives() {
			if d.GetName() == "foreign" && d.GetTarget() == target {
				l.diags.add(imp, "%q takes %s from another file, and foreign imports do not follow its imports", imp.Path, strings.TrimPrefix(decl.GetMeta().GetName(), m.GetPackage()+"."))
			}
		}
	}
	return unlower.File(m), true
}

// at spells where a reader found a problem, falling back to the file.
func at(p *ir.Position, name string) string {
	switch {
	case p.GetLine() == 0 && p.GetFilename() == "":
		return name
	case p.GetLine() == 0:
		return p.GetFilename()
	}
	return fmt.Sprintf("%s:%d:%d", p.GetFilename(), p.GetLine(), p.GetColumn())
}

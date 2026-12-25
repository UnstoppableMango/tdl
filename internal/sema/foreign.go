package sema

import (
	"fmt"
	"path"
	"slices"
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

	// Follow resolves a `foreign` directive the reader wrote on a stand-in
	// for another file's declaration in the file at from, through the
	// target's tooling. It returns the file's path as an import in
	// from spells it, and the declaration's name there; an empty path
	// when it does not follow the directive.
	Follow(target, from string, d *ir.Directive) (path, name string, err error)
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

	if dep, ok := l.cfg.foreign[name]; ok {
		return dep, dep != nil
	}
	dep := l.readForeign(imp, target, name, src)
	l.cfg.foreign[name] = dep
	return dep, dep != nil
}

// readForeign reads a foreign file through the reader, nil once it has
// reported why it could not.
func (l *lowerer) readForeign(imp *ast.ImportDecl, target, name, src string) *ast.File {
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
		return nil
	}
	if m == nil {
		if len(diags) == 0 {
			l.diags.add(imp, "%s read no model from %q", target, imp.Path)
		}
		return nil
	}

	// A reader stands a declaration of another file in with a `foreign`
	// directive for its target. Each one the reader follows to its file
	// becomes an alias to it there, imported as its own package.
	dep := unlower.File(m)
	dep.Filename = name // what the imports follow adds resolve from
	for _, decl := range m.GetDecls() {
		for _, d := range decl.GetDirectives() {
			if d.GetName() != "foreign" || d.GetTarget() != target {
				continue
			}
			stand := strings.TrimPrefix(decl.GetMeta().GetName(), m.GetPackage()+".")
			to, typ, err := l.cfg.reader.Follow(target, name, d)
			switch {
			case err != nil:
				l.diags.add(imp, "%s cannot follow %s from %q: %v", target, stand, imp.Path, err)
			case to == "":
				l.diags.add(imp, "%q takes %s from another file, which %s does not follow", imp.Path, stand, target)
			case !follow(dep, imp, target, stand, to, typ):
				l.diags.add(imp, "%q stands %s in with no struct to replace", imp.Path, stand)
			}
		}
	}
	return dep
}

// follow replaces the stand-in struct stand in dep with an alias to typ in
// the file at path, which dep imports at imp's position so what reading it
// reports lands there. It reports false when dep holds no such struct.
func follow(dep *ast.File, imp *ast.ImportDecl, target, stand, path, typ string) bool {
	alias := ""
	for _, i := range dep.Imports {
		if i.Path == path {
			alias = i.Alias
		}
	}
	if alias == "" {
		// An unlowered model imports nothing, so no other alias is taken.
		alias = fmt.Sprintf("follow%d", len(dep.Imports))
		dep.Imports = append(dep.Imports, &ast.ImportDecl{P: imp.P, E: imp.E, Path: path, Alias: alias})
	}
	replaced := false
	for i, decl := range dep.Decls {
		switch decl := decl.(type) {
		case *ast.StructDecl:
			if decl.N == stand {
				dep.Decls[i] = &ast.AliasDecl{DeclHead: decl.DeclHead, Target: &ast.TypeRef{P: decl.P, Qualifier: alias, N: typ}}
				replaced = true
			}
		case *ast.TargetDecl:
			if decl.N == target {
				decl.Entries = slices.DeleteFunc(decl.Entries, func(e *ast.TargetEntry) bool {
					return e.Path == stand && e.Directive != nil && e.Directive.N == "foreign"
				})
			}
		}
	}
	return replaced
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

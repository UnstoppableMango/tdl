package sema

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/ir"
)

// loadImports walks the import graph from file, recording each import in
// the model and reporting cycles. A dependency is parsed but not lowered.
func (l *lowerer) loadImports(file *ast.File) {
	if len(file.Imports) == 0 {
		return
	}
	if l.loader == nil {
		for _, imp := range file.Imports {
			l.diags.add(imp, "imports need a loader: %q", imp.Path)
		}
		return
	}

	// Imports resolve to slash-separated names, so the root is spelled the
	// same way when a cycle comes back to it.
	root := filepath.ToSlash(file.Filename)
	l.walkImports(file, file.Filename, map[string]bool{root: true}, []string{root}, true)
}

// walkImports records file's imports and recurses. Only `root` imports are
// listed in the model; a dependency's are walked for cycle detection.
func (l *lowerer) walkImports(file *ast.File, from string, onPath map[string]bool, chain []string, root bool) {
	for _, imp := range file.Imports {
		name, src, err := l.loader.Load(from, imp.Path)
		if err != nil {
			l.diags.add(imp, "cannot read import %q: %v", imp.Path, err)
			l.bindUnresolved(imp, root)
			continue
		}

		if onPath[name] {
			l.diags.add(imp, "import cycle: %s", strings.Join(append(chain, name), " -> "))
			l.bindUnresolved(imp, root)
			continue
		}

		dep, ok := l.parseImport(imp, name, src)
		if !ok {
			l.bindUnresolved(imp, root)
			continue
		}

		pkg := ""
		if dep.Package != nil {
			pkg = dep.Package.Path
		}

		if root {
			l.model.Imports = append(l.model.Imports, &ir.Import{
				Path:       imp.Path,
				Alias:      imp.Alias,
				Package:    pkg,
				Position:   position(imp),
				Directives: l.depDirectives(dep, pkg),
			})
			l.depDeclDirectives(dep, pkg)
			l.bindImport(imp, pkg, dep)
			if _, ok := l.depFiles[pkg]; !ok {
				l.depFiles[pkg] = dep
			}
		}

		onPath[name] = true
		l.walkImports(dep, name, onPath, append(chain, name), false)
		delete(onPath, name)
	}
}

// depDirectives collects the block-scope directives of a dependency's
// target blocks for its package: the bare directives at a block's top
// level.
func (l *lowerer) depDirectives(dep *ast.File, pkg string) []*ir.Directive {
	var out []*ir.Directive
	for _, decl := range dep.Decls {
		block, ok := decl.(*ast.TargetDecl)
		if !ok || block.For != pkg {
			continue
		}
		for _, entry := range block.Entries {
			if entry.Entries == nil && entry.Path == "" {
				out = append(out, l.directive(block.N, entry.Directive))
			}
		}
	}
	return out
}

// depDeclDirectives records the declaration-level directives of a
// dependency's target blocks for its package, by the extern key of the
// declaration they name: `Decl => d(...)` and the bare directives of a
// `Decl { ... }` block. A path reaching a member is left out, since an
// extern is referred to only as a whole.
func (l *lowerer) depDeclDirectives(dep *ast.File, pkg string) {
	found := map[string][]*ir.Directive{}
	for _, decl := range dep.Decls {
		block, ok := decl.(*ast.TargetDecl)
		if !ok || block.For != pkg {
			continue
		}
		for _, entry := range block.Entries {
			if entry.Path == "" || strings.Contains(entry.Path, ".") {
				continue
			}
			key := pkg + "." + entry.Path
			if entry.Entries == nil {
				found[key] = append(found[key], l.directive(block.N, entry.Directive))
				continue
			}
			for _, sub := range entry.Entries {
				if sub.Entries == nil && sub.Path == "" {
					found[key] = append(found[key], l.directive(block.N, sub.Directive))
				}
			}
		}
	}

	// A dependency imported twice, as an alias and as `_`, is recorded once.
	for key, ds := range found {
		if _, ok := l.depDecls[key]; !ok {
			l.depDecls[key] = ds
		}
	}
}

// aliasImport is what an import alias names: the dependency's package and
// its declarations by name, read from its parse tree.
type aliasImport struct {
	pkg   string
	path  string              // the import path as written
	decls map[string]ast.Decl // nil when the dependency could not be read
}

// bindImport binds what an import brings into scope: an alias to a
// package, or for a `_` import, the dependency's exported names.
func (l *lowerer) bindImport(imp *ast.ImportDecl, pkg string, dep *ast.File) {
	if imp.Alias != "_" {
		if prev, ok := l.aliases[imp.Alias]; ok {
			first := prev.pkg
			if first == "" {
				first = prev.path
			}
			l.diags.add(imp, "import alias %s is bound twice, first to %s", imp.Alias, first)
			return
		}
		decls := map[string]ast.Decl{}
		for _, decl := range dep.Decls {
			if name := decl.Name(); namesAType(decl) && decls[name] == nil {
				decls[name] = decl
			}
		}
		l.aliases[imp.Alias] = &aliasImport{pkg: pkg, path: imp.Path, decls: decls}
		return
	}

	for _, decl := range dep.Decls {
		name := decl.Name()
		if !exported(decl) || !namesAType(decl) {
			continue
		}
		// The position is the declaration's, in the dependency.
		if _, ok := l.file.bind(name, binding{
			kind: bindExtern,
			id:   l.extern(pkg, name, decl, imp),
			pos:  decl.Pos(),
		}); !ok {
			l.diags.add(imp, "%s from %q is already declared here", name, imp.Path)
		}
	}
}

// bindUnresolved binds the alias of a root import that was already
// reported, as unreadable, unparsable, or a cycle, so a reference through
// it is not reported again.
func (l *lowerer) bindUnresolved(imp *ast.ImportDecl, root bool) {
	if !root || imp.Alias == "_" {
		return
	}
	if _, ok := l.aliases[imp.Alias]; !ok {
		l.aliases[imp.Alias] = &aliasImport{path: imp.Path}
	}
}

// aliased resolves `alias.name` to the declaration the dependency's parse
// tree holds, reporting an undefined alias, a name the dependency does not
// declare, and one it does not export. It reports false for a reference
// that does not resolve, including one into a dependency that could not be
// read, whose import already reported it.
func (l *lowerer) aliased(alias, name string, at ast.Node) (*aliasImport, ast.Decl, bool) {
	imp, ok := l.aliases[alias]
	if !ok {
		l.diags.add(at, "undefined import alias: %s", alias)
		return nil, nil, false
	}
	if imp.decls == nil {
		return nil, nil, false
	}
	decl, ok := imp.decls[name]
	if !ok {
		l.diags.add(at, "%q declares no %s", imp.path, name)
		return nil, nil, false
	}
	if !exported(decl) {
		l.diags.add(at, "%s.%s is not exported", alias, name)
		return nil, nil, false
	}
	return imp, decl, true
}

// exported reports whether decl is visible outside its package: an
// upper-case name, or any primitive or unit declaration.
func exported(decl ast.Decl) bool {
	switch decl.(type) {
	case *ast.PrimitiveDecl, *ast.UnitDecl:
		return true
	}
	name := decl.Name()
	return name != "" && name[0] >= 'A' && name[0] <= 'Z'
}

// extern returns the ID of a foreign declaration, adding it to the table
// only if it is not already there.
func (l *lowerer) extern(pkg, name string, decl ast.Decl, at ast.Node) *ir.ID {
	key := pkg + "." + name
	if idx, ok := l.externs[key]; ok {
		return &ir.ID{Index: idx, Name: key}
	}

	idx := int32(len(l.model.Externs))
	l.externs[key] = idx
	l.model.Externs = append(l.model.Externs, &ir.Extern{
		Package:  pkg,
		Name:     name,
		Position: position(at),
		Fielded:  fielded(decl),
	})
	return &ir.ID{Index: idx, Name: key}
}

// fielded reports whether a declaration is an enum with a variant carrying
// fields.
func fielded(decl ast.Decl) bool {
	e, ok := decl.(*ast.EnumDecl)
	return ok && slices.ContainsFunc(e.Variants, func(v *ast.Variant) bool { return len(v.Fields) > 0 })
}

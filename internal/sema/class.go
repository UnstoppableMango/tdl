package sema

import (
	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/ir"
)

// classNode lowers a class declaration.
func (l *lowerer) classNode(d *ast.ClassDecl) *ir.Class {
	c := &ir.Class{
		Params:          l.params(d.Params),
		RequiresClasses: l.classRefs(d.Conforms),
		Constraints:     l.classRefs(d.Requires),
	}

	for _, dep := range d.FunDeps {
		c.FunDeps = append(c.FunDeps, &ir.FunDep{
			From:     dep.From,
			To:       dep.To,
			Position: position(dep),
		})
	}

	var fields []*ast.Field
	for _, m := range d.Members {
		switch member := m.(type) {
		case *ast.AssocTypeReq:
			c.AssocTypes = append(c.AssocTypes, &ir.AssocType{
				Meta: metaOf(&member.DeclHead, len(c.AssocTypes)),
				Kind: kind(member.Kind),
			})
		case *ast.Field:
			fields = append(fields, member)
		}
	}
	c.Fields = l.variantFields(fields)
	return c
}

// instance lowers a standalone instance declaration. `instance C for T`
// becomes `instance C<T>`.
func (l *lowerer) instance(d *ast.InstanceDecl, order int) *ir.Instance {
	inst := &ir.Instance{Meta: metaOf(&d.DeclHead, order)}

	s := l.paramScope(nil, d.Params)
	l.inScope(s, func() {
		inst.Params = l.params(d.Params)
		inst.Class = l.classRef(d.Class)
		if d.For != nil {
			inst.Class.Args = append(inst.Class.Args, l.typeRef(d.For))
		}
		inst.Requires = l.classRefs(d.Requires)

		for _, b := range d.Binds {
			inst.Binds = append(inst.Binds, &ir.AssocBind{
				Name:     b.N,
				Type:     l.typeRef(b.Target),
				Position: position(b),
			})
		}
	})
	return inst
}

func (l *lowerer) classRefs(refs []*ast.ClassRef) []*ir.ClassRef {
	var out []*ir.ClassRef
	for _, r := range refs {
		out = append(out, l.classRef(r))
	}
	return out
}

// classRef resolves a class name; a qualified one is an extern.
func (l *lowerer) classRef(r *ast.ClassRef) *ir.ClassRef {
	out := &ir.ClassRef{Position: position(r), Args: l.typeArgs(r.Args)}

	if r.Qualifier != "" {
		l.record(r.P, r.Qualifier+"."+r.N, binding{}, false)

		imp, decl, ok := l.aliased(r.Qualifier, r.N, r)
		if !ok {
			return out
		}
		if _, class := decl.(*ast.ClassDecl); !class {
			l.diags.add(r, "%s.%s is not a class", r.Qualifier, r.N)
			return out
		}
		out.Extern = l.extern(imp.pkg, r.N, decl, r)
		return out
	}

	l.recordLookup(r.P, r.N)

	b, ok := l.scope.lookup(r.N)
	switch {
	case ok && b.kind == bindExtern:
		out.Extern = b.id
	case ok && b.kind == bindDecl:
		out.Class = b.id
	default:
		l.diags.add(r, "undefined class: %s", r.N)
		out.Class = &ir.ID{Index: ir.Unresolved, Name: r.N}
	}
	return out
}

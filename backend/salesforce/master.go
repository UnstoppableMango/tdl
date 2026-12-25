package salesforce

import (
	"fmt"
	"slices"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
)

// candidate is a child's reference to the entity owning it.
type candidate struct {
	parent     *ir.Decl
	ref, owned *ir.Field
}

// masterDetail fills g.masters from each master directive, and then
// g.masters and g.composed from each owned list or set of entities, since
// MasterDetail is Salesforce's composition.
func (g *generator) masterDetail(own []*ir.Decl) {
	masters := g.marked(own)
	byChild := map[*ir.Decl][]candidate{}
	var children []*ir.Decl
	for _, p := range own {
		if !isEntity(p) {
			continue
		}
		for _, f := range p.Fields() {
			c := g.ownedEntity(f)
			if c == nil {
				continue
			}
			g.composed[f] = true
			refs := g.refsTo(c, p)
			if why := g.notDetail(c, p, refs); why != "" {
				g.notComposed(p, f, why)
				continue
			}
			if byChild[c] == nil {
				children = append(children, c)
			}
			byChild[c] = append(byChild[c], candidate{p, refs[0], f})
		}
	}

	// The first two in the child's field order win, as an org allows two.
	for _, c := range children {
		cands := byChild[c]
		slices.SortStableFunc(cands, func(a, b candidate) int {
			return slices.Index(c.Fields(), a.ref) - slices.Index(c.Fields(), b.ref)
		})
		for _, cand := range cands {
			cn := c.GetMeta().GetName()
			if _, ok := g.masters[cand.ref]; !ok {
				switch {
				case len(masters[c]) == 2:
					g.notComposed(cand.parent, cand.owned, cn+" already has two master-detail relationships")
					continue
				case detailOf(masters, cand.parent, c):
					g.notComposed(cand.parent, cand.owned, cn+" is already its master, through master-detail")
					continue
				}
				g.masters[cand.ref] = len(masters[c])
				masters[c] = append(masters[c], cand.parent)
			}
			g.Lose(emit.LossOwned, cand.owned.GetMeta().GetPosition(),
				"%s.%s is owned, which is written as %s.%s's master-detail relationship, and import reads back only that",
				cand.parent.GetMeta().GetName(), cand.owned.GetMeta().GetName(), cn, cand.ref.GetMeta().GetName())
		}
	}
}

// marked fills g.masters from each master directive, warning about one
// that cannot be master-detail, and returns each child's masters.
func (g *generator) marked(own []*ir.Decl) map[*ir.Decl][]*ir.Decl {
	masters := map[*ir.Decl][]*ir.Decl{}
	for _, c := range own {
		if !isEntity(c) {
			continue
		}
		cn := c.GetMeta().GetName()
		for _, f := range c.Fields() {
			if !g.Tagged(f.GetDirectives(), "master") {
				continue
			}
			pos, what := f.GetMeta().GetPosition(), cn+"."+f.GetMeta().GetName()
			ref, _, err := g.unwrap(f)
			if err != nil || ref.Form != emit.Named || !isEntity(ref.Decl) {
				g.Warn(emit.Unsupported(pos, "master marks a reference to an entity, and %s is not one", what))
				continue
			}
			why := g.notDetail(c, ref.Decl, []*ir.Field{f})
			switch {
			case why != "":
			case len(masters[c]) == 2:
				why = cn + " already has two master-detail relationships"
			case detailOf(masters, ref.Decl, c):
				why = cn + " is already its master, through master-detail"
			}
			if why != "" {
				g.Warn(emit.Unsupported(pos, "%s is marked master, and is written as a lookup, since %s", what, why))
				continue
			}
			g.masters[f] = len(masters[c])
			masters[c] = append(masters[c], ref.Decl)
		}
	}
	return masters
}

// notDetail says why child cannot be parent's detail through refs, its
// references to parent, or returns "".
func (g *generator) notDetail(child, parent *ir.Decl, refs []*ir.Field) string {
	cn, pn := child.GetMeta().GetName(), parent.GetMeta().GetName()
	switch {
	case child == parent:
		return cn + " cannot be its own master"
	case g.Tagged(child.GetDirectives(), "standard"):
		return cn + " is a standard object, which is never the detail side"
	case len(refs) == 0:
		return cn + " holds no reference to " + pn
	case len(refs) > 1:
		return fmt.Sprintf("%s holds %d references to %s", cn, len(refs), pn)
	}
	if _, required, _ := g.unwrap(refs[0]); !required {
		return cn + "." + refs[0].GetMeta().GetName() + " is optional"
	}
	return ""
}

// detailOf reports whether d is, through master-detail, a detail of m.
func detailOf(masters map[*ir.Decl][]*ir.Decl, d, m *ir.Decl) bool {
	for _, p := range masters[d] {
		if p == m || detailOf(masters, p, m) {
			return true
		}
	}
	return false
}

func (g *generator) notComposed(parent *ir.Decl, f *ir.Field, why string) {
	g.Lossy(emit.LossOwned, f.GetMeta().GetPosition(),
		"%s.%s is owned, and is not written as master-detail, since %s", parent.GetMeta().GetName(), f.GetMeta().GetName(), why)
}

// ownedEntity returns the entity an owned list or set holds, or nil.
func (g *generator) ownedEntity(f *ir.Field) *ir.Decl {
	if !f.GetOwned() {
		return nil
	}
	ref, _, err := g.unwrap(f)
	if err != nil || (ref.Form != emit.List && ref.Form != emit.Set) {
		return nil
	}
	if ref, err = g.Expand(ref.Elem); err != nil || ref.Form != emit.Named || !isEntity(ref.Decl) {
		return nil
	}
	return ref.Decl
}

// refsTo returns child's fields referring to parent.
func (g *generator) refsTo(child, parent *ir.Decl) []*ir.Field {
	var refs []*ir.Field
	for _, f := range child.Fields() {
		if ref, _, err := g.unwrap(f); err == nil && ref.Form == emit.Named && ref.Decl == parent {
			refs = append(refs, f)
		}
	}
	return refs
}

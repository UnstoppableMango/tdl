package salesforce

import (
	"fmt"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/ir"
)

// candidate is a child's reference to the entity owning it.
type candidate struct {
	parent     *ir.Decl
	ref, owned *ir.Field
}

// masterDetail fills g.masters and g.composed from each owned list or set
// of entities, since MasterDetail is Salesforce's composition.
func (g *generator) masterDetail(own []*ir.Decl) {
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

	for _, c := range children {
		for n, cand := range byChild[c] {
			g.masters[cand.ref] = n
			g.Lose(emit.LossOwned, cand.owned.GetMeta().GetPosition(),
				"%s.%s is owned, which is written as %s.%s's master-detail relationship, and import reads back only that",
				cand.parent.GetMeta().GetName(), cand.owned.GetMeta().GetName(), c.GetMeta().GetName(), cand.ref.GetMeta().GetName())
		}
	}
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

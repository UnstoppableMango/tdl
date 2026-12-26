package analysis

import (
	"slices"
	"strconv"
	"strings"

	"github.com/unstoppablemango/tdl/ir"
)

// Dimensions spells a unit's base dimensions as [plugin.TypeView]'s
// dimensions documents, so every backend naming a dimension agrees.
func Dimensions(m *ir.Model, u *ir.Unit) string {
	dims := slices.SortedFunc(slices.Values(u.GetDims()), func(a, b *ir.Dimension) int {
		return strings.Compare(m.Decl(a.GetBase()).GetMeta().GetName(), m.Decl(b.GetBase()).GetMeta().GetName())
	})
	terms := make([]string, len(dims))
	for i, d := range dims {
		terms[i] = m.Decl(d.GetBase()).GetMeta().GetName()
		if e := d.GetExponent(); e != 1 {
			terms[i] += "^" + strconv.Itoa(int(e))
		}
	}
	if len(terms) == 0 {
		return "1"
	}
	return strings.Join(terms, "*")
}

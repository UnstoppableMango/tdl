package analysis_test

import (
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/sema"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
)

func TestDimensions(t *testing.T) {
	file, err := parser.Parse("tdl", strings.NewReader(`package shop

unit kg
unit m
unit s
unit N = kg*m/s^2

type Readings {
  force: float64<N>
  spelled: float64<kg*m/s^2>
  length: float64<m>
  area: float64<m^2>
  ratio: float64<m/m>
}
`))
	if err != nil {
		t.Fatal(err)
	}
	m, diags := sema.Lower(file)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	a := analysis.Analyze(m, "zod")
	d, _, _ := m.FindDecl("Readings")
	want := map[string]string{"force": "kg*m*s^-2", "spelled": "kg*m*s^-2", "length": "m", "area": "m^2", "ratio": "1"}
	for _, f := range d.Fields() {
		unit := m.GetTypes()[f.GetType().GetIndex()].GetArgs()[0]
		v := a.GetTypes()[unit.GetIndex()]
		if v.GetForm() != plugin.Form_FORM_UNIT || v.GetDimensions() != want[f.GetMeta().GetName()] {
			t.Errorf("%s: %v %q, want a unit spelled %q", f.GetMeta().GetName(), v.GetForm(), v.GetDimensions(), want[f.GetMeta().GetName()])
		}
	}
}

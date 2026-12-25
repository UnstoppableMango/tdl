// Package salesforce generates Salesforce DX source, one file per
// component, from a resolved model: a custom object for each entity, and an
// Apex class or enum for each value, mixin, and enum.
package salesforce

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/internal/unlower"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// Name names this backend in a target block and as tdl-gen-salesforce.
const Name = "salesforce"

const defaultAPIVersion = "66.0"

// Backend implements [plugin.Backend].
type Backend struct{}

func (Backend) Describe() plugin.Description {
	str := []ir.LiteralKind{ir.LiteralKind_LITERAL_KIND_STRING}
	num := []ir.LiteralKind{ir.LiteralKind_LITERAL_KIND_INT}
	return plugin.Description{
		Name:    Name,
		Version: "0.1.0",
		// Each request stands alone.
		Reuse: true,
		Directives: []*plugin.DirectiveSpec{
			// The API name of an object, field, or Apex type, before any
			// __c suffix.
			{Name: "name", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.OnMembers()},
			// The label an object or a field shows in the org.
			{Name: "label", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnDecl, plugin.OnField)},
			// An object's plural label.
			{Name: "plural", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnDecl)},
			// The required string field that is an entity's Text name
			// field, in place of an auto number.
			{Name: "nameField", MinArgs: 1, MaxArgs: 1, ArgKinds: []ir.LiteralKind{ir.LiteralKind_LITERAL_KIND_NAME}, Placements: plugin.On(plugin.OnDecl)},
			// The display format of an entity's auto-number name field.
			{Name: "autoNumber", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnDecl)},
			// On a required reference to an entity: MasterDetail in place
			// of Lookup.
			{Name: "master", Placements: plugin.On(plugin.OnField)},
			// The field identifying an entity, made a unique external ID.
			// It matches the go target's, so a composite key is accepted
			// and warned about.
			{Name: "key", MinArgs: 1, MaxArgs: -1, Placements: plugin.On(plugin.OnDecl)},
			// The length of a Text field.
			{Name: "length", MinArgs: 1, MaxArgs: 1, ArgKinds: num, Placements: plugin.On(plugin.OnField)},
			// The decimal places of a Number field holding a decimal.
			{Name: "scale", MinArgs: 1, MaxArgs: 1, ArgKinds: num, Placements: plugin.On(plugin.OnField)},
			// The digits a Number field holds, scale included.
			{Name: "precision", MinArgs: 1, MaxArgs: 1, ArgKinds: num, Placements: plugin.On(plugin.OnField)},
			// The field type a string or a decimal field is stored as, in
			// place of Text or Number.
			{Name: "fieldType", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnField), Values: slices.Sorted(maps.Keys(fieldTypes))},
			// On an entity: the standard object it stands for, which gets
			// the entity's fields as custom fields and no object file. On
			// an entity's field: the standard field it stands for, which is
			// not written.
			{Name: "standard", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnDecl, plugin.OnField)},
			// On a value or a mixin: its class is an invocable action's
			// input or output, each member an @InvocableVariable.
			{Name: "invocable", Placements: plugin.On(plugin.OnDecl)},
			// On the target block: prepended to every Apex type's name,
			// since an org has one class namespace.
			{Name: "prefix", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnBlock)},
			// On the target block: the API version each Apex class declares.
			{Name: "apiVersion", MinArgs: 1, MaxArgs: 1, ArgKinds: str, Placements: plugin.On(plugin.OnBlock)},
			// On the target block: write what generating loses, for import.
			{Name: "annotate", Placements: plugin.On(plugin.OnBlock)},
			// On the target block: also report what import would not read
			// back.
			{Name: "readback", Placements: plugin.On(plugin.OnBlock)},
		},
		Reverse: true,
		// Import reads objects, their fields, and Apex classes, and is
		// handed every other component too, so a directory's unread folders
		// warn as named files do.
		ImportPatterns: []string{"*-meta.xml", "*.cls", "*.trigger", "tdl.resource"},
	}
}

// Import reads custom objects and their fields into entities, each
// picklist's values into an enum, and each Apex class into a value or an
// enum.
func (Backend) Import(_ context.Context, req *plugin.ImportRequest) (*plugin.ImportResponse, error) {
	return readObjects(req.GetFiles(), req.GetReadback())
}

type generator struct {
	*emit.Session

	prefix     string
	apiVersion string

	// objects and classes map each declared name, lower-cased since
	// Salesforce ignores case, to the declaration declaring it.
	objects map[string]string
	classes map[string]string

	// masters maps each MasterDetail field to its relationship order, and
	// composed holds each owned collection a master-detail field or a
	// lossy.owned warning stands for.
	masters  map[*ir.Field]int
	composed map[*ir.Field]bool
}

// Generate returns the objects and Apex classes the model's declarations
// become.
func (Backend) Generate(_ context.Context, req *plugin.Request) (*plugin.Response, error) {
	g := &generator{
		Session:    emit.NewSession(req, "Salesforce"),
		apiVersion: defaultAPIVersion,
		objects:    map[string]string{},
		classes:    map[string]string{},
		masters:    map[*ir.Field]int{},
		composed:   map[*ir.Field]bool{},
	}
	if d, ok := g.Block("prefix"); ok {
		g.prefix = d.GetArgs()[0].GetText()
	}
	if d, ok := g.Block("apiVersion"); ok {
		g.apiVersion = d.GetArgs()[0].GetText()
	}
	g.Annotate, g.Readback = g.Bare("annotate"), g.Bare("readback")

	own := g.Own()
	g.masterDetail(own)
	out := map[*ir.Decl][]*plugin.File{}
	skipped := map[*ir.Decl]bool{}
	for _, d := range own {
		files, err := g.decl(d)
		if err != nil {
			g.Warn(err)
			skipped[d] = true
			continue
		}
		out[d] = files
	}
	g.Cascade(own, skipped)

	var files []*plugin.File
	for _, d := range own {
		if !skipped[d] {
			files = append(files, out[d]...)
		} else {
			delete(out, d)
		}
	}
	if g.Annotate {
		files = g.annotate(own, out, files)
	}
	return g.Response(files), nil
}

// decl renders one declaration into its files, if any.
func (g *generator) decl(d *ir.Decl) ([]*plugin.File, error) {
	if ok, err := g.DeclaresLossy(d, func(*ir.ID) {}); !ok {
		return nil, err
	}

	if !isEntity(d) {
		g.strayStandard(d)
	}
	if g.Tagged(d.GetDirectives(), "invocable") && !g.invocable(d) {
		g.Warn(emit.Unsupported(d.GetMeta().GetPosition(), "invocable marks a value or a mixin, and %s is neither", d.GetMeta().GetName()))
	}

	var files []*plugin.File
	var err error
	switch e := d.GetEnumeration(); {
	case d.GetNewtype() != nil:
		// A newtype is expanded where used. Resolving it here lets an
		// unsupported one be skipped and cascade.
		var ref *emit.Ref
		if ref, err = g.Resolve(d.GetNewtype().GetBase()); err == nil {
			_, err = g.Expand(ref)
		}
	case isEntity(d):
		files, err = g.object(d)
	case d.GetStructure() != nil:
		files, err = g.class(d)
	case emit.Fielded(e):
		files, err = g.sum(d)
	default:
		files, err = g.enum(d)
	}
	if err != nil {
		return nil, err
	}
	g.WarnConstraints(d)
	g.losses(d)
	return files, nil
}

// losses warns about what a declaration's files lose besides its members'
// types: a newtype, a mixin's kind, conformances, and includes.
func (g *generator) losses(d *ir.Decl) {
	name, pos := d.GetMeta().GetName(), d.GetMeta().GetPosition()
	if d.GetNewtype() != nil {
		g.Lossy(emit.LossNewtype, pos, "newtype %s is expanded where used", name)
	}
	if d.GetStructure().GetKind() == ir.StructKind_STRUCT_KIND_MIXIN {
		g.LoseKind(d)
	}
	g.LoseConforms(d, "Salesforce")
	g.LoseIncludes(name, d.Fields(), unlower.Includes(g.Model, d.Fields()), "fields")
}

// apiName matches a Salesforce API name: a letter, then letters, digits,
// and single underscores, not ending in one.
var apiName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(_[A-Za-z0-9]+)*$`)

// maxName is the longest API name Salesforce accepts, not counting __c.
const maxName = 40

// checkName says why n cannot be an API name, if it cannot.
func checkName(pos *ir.Position, what, n string) error {
	switch {
	case !apiName.MatchString(n):
		return emit.Unsupported(pos, "%s would be named %q in Salesforce, which is not an API name", what, n)
	case len(n) > maxName:
		return emit.Unsupported(pos, "%s would be named %s in Salesforce, which is longer than %d characters", what, n, maxName)
	}
	return nil
}

// claim records that decl declares n, or says what already does.
func claim(names map[string]string, pos *ir.Position, decl, n string) error {
	key := strings.ToLower(n)
	if other, ok := names[key]; ok {
		return emit.Unsupported(pos, "%s would declare %s in Salesforce, and %s already does", decl, n, other)
	}
	names[key] = decl
	return nil
}

// label is a name as the org shows it: capitalized words with spaces.
func label(name string) string {
	words := emit.Words(name)
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// description is a node's documentation and deprecation.
func description(meta *ir.Meta) string {
	lines := slices.Clone(emit.Doc(meta))
	if reason, ok := emit.Deprecated(meta); ok {
		lines = append(lines, strings.TrimSpace("Deprecated. "+reason))
	}
	return strings.Join(lines, "\n")
}

package salesforce

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/backend/internal/reverse"
	"github.com/unstoppablemango/tdl/backend/salesforce/internal/apex"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/lex"
	"github.com/unstoppablemango/tdl/parser"
	"github.com/unstoppablemango/tdl/plugin"
	"github.com/unstoppablemango/tdl/prelude"
)

// importPackage is the package an import reads into, since Salesforce
// source names none.
const importPackage = "salesforce"

// reader reads custom objects and their fields into entities.
type reader struct {
	reverse.Reader

	// entities maps each custom object read, lower-cased since Salesforce
	// ignores case, to the entity it reads as.
	entities map[string]string
	// enums maps each enum a picklist reads as to its values.
	enums map[string][]string
	decls []ast.Decl
	// bare is each standard object a lookup names and no folder extends,
	// which reads as an empty entity.
	bare []bareObject

	// details counts the master-detail fields read on the object being
	// read.
	details int

	classFiles, classMeta []*plugin.File
	// classes maps each class read, by its lower-cased Apex name, to the
	// declaration it reads as; order is the order they are read in.
	classes map[string]*class
	order   []*class

	// notes maps each declaration read to the note annotating it, and
	// header is the note carrying the model's package and items.
	notes  map[string]*note
	header *note
}

// bareObject is a standard object only a lookup names.
type bareObject struct {
	api, name string
	pos       *ir.Position
}

// objectFiles is what the input holds under one objects/<Object>/ folder.
type objectFiles struct {
	api    string
	object *plugin.File
	fields []*plugin.File
	rules  []*plugin.File
	other  []*plugin.File

	// skip is set when the object's entity name is taken, which name has
	// warned about.
	skip bool
}

// preludeNames are the prelude's declarations, which a declaration read
// would shadow.
var preludeNames = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{}
	file, err := parser.Parse("prelude.tdl", strings.NewReader(prelude.Source))
	if err != nil {
		panic(err)
	}
	for _, d := range file.Decls {
		if n, ok := d.(interface{ Name() string }); ok {
			names[n.Name()] = true
		}
	}
	return names
})

// readObjects reads the object and field metadata among files into a
// model: each custom object an entity, and each picklist's values an enum.
// What has no TDL form warns and is skipped.
func readObjects(files []*plugin.File, readback bool) (*plugin.ImportResponse, error) {
	r := newReader(readback)
	r.Annotated = slices.ContainsFunc(files, func(f *plugin.File) bool {
		return isResource(f) || strings.Contains(string(f.GetContent()), tailPrefix+"{") || strings.Contains(string(f.GetContent()), tagPrefix+"{")
	})
	return r.Response(r.read(files))
}

func newReader(readback bool) *reader {
	r := &reader{entities: map[string]string{}, enums: map[string][]string{}, classes: map[string]*class{}, notes: map[string]*note{}}
	r.Readback = readback
	return r
}

func (r *reader) read(files []*plugin.File) (*ir.Model, error) {
	if err := r.scan(files); err != nil {
		return nil, err
	}
	file := &ast.File{Package: &ast.PackageDecl{Path: importPackage}, Decls: r.decls}
	if r.Annotated {
		if err := r.annotated(file); err != nil {
			return nil, err
		}
	}
	if len(r.Entries) > 0 {
		file.Decls = append(file.Decls, &ast.TargetDecl{DeclHead: ast.DeclHead{N: Name}, For: importPackage, Entries: r.Entries})
	}
	return reverse.Lower(file)
}

// scan reads the declarations among files.
func (r *reader) scan(files []*plugin.File) error {
	objects := r.group(files)
	for _, o := range objects {
		r.name(o)
	}
	for _, o := range objects {
		if err := r.object(o); err != nil {
			return err
		}
	}
	for _, b := range r.bare {
		r.decls = append(r.decls, entityDecl(ast.DeclHead{N: b.name, P: astPos(b.pos)}))
		r.Directive(b.name, "standard", reverse.StrLit(b.api))
	}
	if err := r.parseClasses(); err != nil {
		return err
	}
	r.readClasses()
	r.apiVersion()
	return nil
}

// annotated replaces file's declarations with those the notes place: each
// declaration a note annotates, or the TDL the note carries, and each item
// the model's note carries. A declaration no note annotates is kept after
// them, unless an item has its name, such as a standard object's entity.
func (r *reader) annotated(file *ast.File) error {
	var emitted, items []reverse.Item
	carried := map[string]bool{}
	for _, v := range r.header.items() {
		_, src, _ := strings.Cut(v, " ")
		if d, err := reverse.ParseItem(src); err == nil {
			carried[declName(d)] = true
		}
	}
	for _, d := range r.decls {
		n := r.notes[declName(d)]
		if n == nil {
			if !carried[declName(d)] {
				emitted = append(emitted, reverse.Item{Decl: d, At: -1})
			}
			continue
		}
		if n.Source != "" {
			parsed, err := reverse.ParseItem(n.Source)
			if err != nil {
				return reverse.Failf(nil, "%s's tdl annotation is not TDL: %v", declName(d), err)
			}
			d = parsed
		}
		emitted = append(emitted, reverse.Item{Decl: d, At: n.At})
	}
	if n := r.header; n != nil {
		file.Package = &ast.PackageDecl{Path: n.Package, Doc: n.Doc, DocP: make([]ast.Position, len(n.Doc))}
		for _, src := range n.Import {
			imp, err := reverse.ParseImport(src)
			if err != nil {
				return reverse.Failf(nil, "the tdl annotation's import %q is not one TDL import: %v", src, err)
			}
			file.Imports = append(file.Imports, imp)
		}
		for _, v := range n.Item {
			at, src, _ := strings.Cut(v, " ")
			i, err := strconv.Atoi(at)
			if err != nil {
				return reverse.Failf(nil, "a tdl annotation's item does not start with its index")
			}
			decl, err := reverse.ParseItem(src)
			if err != nil {
				return reverse.Failf(nil, "a tdl annotation's item is not TDL: %v", err)
			}
			items = append(items, reverse.Item{Decl: decl, At: i})
		}
	}
	file.Decls = reverse.Arrange(emitted, items)
	return nil
}

// isResource reports whether f is the static resource holding the
// model's note, which generating writes when the model has no class.
func isResource(f *plugin.File) bool {
	return f.GetPath() == resource || strings.HasSuffix(f.GetPath(), "/"+resource)
}

// declName is a declaration's name.
func declName(d ast.Decl) string {
	if n, ok := d.(interface{ Name() string }); ok {
		return n.Name()
	}
	return ""
}

// group sorts files by the object folder holding them, in the order each
// folder first appears, and warns about each file outside one.
func (r *reader) group(files []*plugin.File) []*objectFiles {
	var out []*objectFiles
	byAPI := map[string]*objectFiles{}
	for _, f := range files {
		p := f.GetPath()
		api, rest, ok := objectPath(p)
		switch {
		case isResource(f):
			r.note("", string(f.GetContent()))
			continue
		case strings.HasSuffix(p, resource+"-meta.xml"):
			continue
		case path.Ext(p) == ".cls":
			r.classFiles = append(r.classFiles, f)
			continue
		case strings.HasSuffix(p, ".cls-meta.xml"):
			r.classMeta = append(r.classMeta, f)
			continue
		case path.Ext(p) == ".trigger":
			r.Warn(emit.LossUnsupported, filePos(f), "%s is a trigger, which is not read", p)
			continue
		case strings.HasSuffix(p, ".trigger-meta.xml"):
			continue
		case !ok:
			r.Warn(emit.LossUnsupported, filePos(f), "%s is not an object, a field, or a class, and is not read", p)
			continue
		}
		o := byAPI[api]
		if o == nil {
			o = &objectFiles{api: api}
			byAPI[api] = o
			out = append(out, o)
		}
		switch {
		case rest == api+".object-meta.xml":
			o.object = f
		case strings.HasPrefix(rest, "fields/") && strings.HasSuffix(rest, ".field-meta.xml"):
			o.fields = append(o.fields, f)
		case strings.HasPrefix(rest, "validationRules/"):
			o.rules = append(o.rules, f)
		default:
			o.other = append(o.other, f)
		}
	}
	return out
}

// objectPath splits a path at its last objects/<Object>/ segment, so a
// folder above the project named objects does not take its place.
func objectPath(p string) (api, rest string, ok bool) {
	parts := strings.Split(p, "/")
	for i := len(parts) - 3; i >= 0; i-- {
		if parts[i] == "objects" {
			return parts[i+1], strings.Join(parts[i+2:], "/"), true
		}
	}
	return "", "", false
}

// custom returns a custom object's or field's name without __c, or says
// why it is not one import reads.
func custom(api string) (string, error) {
	base, ok := strings.CutSuffix(api, "__c")
	switch {
	case !ok:
		return "", fmt.Errorf("%s is a standard name", api)
	case strings.Contains(base, "__"):
		return "", fmt.Errorf("%s is in a managed package's namespace", api)
	}
	return base, nil
}

// isStandard reports whether api names a standard object or field: one with
// no namespace and no __c.
func isStandard(api string) bool {
	return api != "" && !strings.Contains(api, "__")
}

// name records the entity a custom object, or a standard object's folder of
// custom fields, reads as, so a lookup to it resolves whatever order the
// objects come in.
func (r *reader) name(o *objectFiles) {
	n := emit.Pascal(o.api)
	base, err := custom(o.api)
	switch {
	case isStandard(o.api):
	case err != nil || o.object == nil:
		return
	default:
		n = emit.Pascal(base)
	}
	if !r.free(n) {
		r.Warn(emit.LossUnsupported, filePos(o.first()), "%s reads as %s, which another declaration has, so the object is not read", o.api, n)
		o.skip = true
		return
	}
	r.entities[strings.ToLower(o.api)] = n
}

// first is the first file in an object folder.
func (o *objectFiles) first() *plugin.File {
	return o.files()[0]
}

// files is every file in an object folder.
func (o *objectFiles) files() []*plugin.File {
	var out []*plugin.File
	if o.object != nil {
		out = append(out, o.object)
	}
	out = append(out, o.fields...)
	out = append(out, o.rules...)
	return append(out, o.other...)
}

// skipAll warns that every file in an object folder is not read, and why.
func (r *reader) skipAll(o *objectFiles, why string) {
	for _, f := range o.files() {
		r.Warn(emit.LossUnsupported, filePos(f), "%s, so %s is not read", why, f.GetPath())
	}
}

// object reads one object folder into an entity, warning about everything
// in it that has no TDL form.
func (r *reader) object(o *objectFiles) error {
	if o.skip {
		return nil
	}
	name, ok := r.entities[strings.ToLower(o.api)]
	base, err := custom(o.api)
	switch {
	case ok && isStandard(o.api):
		return r.standardObject(name, o)
	case err != nil:
		r.skipAll(o, err.Error())
		return nil
	case !ok:
		r.skipAll(o, o.api+" has no object file")
		return nil
	}
	var obj customObject
	if err := xml.Unmarshal(o.object.GetContent(), &obj); err != nil {
		return reverse.Failf(filePos(o.object), "%s is not object metadata: %v", o.object.GetPath(), err)
	}
	if emit.Pascal(name) != base {
		r.Directive(name, "name", reverse.StrLit(base))
	}
	lbl := label(base)
	if obj.Label != lbl {
		r.Directive(name, "label", reverse.StrLit(obj.Label))
	}
	if obj.PluralLabel != obj.Label+"s" {
		r.Directive(name, "plural", reverse.StrLit(obj.PluralLabel))
	}

	pos := filePos(o.object)
	unread := r.unread(o, &obj)
	decl := entityDecl(head(name, r.tail(name, obj.Description), pos))
	r.decls = append(r.decls, decl)
	r.nameField(decl, &obj, base, pos)
	if err := r.fields(decl, o, base, unread); err != nil {
		return err
	}
	if len(unread) > 0 {
		r.Warn(emit.LossUnsupported, pos, "%s has elements with no TDL form, which are not read: %s",
			o.api, strings.Join(slices.Sorted(maps.Keys(unread)), ", "))
	}
	return nil
}

// standardObject reads a standard object's folder of custom fields into an
// entity marked standard, as generating writes one.
func (r *reader) standardObject(name string, o *objectFiles) error {
	r.Directive(name, "standard", reverse.StrLit(o.api))
	pos := filePos(o.first())
	if o.object != nil {
		r.Warn(emit.LossUnsupported, pos, "%s is a standard object, which the org declares, so %s is not read", o.api, o.object.GetPath())
	}
	unread := map[string]bool{}
	r.unreadFolders(o, unread)
	decl := entityDecl(head(name, "", pos))
	r.decls = append(r.decls, decl)
	if err := r.fields(decl, o, o.api, unread); err != nil {
		return err
	}
	if len(unread) > 0 {
		r.Warn(emit.LossUnsupported, pos, "%s has elements with no TDL form, which are not read: %s",
			o.api, strings.Join(slices.Sorted(maps.Keys(unread)), ", "))
	}
	return nil
}

// entityDecl is an entity with no fields yet.
func entityDecl(h ast.DeclHead) *ast.StructDecl {
	return &ast.StructDecl{DeclHead: h, Keyword: "type", Conforms: []*ast.ClassRef{{N: "Entity"}}}
}

// unread returns the names of what an object holds that means something to
// an org and nothing to the model, to warn about once for the object, and
// warns about each validation rule.
func (r *reader) unread(o *objectFiles, obj *customObject) map[string]bool {
	unread := map[string]bool{}
	for _, e := range obj.Other {
		if e.XMLName.Local == "validationRules" {
			r.Warn(emit.LossConstraint, at(o.object, e.XMLName.Local), "%s has a validation rule, which is not read", o.api)
			continue
		}
		unread[e.XMLName.Local] = true
	}
	r.unreadFolders(o, unread)
	if obj.DeploymentStatus != "Deployed" {
		unread["deploymentStatus"] = true
	}
	// Only a detail's sharing follows its master's, which its master-detail
	// field says.
	if obj.SharingModel != "ReadWrite" && obj.SharingModel != "ControlledByParent" {
		unread["sharingModel"] = true
	}
	if !readsName(obj) {
		unread["nameField"] = true
	}
	return unread
}

// readsName reports whether import reads an object's name field: a Text
// one, or an auto number with the label generating writes.
func readsName(obj *customObject) bool {
	nf := obj.NameField
	switch nf.Type {
	case "Text":
		return nf.DisplayFormat == ""
	case "AutoNumber":
		return nf.Description == "" && nf.Label == obj.Label+" Number" && autoFormat.MatchString(nf.DisplayFormat)
	}
	return false
}

// nameField reads an object's name field: a Text one into the field it stands
// for, and an auto number's format into an autoNumber directive.
func (r *reader) nameField(decl *ast.StructDecl, obj *customObject, base string, pos *ir.Position) {
	nf := obj.NameField
	switch {
	case !readsName(obj):
	case nf.Type == "Text":
		n := nameFor(nf.Label)
		r.Directive(decl.N, "nameField", &ast.Literal{Kind: ast.LitName, Text: n})
		if label(emit.Pascal(n)) != nf.Label {
			r.Directive(decl.N+"."+n, "label", reverse.StrLit(nf.Label))
		}
		decl.Members = append(decl.Members, &ast.Field{DeclHead: head(n, nf.Description, pos), Type: &ast.TypeRef{N: "string"}})
	case nf.DisplayFormat != autoName(base, obj.Label).DisplayFormat:
		r.Directive(decl.N, "autoNumber", reverse.StrLit(nf.DisplayFormat))
	}
}

// unreadFolders warns about each validation rule file in an object folder,
// and adds the folders of every other file that is not a field to unread.
func (r *reader) unreadFolders(o *objectFiles, unread map[string]bool) {
	for _, f := range o.rules {
		r.Warn(emit.LossConstraint, filePos(f), "%s has a validation rule, %s, which is not read", o.api, path.Base(f.GetPath()))
	}
	for _, f := range o.other {
		_, rest, _ := objectPath(f.GetPath())
		unread[strings.Split(rest, "/")[0]] = true
	}
}

// fields reads an object's field files into decl, and its external ID into
// a key directive.
func (r *reader) fields(decl *ast.StructDecl, o *objectFiles, base string, unread map[string]bool) error {
	name := decl.N
	var key string
	seen := map[string]bool{}
	for _, m := range decl.Members {
		seen[strings.ToLower(m.(*ast.Field).N)] = true
	}
	r.details = 0
	for _, f := range o.fields {
		before := len(r.Entries)
		fld, isKey, err := r.field(name, o.api, base, f, unread)
		if err != nil {
			return err
		}
		if fld == nil {
			continue
		}
		if seen[strings.ToLower(fld.N)] {
			r.Entries = r.Entries[:before]
			r.Warn(emit.LossUnsupported, filePos(f), "%s reads as %s.%s, which another field has, so it is not read", path.Base(f.GetPath()), name, fld.N)
			continue
		}
		seen[strings.ToLower(fld.N)] = true
		decl.Members = append(decl.Members, fld)
		switch {
		case isKey && key == "":
			key = fld.N
			r.Directive(name, "key", &ast.Literal{Kind: ast.LitName, Text: fld.N})
		case isKey:
			r.Warn(emit.LossUnsupported, filePos(f), "%s has a second external ID, %s, and only %s is read as its key", o.api, fld.N, key)
		}
	}
	return nil
}

// field reads one field file, returning nil for a field it skips, and
// whether the field is an external ID. Elements with no model meaning are
// added to unread.
func (r *reader) field(entity, api, object string, f *plugin.File, unread map[string]bool) (*ast.Field, bool, error) {
	var cf customField
	if err := xml.Unmarshal(f.GetContent(), &cf); err != nil {
		return nil, false, reverse.Failf(filePos(f), "%s is not field metadata: %v", f.GetPath(), err)
	}
	pos := filePos(f)
	base, err := custom(cf.FullName)
	if err != nil {
		r.Warn(emit.LossUnsupported, pos, "%s, so field %s.%s is not read", err, api, cf.FullName)
		return nil, false, nil
	}
	name := emit.Camel(base)
	what := api + "." + cf.FullName
	if slices.ContainsFunc(cf.Other, func(e element) bool { return e.XMLName.Local == "formula" }) {
		r.Warn(emit.LossUnsupported, at(f, "formula"), "%s is a formula field, which is not read", what)
		return nil, false, nil
	}
	// The field's own directives go before those its type writes.
	before := len(r.Entries)
	typ := r.fieldType(&cf, entity, object, base, what, at(f, "type"), unread)
	if typ == nil {
		r.Entries = r.Entries[:before]
		return nil, false, nil
	}
	typed := slices.Clone(r.Entries[before:])
	r.Entries = r.Entries[:before]
	// A master-detail field is always required, so it has no required element.
	if !cf.Required && cf.Type != "Checkbox" && cf.Type != "MultiselectPicklist" && cf.Type != "MasterDetail" {
		typ.Optional = true
	}

	path := entity + "." + name
	if emit.Pascal(name) != base {
		r.Directive(path, "name", reverse.StrLit(base))
	}
	if cf.Label != label(base) {
		r.Directive(path, "label", reverse.StrLit(cf.Label))
	}
	r.Entries = append(r.Entries, typed...)
	for _, e := range cf.Other {
		unread[e.XMLName.Local] = true
	}
	if cf.Unique && !cf.ExternalID {
		r.Warn(emit.LossConstraint, at(f, "unique"), "%s is unique, which is not read", what)
	}
	key := cf.ExternalID
	if key && cf.Type != "Text" && cf.Type != "Number" {
		r.Warn(emit.LossUnsupported, pos, "%s is an external ID, which a %s field regenerates without, so it is not read as a key", what, cf.Type)
		key = false
	} else if key && !cf.Unique {
		unread["unique"] = true
	}
	return &ast.Field{DeclHead: head(name, cf.Description, pos), Type: typ, Default: r.defaultOf(&cf, f, typ, what)}, key, nil
}

// fieldType is the type a field reads as, or nil when it has none.
func (r *reader) fieldType(cf *customField, entity, object, base, what string, pos *ir.Position, unread map[string]bool) *ast.TypeRef {
	scale := 0
	if cf.Scale != nil {
		scale = *cf.Scale
	}
	path := entity + "." + emit.Camel(base)
	switch prim := fieldTypes[cf.Type].prim; {
	case cf.Type == "Text" || prim == "string":
		col := columns["string"]
		if cf.Type != "Text" {
			r.Directive(path, "fieldType", reverse.StrLit(cf.Type))
			col = fieldTypes[cf.Type].col
		}
		if bounds, ok := lengths[cf.Type]; ok {
			switch {
			case cf.Length < bounds[0] || cf.Length > bounds[1]:
				r.Warn(emit.LossUnsupported, pos, "%s holds %d characters, which regenerates as %d", what, cf.Length, col.length)
			case cf.Length != col.length:
				r.Directive(path, "length", reverse.IntLit(int64(cf.Length)))
			}
		}
		if cf.VisibleLines != col.lines {
			unread["visibleLines"] = true
		}
		if cf.Type == "EncryptedText" && (cf.MaskChar != "asterisk" || cf.MaskType != "all") {
			unread["maskType"] = true
		}
		return &ast.TypeRef{N: "string"}
	case cf.Type == "Number" || prim == "decimal":
		if cf.Type != "Number" {
			r.Directive(path, "fieldType", reverse.StrLit(cf.Type))
		}
		digits := columns["decimal"].precision
		switch {
		case cf.Precision < 1 || cf.Precision > digits:
			r.Warn(emit.LossUnsupported, pos, "%s holds %d digits, which regenerates as %d", what, cf.Precision, digits)
		case cf.Precision != digits:
			digits = cf.Precision
			r.Directive(path, "precision", reverse.IntLit(int64(digits)))
		}
		if scale == 0 && cf.Type == "Number" {
			return &ast.TypeRef{N: "int64"}
		}
		switch {
		case scale < 0 || scale > digits:
			r.Warn(emit.LossUnsupported, pos, "%s has %d decimal places, which regenerates as %d", what, scale, columns["decimal"].scale)
		case scale != columns["decimal"].scale:
			r.Directive(path, "scale", reverse.IntLit(int64(scale)))
		}
		return &ast.TypeRef{N: "decimal"}
	case cf.Type == "Checkbox":
		if cf.Required {
			r.Respell(emit.LossOptional, pos, "%s is required, and a checkbox, which is never empty, regenerates without saying so", what)
		}
		return &ast.TypeRef{N: "bool"}
	case cf.Type == "Date":
		return &ast.TypeRef{N: "date"}
	case cf.Type == "DateTime":
		return &ast.TypeRef{N: "instant"}
	case cf.Type == "Lookup" || cf.Type == "MasterDetail":
		target, ok := r.entities[strings.ToLower(cf.ReferenceTo)]
		if !ok && isStandard(cf.ReferenceTo) {
			target, ok = r.bareObject(cf.ReferenceTo, pos)
		}
		if !ok {
			why := cf.ReferenceTo + " is not among the objects imported"
			if isStandard(cf.ReferenceTo) {
				why = cf.ReferenceTo + " reads as " + emit.Pascal(cf.ReferenceTo) + ", which another declaration has"
			} else if _, err := custom(cf.ReferenceTo); err != nil {
				why = err.Error()
			}
			r.Warn(emit.LossUnsupported, pos, "%s looks up %s, and %s, so the field is not read", what, cf.ReferenceTo, why)
			return nil
		}
		want := "SetNull"
		switch {
		case cf.Type == "MasterDetail":
			want = ""
			r.Directive(path, "master")
			if cf.RelationshipOrder == nil || *cf.RelationshipOrder != r.details {
				unread["relationshipOrder"] = true
			}
			r.details++
		case cf.Required:
			want = "Restrict"
		}
		if cf.DeleteConstraint != want {
			unread["deleteConstraint"] = true
		}
		if cf.RelationshipName != object+base || cf.RelationshipLabel != label(object)+" "+cf.Label {
			unread["relationshipName"] = true
		}
		return &ast.TypeRef{N: target}
	case cf.Type == "Picklist" || cf.Type == "MultiselectPicklist":
		enum := r.picklist(cf, entity, base, what, pos, unread)
		if enum == "" {
			return nil
		}
		if cf.Type == "Picklist" {
			return &ast.TypeRef{N: enum}
		}
		if cf.Required {
			r.Respell(emit.LossOptional, pos, "%s is required, and a multi-select picklist regenerates without saying so", what)
		}
		if cf.VisibleLines != 4 {
			unread["visibleLines"] = true
		}
		return &ast.TypeRef{Set: &ast.TypeRef{N: enum}}
	}
	typ := cmp.Or(cf.Type, "typeless")
	r.Warn(emit.LossUnsupported, pos, "%s is %s %s field, which is not read", what, article(typ), typ)
	return nil
}

// picklist returns the enum a picklist's values read as, declaring it the
// first time, or "" when they cannot be one. The enum is named for the
// field, and for its entity too when another enum has the name.
func (r *reader) picklist(cf *customField, entity, base, what string, pos *ir.Position, unread map[string]bool) string {
	if cf.ValueSet == nil || len(cf.ValueSet.Definition.Values) == 0 {
		r.Warn(emit.LossUnsupported, pos, "%s has no values of its own, so the field is not read", what)
		return ""
	}
	set := cf.ValueSet
	if !set.Restricted || set.Definition.Sorted {
		unread["valueSet"] = true
	}
	var values []string
	for _, v := range set.Definition.Values {
		if _, keyword := lex.Lookup(v.FullName); keyword || !identifier(v.FullName) {
			r.Warn(emit.LossUnsupported, pos, "%s has the value %q, which is not a TDL name, so the field is not read", what, v.FullName)
			return ""
		}
		if v.Label != label(v.FullName) {
			unread["valueSet"] = true
		}
		values = append(values, v.FullName)
	}

	name := emit.Pascal(base)
	if have, ok := r.enums[name]; ok && !slices.Equal(have, values) || r.taken(name) || preludeNames()[name] {
		name = entity + name
	}
	if r.taken(name) || preludeNames()[name] {
		r.Warn(emit.LossUnsupported, pos, "%s reads as enum %s, which another declaration has, so the field is not read", what, name)
		return ""
	}
	if have, ok := r.enums[name]; ok {
		if slices.Equal(have, values) {
			return name
		}
		r.Warn(emit.LossUnsupported, pos, "%s reads as enum %s, which another field declares with other values, so the field is not read", what, name)
		return ""
	}
	r.enums[name] = values
	decl := &ast.EnumDecl{DeclHead: ast.DeclHead{N: name, P: astPos(pos)}}
	for _, v := range values {
		decl.Variants = append(decl.Variants, &ast.Variant{DeclHead: ast.DeclHead{N: v, P: astPos(pos)}})
	}
	r.decls = append(r.decls, decl)
	return name
}

// bareObject records a standard object a lookup names and no folder
// extends, which reads as an empty entity, returning its name, or false
// when another declaration has it.
func (r *reader) bareObject(api string, pos *ir.Position) (string, bool) {
	n := emit.Pascal(api)
	if !r.free(n) {
		return "", false
	}
	r.entities[strings.ToLower(api)] = n
	r.bare = append(r.bare, bareObject{api: api, name: n, pos: pos})
	return n, true
}

// free reports whether no declaration read, nor the prelude, has name n.
func (r *reader) free(n string) bool {
	_, enum := r.enums[n]
	return !enum && !r.taken(n) && !preludeNames()[n]
}

// taken reports whether an entity is named n.
func (r *reader) taken(n string) bool {
	return slices.Contains(slices.Collect(maps.Values(r.entities)), n)
}

func identifier(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		letter := c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
		if !letter && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// head is a node's head from its description, whose last line is a
// deprecation when generating wrote one.
func head(name, desc string, pos *ir.Position) ast.DeclHead {
	h := ast.DeclHead{N: name, P: astPos(pos)}
	if desc == "" {
		return h
	}
	doc := strings.Split(desc, "\n")
	if reason, ok := strings.CutPrefix(doc[len(doc)-1], "Deprecated."); ok {
		h.Dep = &ast.Deprecation{Reason: strings.TrimSpace(reason)}
		doc = doc[:len(doc)-1]
	}
	if len(doc) > 0 {
		h.Doc, h.DocP = doc, make([]ast.Position, len(doc))
	}
	return h
}

func filePos(f *plugin.File) *ir.Position {
	return &ir.Position{Filename: f.GetPath(), Line: 1, Column: 1}
}

// at is where an element first opens in a file, or the file's start.
func at(f *plugin.File, elem string) *ir.Position {
	src := string(f.GetContent())
	i := strings.Index(src, "<"+elem+">")
	if i < 0 {
		return filePos(f)
	}
	line := strings.Count(src[:i], "\n")
	col := i - strings.LastIndex(src[:i], "\n")
	return &ir.Position{Filename: f.GetPath(), Line: int32(line + 1), Column: int32(col)}
}

func astPos(p *ir.Position) ast.Position {
	return ast.Position{Filename: p.GetFilename(), Line: int(p.GetLine()), Col: int(p.GetColumn())}
}

// Normalize is the normal form for the round-trip corpus: an object or a
// field parsed and written again without the elements import does not
// read, a class's tokens and doc comments, and a class's metadata with
// only its API version.
func Normalize(files []*plugin.File) ([]*plugin.File, error) {
	out := make([]*plugin.File, len(files))
	for i, f := range files {
		var v any
		switch p := f.GetPath(); {
		case path.Ext(p) == ".cls":
			src, err := apex.Normal(string(f.GetContent()))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
			out[i] = &plugin.File{Path: p, Content: []byte(src)}
			continue
		case strings.HasSuffix(p, ".cls-meta.xml"):
			v = &classMeta{}
		case strings.HasSuffix(p, ".object-meta.xml"):
			v = &customObject{}
		case strings.HasSuffix(p, ".field-meta.xml"):
			v = &customField{}
		default:
			out[i] = f
			continue
		}
		if err := xml.Unmarshal(f.GetContent(), v); err != nil {
			return nil, fmt.Errorf("%s: %w", f.GetPath(), err)
		}
		switch v := v.(type) {
		case *customObject:
			v.NS, v.Other = metadataNS, nil
			// Import reads none of these, so regenerating writes the
			// defaults.
			api, _, _ := objectPath(f.GetPath())
			base := strings.TrimSuffix(api, "__c")
			v.DeploymentStatus, v.SharingModel = "Deployed", "ReadWrite"
			if !readsName(v) {
				v.NameField = autoName(base, v.Label)
			}
		case *customField:
			v.NS, v.Other = metadataNS, nil
		case *classMeta:
			v.NS, v.Status = metadataNS, "Active"
		}
		out[i] = xmlFile(f.GetPath(), v)
	}
	return out, nil
}

// Package parser is a recursive-descent parser turning TDL source into an
// [ast.File]. It reports every syntax error in one pass.
package parser

import (
	"io"

	"github.com/unstoppablemango/tdl/ast"
	"github.com/unstoppablemango/tdl/lex"
)

// Parse parses one TDL source file. On failure it returns a nil file and
// an [ErrorList].
func Parse(filename string, r io.Reader) (*ast.File, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	p := newParser(filename, string(data))
	file := p.parseFile()
	if len(p.errs) > 0 {
		return nil, p.errs
	}
	return file, nil
}

type parser struct {
	filename string
	lx       *lex.Lexer
	cur      lex.Token
	peek     lex.Token
	prev     ast.Position // just past the last token consumed
	errs     ErrorList

	// paramLists holds the parameter lists read, which only an arrow may follow.
	paramLists map[*ast.TypeRef]bool
}

func newParser(filename, src string) *parser {
	p := &parser{filename: filename, lx: lex.New(filename, src)}
	p.next()
	p.next()
	return p
}

func (p *parser) next() {
	p.prev = p.cur.End
	p.cur = p.peek
	p.peek = p.lx.Next()
}

// endOf is where a node that started at start ends: just past the last
// token consumed, or start itself when the node consumed none.
func (p *parser) endOf(start ast.Position) ast.Position {
	if p.prev.Line == 0 || p.prev.Offset < start.Offset {
		return start
	}
	return p.prev
}

// endDecl records where a declaration ends and returns it.
func (p *parser) endDecl(d ast.Decl) ast.Decl {
	h := d.Head()
	h.E = p.endOf(h.P)
	return d
}

func (p *parser) at(kind lex.Kind) bool { return p.cur.Kind == kind }

func (p *parser) accept(kind lex.Kind) bool {
	if p.cur.Kind == kind {
		p.next()
		return true
	}
	return false
}

func (p *parser) expect(kind lex.Kind) bool {
	if p.cur.Kind != kind {
		p.errs.add(p.cur.Pos, "expected %s, got %s", kind, p.cur.Kind)
		return false
	}
	p.next()
	return true
}

// expectRbrace consumes a block's closing brace and returns its position,
// which the formatter needs to place a comment on a block's last line. On
// a missing brace it returns the position of the token found instead.
func (p *parser) expectRbrace() ast.Position {
	pos := p.cur.Pos
	p.expect(lex.RBRACE)
	return pos
}

// untilRbrace runs fn until a closing brace or EOF, dropping a token
// whenever fn made no progress so a bad item cannot loop forever.
func (p *parser) untilRbrace(fn func()) {
	for !p.at(lex.RBRACE) && !p.at(lex.EOF) {
		before := p.cur
		fn()
		if p.cur == before {
			p.next()
		}
	}
}

// parseQualified reads `name` or `alias.name`.
func (p *parser) parseQualified() (qualifier, name string) {
	name = p.expectIdent()
	if p.at(lex.DOT) {
		p.next()
		qualifier, name = name, p.expectIdent()
	}
	return qualifier, name
}

func (p *parser) expectIdent() string {
	if p.cur.Kind != lex.IDENT {
		p.errs.add(p.cur.Pos, "expected identifier, got %s", p.cur.Kind)
		return ""
	}
	name := p.cur.Text
	p.next()
	return name
}

// declStart reports whether kind can begin a top-level declaration.
func declStart(kind lex.Kind) bool {
	switch kind {
	case lex.IMPORT, lex.PRIMITIVE, lex.UNIT, lex.ALIAS, lex.TYPE, lex.ENUM,
		lex.CLASS, lex.MIXIN, lex.INSTANCE, lex.TARGET, lex.DOC, lex.EOF:
		return true
	}
	return false
}

// syncTop skips to the next token that can start a top-level declaration.
func (p *parser) syncTop() {
	for !declStart(p.cur.Kind) {
		p.next()
	}
}

func (p *parser) parseFile() *ast.File {
	file := &ast.File{Filename: p.filename}

	for !p.at(lex.EOF) {
		doc, docP := p.parseDoc()
		head := ast.DeclHead{Doc: doc, DocP: docP}
		if p.atContextual("deprecated") {
			head.Dep = p.parseDeprecated()
		}

		switch p.cur.Kind {
		case lex.IMPORT:
			file.Imports = append(file.Imports, p.parseImportDecl(head))
		case lex.PRIMITIVE:
			file.Decls = append(file.Decls, p.endDecl(p.parsePrimitiveDecl(head)))
		case lex.ALIAS:
			file.Decls = append(file.Decls, p.endDecl(p.parseAliasDecl(head)))
		case lex.UNIT:
			file.Decls = append(file.Decls, p.endDecl(p.parseUnitDecl(head)))
		case lex.TYPE:
			file.Decls = append(file.Decls, p.endDecl(p.parseTypeDecl(head)))
		case lex.MIXIN:
			file.Decls = append(file.Decls, p.endDecl(p.parseStructDecl(head)))
		case lex.ENUM:
			file.Decls = append(file.Decls, p.endDecl(p.parseEnumDecl(head)))
		case lex.CLASS:
			file.Decls = append(file.Decls, p.endDecl(p.parseClassDecl(head)))
		case lex.INSTANCE:
			file.Decls = append(file.Decls, p.endDecl(p.parseInstanceDecl(head)))
		case lex.TARGET:
			file.Decls = append(file.Decls, p.endDecl(p.parseTargetDecl(head)))
		case lex.PACKAGE:
			pkg := p.parsePackageDecl(head)
			switch {
			case file.Package != nil:
				p.errs.add(pkg.P, "unexpected second 'package' declaration")
			case head.Dep != nil:
				p.errs.add(pkg.P, "a 'package' declaration cannot be deprecated")
			case len(file.Imports) > 0 || len(file.Decls) > 0:
				p.errs.add(pkg.P, "'package' must come before imports and declarations")
			default:
				file.Package = pkg
			}
		case lex.EOF:
			p.errs.add(p.cur.Pos, "doc comment at end of file, attached to nothing")
		default:
			p.errs.add(p.cur.Pos, "unexpected token %s, expected a declaration", p.cur.Kind)
			p.next()
			p.syncTop()
		}
	}

	// At EOF the lexer has collected every comment.
	file.EOF = p.cur.Pos
	for _, c := range p.lx.Comments() {
		file.Comments = append(file.Comments, &ast.Comment{P: c.Pos, Text: c.Text})
	}

	return file
}

// parseDoc consumes a run of `///` lines and returns where each was written,
// which the formatter uses to order them against ordinary comments.
func (p *parser) parseDoc() ([]string, []ast.Position) {
	var doc []string
	var pos []ast.Position
	for p.at(lex.DOC) {
		doc = append(doc, p.cur.Text)
		pos = append(pos, p.cur.Pos)
		p.next()
	}
	return doc, pos
}

func (p *parser) parsePackageDecl(head ast.DeclHead) *ast.PackageDecl {
	pos := p.cur.Pos
	p.next() // 'package'
	d := &ast.PackageDecl{Doc: head.Doc, DocP: head.DocP, P: pos, Path: p.parsePackagePath()}
	d.E = p.endOf(pos)
	return d
}

// parsePackagePath parses `Name { . Name }` after `package` or `for`.
func (p *parser) parsePackagePath() string {
	path := p.expectName("package name")
	for p.at(lex.DOT) {
		p.next()
		path += "." + p.expectName("package name")
	}
	return path
}

func (p *parser) parseDottedIdent() string {
	name := p.expectIdent()
	for p.at(lex.DOT) {
		p.next()
		name += "." + p.expectIdent()
	}
	return name
}

func (p *parser) parseImportDecl(head ast.DeclHead) *ast.ImportDecl {
	pos := p.cur.Pos
	p.next() // 'import'

	imp := &ast.ImportDecl{Doc: head.Doc, DocP: head.DocP, P: pos}
	defer func() { imp.E = p.endOf(pos) }()
	if p.at(lex.STRING) {
		imp.Path = p.cur.Text
		p.next()
	} else {
		p.errs.add(p.cur.Pos, "expected import path string, got %s", p.cur.Kind)
		p.syncTop()
		return imp
	}

	if !p.expect(lex.AS) {
		p.syncTop()
		return imp
	}
	imp.Alias = p.expectIdent()
	return imp
}

func (p *parser) parsePrimitiveDecl(head ast.DeclHead) *ast.PrimitiveDecl {
	head.P = p.cur.Pos
	p.next() // 'primitive'

	d := &ast.PrimitiveDecl{DeclHead: head}
	d.N = p.expectIdent()
	if p.accept(lex.COLON) {
		d.Kind = p.parseKind()
	}
	return d
}

func (p *parser) parseAliasDecl(head ast.DeclHead) *ast.AliasDecl {
	head.P = p.cur.Pos
	p.next() // 'alias'

	d := &ast.AliasDecl{DeclHead: head}
	d.N = p.expectIdent()
	if p.at(lex.LT) {
		d.Params = p.parseTypeParams()
	}
	if !p.expect(lex.EQUAL) {
		p.syncTop()
		return d
	}
	d.Target = p.parseTypeRef()
	return d
}

func (p *parser) parseTypeParams() []*ast.TypeParam {
	p.next() // '<'

	var params []*ast.TypeParam
	for {
		param := &ast.TypeParam{P: p.cur.Pos}
		param.N = p.expectIdent()
		if p.accept(lex.COLON) {
			param.Kind = p.parseKind()
		}
		param.E = p.endOf(param.P)
		params = append(params, param)

		if !p.accept(lex.COMMA) {
			break
		}
	}
	p.expect(lex.GT)
	return params
}

// parseKind parses `Kind = KindAtom { "->" KindAtom }`, right-associative.
func (p *parser) parseKind() *ast.Kind {
	k := &ast.Kind{P: p.cur.Pos}
	defer func() { k.E = p.endOf(k.P) }()

	switch {
	case p.at(lex.TYPE), p.at(lex.UNIT):
		k.N = p.cur.Text
		p.next()
	case p.accept(lex.LPAREN):
		k.Paren = p.parseKind()
		p.expect(lex.RPAREN)
	default:
		p.errs.add(p.cur.Pos, "expected a kind, got %s", p.cur.Kind)
		p.next()
		return k
	}

	if p.accept(lex.ARROW) {
		k.Arrow = p.parseKind()
	}
	return k
}

// parseTypeRef parses `TypeRef = UnionType [ "->" Result ]`.
func (p *parser) parseTypeRef() *ast.TypeRef {
	return p.parseArrow(p.parseCoreType())
}

// parseUnionType parses a type reference that an arrow may not follow, as
// a map's key and value are.
func (p *parser) parseUnionType() *ast.TypeRef {
	t := p.parseAlternatives(p.parseCoreType())
	if p.paramLists[t] {
		p.errs.add(t.P, "expected -> after a parameter list")
	}
	return t
}

// parseArrow reads what follows a core type: its alternatives, then any
// arrow. A parameter list or a parenthesized type before the arrow is the
// function's parameters; anything else is the one parameter of `T -> R`.
func (p *parser) parseArrow(core *ast.TypeRef) *ast.TypeRef {
	t := p.parseAlternatives(core)
	if !p.at(lex.ARROW) {
		if p.paramLists[t] {
			p.errs.add(p.cur.Pos, "expected -> after a parameter list, got %s", p.cur.Kind)
		}
		return t
	}
	p.next()

	f := &ast.TypeRef{P: t.P, Func: &ast.FuncType{}}
	switch {
	case p.paramLists[t]:
		f.Func.Params = t.Func.Params
	case t.Paren != nil && !t.Optional && !t.Nullable:
		f.Func.Params = []*ast.Param{{P: t.Paren.P, E: t.Paren.E, Type: t.Paren}}
	default:
		f.Func.Short = true
		f.Func.Params = []*ast.Param{{P: t.P, E: t.E, Type: t}}
	}
	f.Func.Result = p.parseResult()
	f.E = p.endOf(f.P)
	return f
}

// parseResult parses a function's result, where `()` is no result.
func (p *parser) parseResult() *ast.TypeRef {
	if !p.at(lex.LPAREN) || p.peek.Kind != lex.RPAREN {
		return p.parseTypeRef()
	}
	pos := p.cur.Pos
	p.next()
	p.next()
	if !p.at(lex.ARROW) {
		return nil
	}
	return p.parseArrow(p.paramList(pos, nil))
}

// parseParenType parses what follows `(`: a parenthesized type, or a
// parameter list, which only an arrow may follow. params are the ones
// already read.
func (p *parser) parseParenType(pos ast.Position, params []*ast.Param) *ast.TypeRef {
	params = p.parseParams(params)
	p.expect(lex.RPAREN)
	if len(params) == 1 && params[0].N == "" {
		return &ast.TypeRef{P: pos, E: p.endOf(pos), Paren: params[0].Type}
	}
	return p.paramList(pos, params)
}

// paramList records a parameter list that an arrow must follow.
func (p *parser) paramList(pos ast.Position, params []*ast.Param) *ast.TypeRef {
	t := &ast.TypeRef{P: pos, E: p.endOf(pos), Func: &ast.FuncType{Params: params}}
	if p.paramLists == nil {
		p.paramLists = map[*ast.TypeRef]bool{}
	}
	p.paramLists[t] = true
	return t
}

// parseParams parses `[ Param { "," Param } ]` up to the closing `)`,
// after the params already read.
func (p *parser) parseParams(params []*ast.Param) []*ast.Param {
	if len(params) == 0 && p.at(lex.RPAREN) {
		return nil
	}
	if len(params) > 0 && !p.accept(lex.COMMA) {
		return params
	}
	for {
		params = p.addParam(params, p.parseParam())
		if !p.accept(lex.COMMA) {
			return params
		}
	}
}

// parseParam parses `Param = [ Name ":" ] TypeRef`.
func (p *parser) parseParam() *ast.Param {
	param := &ast.Param{P: p.cur.Pos}
	if p.atParamName() {
		param.N = p.cur.Text
		p.next()
		p.next()
	}
	param.Type = p.parseTypeRef()
	param.E = p.endOf(param.P)
	return param
}

// atParamName reports whether a parameter's name and colon come next. A
// keyword names a parameter as it names a field.
func (p *parser) atParamName() bool {
	return (p.at(lex.IDENT) || lex.IsKeyword(p.cur.Text)) && p.peek.Kind == lex.COLON
}

// addParam appends param, reporting it when it is named and the first
// parameter is not, or the other way round.
func (p *parser) addParam(params []*ast.Param, param *ast.Param) []*ast.Param {
	if len(params) > 0 && (params[0].N == "") != (param.N == "") {
		p.errs.add(param.P, "parameters are all named or all unnamed")
	}
	return append(params, param)
}

// parseAlternatives reads what follows a core type: its `?`, then any
// alternatives. One alternative is returned as itself, so `T | null` stays
// a nullable T; two or more are a union.
func (p *parser) parseAlternatives(first *ast.TypeRef) *ast.TypeRef {
	alts := []*ast.TypeRef{p.parseOptional(first)}
	nullable := false
	for p.at(lex.PIPE) {
		if nullable {
			p.errs.add(p.cur.Pos, "null is the last alternative")
		}
		p.next()
		if p.accept(lex.NULL) {
			nullable = true
			continue
		}
		alts = append(alts, p.parseOptional(p.parseCoreType()))
	}
	for _, alt := range alts {
		if p.paramLists[alt] && (len(alts) > 1 || alt.Optional || nullable) {
			p.errs.add(alt.P, "expected -> after a parameter list")
			delete(p.paramLists, alt)
		}
	}

	t := first
	if len(alts) > 1 {
		t = &ast.TypeRef{P: first.P, Union: alts}
		p.rejectOptionalAlternative(t, nullable)
	}
	t.Nullable = nullable
	t.E = p.endOf(t.P)
	return t
}

// parseOptional reads `Alternative = CoreType [ "?" ]` after its core type.
func (p *parser) parseOptional(t *ast.TypeRef) *ast.TypeRef {
	if p.accept(lex.QUESTION) {
		t.Optional = true
		t.E = p.endOf(t.P)
	}
	return t
}

// rejectOptionalAlternative reports the first `?` on an alternative of
// union, since `?` binds to one type, and spells the optional union.
func (p *parser) rejectOptionalAlternative(union *ast.TypeRef, nullable bool) {
	fix := &ast.TypeRef{Paren: &ast.TypeRef{}, Optional: true, Nullable: nullable}
	var at *ast.TypeRef
	for _, alt := range union.Union {
		if alt.Optional && at == nil {
			at = alt
		}
		plain := *alt
		plain.Optional = false
		fix.Paren.Union = append(fix.Paren.Union, &plain)
	}
	if at != nil {
		p.errs.add(at.P, "`?` binds to one type; write %s for an optional union", ast.PrintTypeRef(fix))
	}
}

// parseCoreType parses the list, set, map, parenthesized, parameter list, and named forms. Bracket sugar
// is recorded as written; lowering resolves it.
func (p *parser) parseCoreType() *ast.TypeRef {
	pos := p.cur.Pos

	switch {
	case p.at(lex.NULL):
		p.errs.add(pos, "null is the last alternative; write `T | null`")
		p.next()
		return &ast.TypeRef{P: pos, E: p.endOf(pos)}

	case p.accept(lex.LPAREN):
		return p.parseParenType(pos, nil)

	case p.accept(lex.LBRACK):
		t := &ast.TypeRef{P: pos, List: p.parseTypeRef()}
		p.expect(lex.RBRACK)
		t.E = p.endOf(pos)
		return t

	case p.accept(lex.LBRACE):
		inner := p.parseUnionType()
		t := &ast.TypeRef{P: pos}
		if p.accept(lex.ARROW) {
			t.MapKey, t.MapValue = inner, p.parseUnionType()
		} else {
			t.Set = inner
		}
		p.expect(lex.RBRACE)
		t.E = p.endOf(pos)
		return t
	}

	t := &ast.TypeRef{P: pos}
	t.Qualifier, t.N = p.parseQualified()
	if p.at(lex.LT) {
		t.Args = p.parseTypeArgs()
	}
	t.E = p.endOf(pos)
	return t
}

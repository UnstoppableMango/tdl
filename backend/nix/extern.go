package nix

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/unstoppablemango/tdl/backend/internal/emit"
	"github.com/unstoppablemango/tdl/backend/internal/ts"
	"github.com/unstoppablemango/tdl/ir"
)

// pathLiteral is what a Nix path literal may hold.
var pathLiteral = regexp.MustCompile(`^\.\.?/[A-Za-z0-9._+/-]+$`)

// file is the path of the file generated for pkg under its block's out,
// from the block's directives: its file directive, or the package's path.
func (g *generator) file(pkg string, block []*ir.Directive) string {
	if f, ok := g.Text(block, "file"); ok {
		return f
	}
	if pkg == "" {
		return "model.nix"
	}
	return strings.ReplaceAll(pkg, ".", "/") + ".nix"
}

// extern is an extern's option type: the expression its foreign
// directive names, or else the attribute its dependency's file binds,
// imported by a path relative to this file.
func (g *generator) extern(r *emit.Ref) (string, error) {
	x := r.Extern
	if expr, ok := g.Text(x.GetDirectives(), "foreign"); ok {
		if len(r.Args) == 0 {
			return expr, nil
		}
		return g.apply(arg(expr), r.Args)
	}
	for _, dep := range g.Model.GetImports() {
		if dep.GetPackage() != x.GetPackage() {
			continue
		}
		depOut, ok := g.Find(dep.GetDirectives(), ts.OutDirective)
		if !ok {
			return "", emit.Unsupported(r.Pos, "%s is declared in another package with no %s target block placing its file by out", x.GetName(), Name)
		}
		rootOut, ok := g.Block(ts.OutDirective)
		if !ok {
			return "", emit.Unsupported(r.Pos, "%s is generated into a dependency's out directory, and this target block has no out directive to import it from", x.GetName())
		}
		from := filepath.Dir(filepath.Join(ts.Placed(rootOut), g.path))
		rel, err := filepath.Rel(from, filepath.Join(ts.Placed(depOut), g.file(dep.GetPackage(), dep.GetDirectives())))
		spec := filepath.ToSlash(rel)
		if !strings.HasPrefix(spec, "../") {
			spec = "./" + spec
		}
		if err != nil || !pathLiteral.MatchString(spec) {
			return "", emit.Unsupported(r.Pos, "%s is generated in %s, which no Nix path literal relative to %s names", x.GetName(), ts.Placed(depOut), ts.Placed(rootOut))
		}
		name := emit.LastSegment(x.GetName())
		if n, ok := g.Find(x.GetDirectives(), "name"); ok {
			if n.GetPosition().GetFilename() != depOut.GetPosition().GetFilename() {
				return "", emit.Unsupported(r.Pos, "%s is renamed outside its own file, which binds it under its own name", x.GetName())
			}
			name = n.GetArgs()[0].GetText()
		}
		return g.apply("(import "+spec+" { inherit lib; })."+key(name), r.Args)
	}
	return "", emit.Unsupported(r.Pos, "%s is declared in a package this file does not import", x.GetName())
}

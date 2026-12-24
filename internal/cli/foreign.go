package cli

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/unstoppablemango/tdl/backend/golang"
	"github.com/unstoppablemango/tdl/backend/protobuf"
	"github.com/unstoppablemango/tdl/internal/analysis"
	"github.com/unstoppablemango/tdl/internal/config"
	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/internal/host"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// foreignReader reads a foreign import through its target's reverse
// backend, as `tdl import` does, dropping the warnings cfg allows.
type foreignReader struct {
	ctx   context.Context
	cfg   *config.Config
	allow []string
	// roots is the import root of each .proto file followed to, by
	// absolute path: the root of the file that imports it.
	roots map[string]string
}

func (r foreignReader) Read(target string, file *plugin.File) (*ir.Model, []*plugin.Diagnostic, error) {
	backend, err := gen.Resolve(target)
	if err != nil {
		return nil, nil, err
	}
	importer, ok := backend.(plugin.Importer)
	if !ok || !backend.Describe().Reverse {
		return nil, nil, fmt.Errorf("%s does not import", target)
	}
	allowed := slices.Concat(r.cfg.Allowed(target), r.allow)
	req := &plugin.ImportRequest{Target: target, Files: []*plugin.File{file}, AllowLossy: allowed}
	if target == protobuf.Name {
		if req.Imports, err = protoImports(r.protoRoot(file.GetPath()), file.GetContent()); err != nil {
			return nil, nil, err
		}
	}
	resp, err := importer.Import(r.ctx, req)
	if err != nil {
		return nil, nil, err
	}
	kept := host.Silence(resp.GetDiagnostics(), allowed)
	if host.Fatal(kept) {
		return nil, kept, nil
	}
	m, err := analysis.Imported(resp)
	return m, kept, err
}

// Follow resolves a stand-in's foreign directive: go's (importPath, Type)
// and protobuf's (file, full.Name).
func (r foreignReader) Follow(target, from string, d *ir.Directive) (string, string, error) {
	args := d.GetArgs()
	if len(args) != 2 {
		return "", "", nil
	}
	switch target {
	case golang.Name:
		return r.followGo(from, args[0].GetText(), args[1].GetText())
	case protobuf.Name:
		return r.followProto(from, args[0].GetText(), args[1].GetText())
	}
	return "", "", nil
}

// followGo finds the file of package pkg declaring typ through the go
// command, from the module of the file at from.
func (r foreignReader) followGo(from, pkg, typ string) (string, string, error) {
	dir, err := filepath.Abs(filepath.Dir(from))
	if err != nil {
		return "", "", err
	}
	cmd := exec.CommandContext(r.ctx, "go", "list", "-find", "-f", "{{.Dir}}{{range .GoFiles}}\n{{.}}{{end}}{{range .CgoFiles}}\n{{.}}{{end}}", pkg)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("go list %s: %w\n%s", pkg, err, strings.TrimSpace(stderr.String()))
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for _, name := range lines[1:] {
		file := filepath.Join(lines[0], name)
		found, err := declares(file, typ)
		if err != nil {
			return "", "", err
		}
		if found {
			rel, err := filepath.Rel(dir, file)
			return filepath.ToSlash(rel), typ, err
		}
	}
	return "", "", fmt.Errorf("package %s declares no type %s", pkg, typ)
}

// declares reports whether the Go file declares the type name.
func declares(file, name string) (bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	for _, decl := range f.Decls {
		if g, ok := decl.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			for _, spec := range g.Specs {
				if spec.(*ast.TypeSpec).Name.Name == name {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// protoRoot is the directory a .proto file's imports resolve from: its
// importer's for a file followed to, or else as buf resolves them, the
// nearest directory above it holding a buf.yaml, or the module path in it
// holding the file, or else the file's own directory.
func (r foreignReader) protoRoot(file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		return filepath.Dir(file)
	}
	if root, ok := r.roots[abs]; ok {
		return root
	}
	for dir := filepath.Dir(abs); filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
		data, err := os.ReadFile(filepath.Join(dir, "buf.yaml"))
		if err != nil {
			continue
		}
		var buf struct{ Modules []struct{ Path string } }
		_ = yaml.Unmarshal(data, &buf)
		for _, m := range buf.Modules {
			if mod := filepath.Join(dir, m.Path); strings.HasPrefix(abs, mod+string(filepath.Separator)) {
				return mod
			}
		}
		if len(buf.Modules) == 0 {
			return dir
		}
		break
	}
	return filepath.Dir(abs)
}

var (
	protoComment = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	protoImport  = regexp.MustCompile(`(?m)^\s*import\s+(?:(?:public|weak|option)\s+)?["']([^"']+)["']\s*;`)
)

// compiledIn reports whether an import names a file the protobuf reader
// compiles in, when the root does not hold it: a well-known type, or tdl's
// annotations.
func compiledIn(path string) bool {
	return strings.HasPrefix(path, "google/protobuf/") || path == "tdl/annotations.proto"
}

// protoImports reads every file src imports, transitively, from root.
func protoImports(root string, src []byte) ([]*plugin.File, error) {
	var files []*plugin.File
	seen := map[string]bool{}
	var walk func(src []byte) error
	walk = func(src []byte) error {
		for _, m := range protoImport.FindAllSubmatch(protoComment.ReplaceAll(src, nil), -1) {
			path := string(m[1])
			if seen[path] {
				continue
			}
			seen[path] = true
			data, err := os.ReadFile(filepath.Join(root, path))
			if os.IsNotExist(err) && compiledIn(path) {
				continue
			}
			if err != nil {
				return fmt.Errorf("import %q: %w", path, err)
			}
			files = append(files, &plugin.File{Path: path, Content: data})
			if err := walk(data); err != nil {
				return err
			}
		}
		return nil
	}
	return files, walk(src)
}

// followProto names the file declaring full under the import root of the
// file at from, which becomes that file's root too. A file the reader
// compiles in that the root does not hold is not followed.
func (r foreignReader) followProto(from, file, full string) (string, string, error) {
	root := r.protoRoot(from)
	path := filepath.Join(root, file)
	if _, err := os.Stat(path); os.IsNotExist(err) && compiledIn(file) {
		return "", "", nil
	}
	r.roots[path] = root
	dir, err := filepath.Abs(filepath.Dir(from))
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(dir, path)
	return filepath.ToSlash(rel), full[strings.LastIndex(full, ".")+1:], err
}

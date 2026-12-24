package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/internal/tooltest"
)

// Each case under testdata/foreign checks its source.tdl, which imports a
// file in a target language: it passes, or fails with an error containing
// its error.golden. A case holding a go.mod needs go.
func TestCheckForeignImports(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join("..", "..", "testdata", "foreign", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases: %v", err)
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				tooltest.Require(t, "go")
				// A nix build sets -mod=vendor, which the case's module has no
				// vendor directory for.
				t.Setenv("GOFLAGS", "-mod=mod")
			}
			_, errOut, err := run(t, newCheckCmd(), filepath.Join(dir, "source.tdl"))
			want, rerr := os.ReadFile(filepath.Join(dir, "error.golden"))
			if rerr != nil && !os.IsNotExist(rerr) {
				t.Fatal(rerr)
			}
			switch {
			case rerr != nil && err != nil:
				t.Fatalf("check: %v\n%s", err, errOut)
			case rerr == nil && err == nil:
				t.Fatalf("check passed, want an error containing %q", want)
			case rerr == nil && !strings.Contains(errOut, strings.TrimSpace(string(want))):
				t.Errorf("check reported\n%s\nwant it to contain %q", errOut, want)
			}
		})
	}
}

// --allow-lossy silences a reader warning as tdl.toml does.
func TestCheckForeignAllowLossy(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "foreign", "lossy", "source.tdl")
	if _, errOut, err := run(t, newCheckCmd(), "--allow-lossy", "lossy.unsupported", path); err != nil {
		t.Fatalf("check: %v\n%s", err, errOut)
	}
}

// A .proto file's imports are read in every spelling, and never from a
// comment.
func TestProtoImports(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"a.proto": "", "b.proto": "", "c.proto": ""})
	src := "import \"a.proto\";\nimport public 'b.proto';\nimport option \"c.proto\";\n/* import \"gone.proto\"; */\nimport \"google/protobuf/any.proto\";\n"
	files, err := protoImports(root, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		got = append(got, f.GetPath())
	}
	if want := []string{"a.proto", "b.proto", "c.proto"}; !slices.Equal(got, want) {
		t.Errorf("imports = %v, want %v", got, want)
	}
}

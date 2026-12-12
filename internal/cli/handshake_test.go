package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/unstoppablemango/tdl/internal/gen"
	"github.com/unstoppablemango/tdl/internal/tooltest"
)

// stubSource appends a byte to $TDL_STUB_STARTS each time it starts. As
// tdl-gen-broke it writes to stderr and exits before answering; otherwise
// it answers the handshake and one request.
const stubSource = `package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/unstoppablemango/tdl/plugin"
)

func main() {
	if f, err := os.OpenFile(os.Getenv("TDL_STUB_STARTS"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		_, _ = f.WriteString("x")
		_ = f.Close()
	}
	if strings.Contains(filepath.Base(os.Args[0]), "broke") {
		os.Stderr.WriteString("the stub fell over\n")
		os.Exit(3)
	}
	conn := plugin.NewConn(os.Stdin, os.Stdout)
	var hello plugin.Handshake
	if err := conn.Recv(&hello); err != nil {
		os.Exit(1)
	}
	_ = conn.Send(&plugin.HandshakeReply{Accepted: true, Name: hello.GetTarget()})
	_ = conn.Recv(&plugin.Request{})
	_ = conn.Send(&plugin.Response{Files: []*plugin.File{{Path: "stub.txt"}}})
}
`

// stubPlugins builds stubSource as tdl-gen-stub and tdl-gen-broke, puts
// them on PATH, and returns the file counting their starts.
func stubPlugins(t *testing.T) string {
	t.Helper()
	goBin := tooltest.Require(t, "go")
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	if err := os.WriteFile(src, []byte(stubSource), 0o644); err != nil {
		t.Fatal(err)
	}
	ext := map[bool]string{true: ".exe"}[runtime.GOOS == "windows"]
	for _, name := range []string{"stub", "broke"} {
		bin := filepath.Join(dir, gen.CommandPrefix+name+ext)
		if out, err := exec.Command(goBin, "build", "-o", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("building the stub plugin: %v\n%s", err, out)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	starts := filepath.Join(dir, "starts")
	t.Setenv("TDL_STUB_STARTS", starts)
	return starts
}

func starts(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(b)
}

// One target starts its plugin twice: once to shake hands, once to
// generate.
func TestGenStartsAPluginTwice(t *testing.T) {
	count := stubPlugins(t)
	path := filepath.Join(t.TempDir(), "m.tdl")
	writeFiles(t, filepath.Dir(path), map[string]string{"m.tdl": "package shop\n\ntarget stub for shop {\n}\n"})

	if _, errOut, err := run(t, newGenCmd(), "-o", t.TempDir(), path); err != nil {
		t.Fatalf("gen: %v\n%s", err, errOut)
	}
	if got := starts(t, count); got != 2 {
		t.Errorf("the plugin started %d times, want 2", got)
	}
}

// A plugin that stops during the handshake fails gen, import, and request
// alike with its stderr, and gen warns about none of its directives.
func TestHandshakeFailureIsReportedOnce(t *testing.T) {
	stubPlugins(t)
	path := filepath.Join(t.TempDir(), "m.tdl")
	writeFiles(t, filepath.Dir(path), map[string]string{"m.tdl": "package shop\n\ntarget broke for shop {\n  file(\"x\")\n}\n"})

	for _, c := range []struct {
		cmd  func() *cobra.Command
		args []string
	}{
		{newGenCmd, []string{"-o", t.TempDir(), path}},
		{newImportCmd, []string{"--from", "broke", path}},
		{newRequestCmd, []string{"--target", "broke", path}},
	} {
		t.Run(c.cmd().Name(), func(t *testing.T) {
			_, errOut, err := run(t, c.cmd(), c.args...)
			if err == nil {
				t.Fatal("a plugin that exited 3 was treated as success")
			}
			// gen prints a file's error and returns a count.
			if got := err.Error() + errOut; !strings.Contains(got, "broke stopped before answering") || !strings.Contains(got, "the stub fell over") {
				t.Errorf("got %v\n%s\nwant the plugin stopping, with its stderr", err, errOut)
			}
			if strings.Contains(errOut, "does not declare") {
				t.Errorf("stderr warns about directives: %s", errOut)
			}
		})
	}
}

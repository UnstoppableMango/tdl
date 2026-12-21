package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/unstoppablemango/tdl/skills"
)

func skillList(t *testing.T) []skills.Skill {
	t.Helper()
	list, err := skills.List()
	if err != nil || len(list) == 0 {
		t.Fatalf("skills.List() = %v, %v", list, err)
	}
	return list
}

// installSkills runs tdl skills install in dir.
func installSkills(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	t.Chdir(dir)
	out, _, err := run(t, newRootCmd(), append([]string{"skills", "install"}, args...)...)
	return out, err
}

// assertInstalled holds every skill under parent to the embedded files
// byte for byte, plus its marker.
func assertInstalled(t *testing.T, parent string) {
	t.Helper()
	for _, s := range skillList(t) {
		dest := filepath.Join(parent, s.Name)
		if got, err := os.ReadFile(filepath.Join(dest, skillMarker)); err != nil || string(got) != toolVersion+"\n" {
			t.Errorf("%s marker = %q, %v", dest, got, err)
		}
		err := fs.WalkDir(skills.FS, s.Name, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			want, _ := fs.ReadFile(skills.FS, p)
			if got, err := os.ReadFile(filepath.Join(parent, filepath.FromSlash(p))); err != nil || string(got) != string(want) {
				t.Errorf("%s differs from the embedded file: %v", p, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSkillsList(t *testing.T) {
	out, _, err := run(t, newRootCmd(), "skills", "list")
	if err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	for _, s := range skillList(t) {
		want.WriteString(s.Name + "\t" + s.Description + "\n")
	}
	if out != want.String() {
		t.Errorf("list printed %q, want %q", out, want.String())
	}
}

// In a repository, install writes both agents' folders at its root.
func TestSkillsInstallAtGitRoot(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := installSkills(t, sub)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".claude/skills", ".agents/skills"} {
		parent := filepath.Join(root, filepath.FromSlash(rel))
		assertInstalled(t, parent)
		if !strings.Contains(out, filepath.Join(parent, skillList(t)[0].Name)) {
			t.Errorf("output %q does not name %s", out, parent)
		}
	}
	if _, err := os.Stat(filepath.Join(sub, ".claude")); err == nil {
		t.Error("install wrote in the current directory, not the git root")
	}
}

// Each flag writes only where it says.
func TestSkillsInstallWhere(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string // relative to the project, or ~ for the home directory
	}{
		{"agent", []string{"--agent", "claude"}, ".claude/skills"},
		{"global", []string{"--global", "--agent", "agents"}, "~/.agents/skills"},
		{"dir", []string{"--dir", "out"}, "out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, home := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			if _, err := installSkills(t, project, tc.args...); err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(project, filepath.FromSlash(tc.want))
			if rest, ok := strings.CutPrefix(tc.want, "~/"); ok {
				want = filepath.Join(home, filepath.FromSlash(rest))
			}
			assertInstalled(t, want)
			for _, base := range []string{project, home} {
				entries, _ := os.ReadDir(base)
				for _, e := range entries {
					if p := filepath.Join(base, e.Name()); !strings.HasPrefix(want, p) {
						t.Errorf("install also wrote %s", p)
					}
				}
			}
		})
	}
}

func TestSkillsInstallReplacesOnlyItsOwn(t *testing.T) {
	project := t.TempDir()
	name := skillList(t)[0].Name
	parent := filepath.Join(project, "out")
	if _, err := installSkills(t, project, "--dir", "out"); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(parent, name, "stale.md")
	sibling := filepath.Join(parent, "other", "SKILL.md")
	for _, p := range []string{stale, sibling} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := installSkills(t, project, "--dir", "out"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("reinstalling left a stale file")
	}

	if err := os.Remove(filepath.Join(parent, name, skillMarker)); err != nil {
		t.Fatal(err)
	}
	if _, err := installSkills(t, project, "--dir", "out"); err == nil || !strings.Contains(err.Error(), filepath.Join("out", name)) {
		t.Errorf("an unmarked folder: err = %v, want one naming it", err)
	}
	if _, err := installSkills(t, project, "--dir", "out", "--force"); err != nil {
		t.Fatal(err)
	}
	assertInstalled(t, parent)
	if _, err := os.Stat(sibling); err != nil {
		t.Errorf("install touched a sibling skill: %v", err)
	}
}

func TestSkillsInstallErrorsWriteNothing(t *testing.T) {
	for _, args := range [][]string{
		{skillList(t)[0].Name, "missing"},
		{"--dir", "out", "--global"},
		{"--dir", "out", "--agent", "claude"},
		{"--agent", "copilot"},
	} {
		project := t.TempDir()
		if _, err := installSkills(t, project, args...); err == nil {
			t.Errorf("%v succeeded", args)
		}
		if entries, _ := os.ReadDir(project); len(entries) > 0 {
			t.Errorf("%v wrote %v", args, entries)
		}
	}
}

func TestCompleteSkills(t *testing.T) {
	list := skillList(t)
	c := complete(t, "skills", "install", "")
	var names []string
	for _, s := range list {
		names = append(names, s.Name)
		if c.descs[s.Name] != s.Description {
			t.Errorf("%s described %q", s.Name, c.descs[s.Name])
		}
	}
	if !slices.Equal(c.values, names) {
		t.Errorf("values = %v, want %v", c.values, names)
	}
	if c := complete(t, "skills", "install", list[0].Name, ""); slices.Contains(c.values, list[0].Name) {
		t.Errorf("a named skill is offered again: %v", c.values)
	}
	if c := complete(t, "skills", "install", "--agent", ""); !slices.Equal(sorted(c.values), []string{"agents", "all", "claude"}) {
		t.Errorf("--agent: %v", c.values)
	}
}

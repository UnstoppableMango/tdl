package cli

import (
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

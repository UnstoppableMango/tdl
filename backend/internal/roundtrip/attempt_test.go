package roundtrip

import (
	"testing"

	"github.com/unstoppablemango/tdl/internal/gen/echo"
)

// TestAttemptChecksDirectives: a directive the host refuses fails the
// attempt, as it fails `tdl gen`, though echo itself ignores it.
func TestAttemptChecksDirectives(t *testing.T) {
	model := lower(t, "post.tdl", "package p\n\nprimitive string\n\ntype V {\n  a: string\n}\n\ntarget echo for p {\n  post\n}\n")
	if _, err := attempt(Target{Backend: echo.Backend{}}, model); err == nil {
		t.Fatal("attempt accepted post with no arguments")
	}
}

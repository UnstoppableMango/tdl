package gen

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/unstoppablemango/tdl/internal/output"
	"github.com/unstoppablemango/tdl/ir"
	"github.com/unstoppablemango/tdl/plugin"
)

// RequestHash is the hash a nondeterministic backend's output is reused
// under (docs/adr/0002-host-reuses-nondeterministic-output.md). It covers
// everything the backend reads but what varies with where tdl runs:
// positions, the output path, and whether this is a dry run.
func RequestHash(req *plugin.Request) (string, error) {
	req = proto.CloneOf(req)
	req.Out = ""
	req.DryRun = false
	ir.ClearPositions(req)
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("hashing the request: %w", err)
	}
	return output.Digest(b), nil
}

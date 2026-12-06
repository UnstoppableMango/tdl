// Command tdl-gen-java is the Java backend as a plugin.
// It serves the backend value the built-in registry holds.
package main

import (
	"fmt"
	"os"

	"github.com/unstoppablemango/tdl/backend/java"
	"github.com/unstoppablemango/tdl/plugin"
)

func main() {
	if err := plugin.Serve(java.Backend{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

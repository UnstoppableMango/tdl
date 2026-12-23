// Package docs embeds the specification and its grammar, which the skill
// library copies into its references.
package docs

import _ "embed"

// Spec is docs/spec.md.
//
//go:embed spec.md
var Spec string

// Grammar is docs/grammar.ebnf, which the specification links to.
//
//go:embed grammar.ebnf
var Grammar string

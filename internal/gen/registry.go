// Package gen is the compiler side of the plugin protocol: which backends
// exist, how a request is built, and what happens to the files that come
// back.
//
// The `plugin` package is the surface a backend author sees.
package gen

import (
	"context"
	"maps"
	"slices"

	"github.com/unstoppablemango/tdl/backend/debug"
	"github.com/unstoppablemango/tdl/backend/golang"
	"github.com/unstoppablemango/tdl/backend/graphql"
	"github.com/unstoppablemango/tdl/backend/haskell"
	"github.com/unstoppablemango/tdl/backend/java"
	"github.com/unstoppablemango/tdl/backend/jsonschema"
	"github.com/unstoppablemango/tdl/backend/likec4"
	"github.com/unstoppablemango/tdl/backend/nix"
	"github.com/unstoppablemango/tdl/backend/openapi"
	"github.com/unstoppablemango/tdl/backend/protobuf"
	"github.com/unstoppablemango/tdl/backend/salesforce"
	"github.com/unstoppablemango/tdl/backend/smithy"
	"github.com/unstoppablemango/tdl/backend/thrift"
	"github.com/unstoppablemango/tdl/backend/typescript"
	"github.com/unstoppablemango/tdl/backend/zod"
	"github.com/unstoppablemango/tdl/plugin"
)

// builtin maps a target name to a backend compiled into tdl. Any other
// name resolves to tdl-gen-<name> on PATH; see docs/architecture/plugins.md.
var builtin = map[string]plugin.Backend{
	java.Name:       java.Backend{},
	debug.Name:      debug.Backend{},
	golang.Name:     golang.Backend{},
	graphql.Name:    graphql.Backend{},
	haskell.Name:    haskell.Backend{},
	jsonschema.Name: jsonschema.Backend{},
	likec4.Name:     likec4.Backend{},
	nix.Name:        nix.Backend{},
	openapi.Name:    openapi.Backend{},
	protobuf.Name:   protobuf.Backend{},
	salesforce.Name: salesforce.Backend{},
	smithy.Name:     smithy.Backend{},
	thrift.Name:     thrift.Backend{},
	typescript.Name: typescript.Backend{},
	zod.Name:        zod.Backend{},
}

// Builtin returns the backend compiled in under name.
func Builtin(name string) (plugin.Backend, bool) {
	b, ok := builtin[name]
	return b, ok
}

// Open returns the backend serving a target: the compiled-in one if there
// is one, otherwise tdl-gen-<name> on PATH, which has shaken hands once by
// the time Open returns, so a failed handshake is the error. A built-in
// name cannot be shadowed from PATH.
//
// Under watch, a plugin that declared reuse is held open across requests
// and restarted when its binary changes; the backend is then an
// [io.Closer] that stops it.
func Open(ctx context.Context, name string, watching bool) (plugin.Backend, error) {
	if b, ok := Builtin(name); ok {
		return b, nil
	}
	if !watching {
		sub, err := Find(name)
		if err != nil {
			return nil, err
		}
		return sub, nil
	}
	session, err := Hold(ctx, name)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// Resolve is Open without watch.
func Resolve(name string) (plugin.Backend, error) {
	return Open(context.Background(), name, false)
}

// BuiltinNames lists the compiled-in backends, sorted.
func BuiltinNames() []string {
	return slices.Sorted(maps.Keys(builtin))
}

// ReverseNames lists the compiled-in backends that import, sorted.
func ReverseNames() []string {
	var names []string
	for _, name := range BuiltinNames() {
		if _, ok := builtin[name].(plugin.Importer); ok && builtin[name].Describe().Reverse {
			names = append(names, name)
		}
	}
	return names
}

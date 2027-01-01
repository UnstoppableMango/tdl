#!/bin/sh
# Generates the Blood SDK's protocol types from proto/. bproto reads
# proto3 alone, and proto/ is edition 2024 with implicit presence: the same
# wire format, once explicit presence is written `optional`.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
files="tdl/ir/v1/ir.proto tdl/plugin/v1/plugin.proto"
for f in $files; do
	mkdir -p "$tmp/$(dirname "$f")"
	sed -E \
		-e 's/^edition = "2024";/syntax = "proto3";/' \
		-e '/go_features\.proto|^option features/d' \
		-e 's/^( *)([A-Za-z0-9_.]+ [a-z0-9_]+ = [0-9]+) \[features\.field_presence = EXPLICIT\];/\1optional \2;/' \
		-e 's/^( *)reserved ([a-z_]+);/\1reserved "\2";/' \
		"proto/$f" >"$tmp/$f"
	if grep -n 'features\.' "$tmp/$f"; then
		echo "$0: proto/$f uses a feature this script cannot rewrite as proto3" >&2
		exit 1
	fi
done
# shellcheck disable=SC2086 # one argument per file
bproto generate --out blood/plugin/generated --proto-path "$tmp" $files

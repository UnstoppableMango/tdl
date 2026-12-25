{ runCommand, tdl }:
target: tools: script:
runCommand "tdl-gen-${target}" { nativeBuildInputs = [ tdl ] ++ tools; } ''
  export HOME=$TMPDIR
  cp ${../../../testdata/gen/smoke/source.tdl} source.tdl
  tdl gen --target ${target} -o out source.tdl
  ${script}
  touch $out
''

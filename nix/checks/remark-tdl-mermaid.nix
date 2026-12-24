# The remark plugin's tests, under node and bun, against the packaged
# tdl, which carries tdl-gen-mermaid beside it.
{ pkgs, jsTested }:
jsTested.overrideAttrs (old: {
  pname = "remark-tdl-mermaid";
  nativeBuildInputs = old.nativeBuildInputs ++ [ pkgs.bun ];
  checkPhase = ''
    runHook preCheck
    export TDL=${pkgs.lib.getExe pkgs.tdl} HOME=$TMPDIR
    node --test 'remark-tdl-mermaid/dist/test/**/*.test.js'
    (cd remark-tdl-mermaid && bun test ./dist/test)
    runHook postCheck
  '';
})

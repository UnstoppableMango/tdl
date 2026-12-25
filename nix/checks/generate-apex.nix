# make apex leaves no diff: ANTLR regenerates the Apex parser from
# the grammar beside it, and the result must be what is committed.
{ pkgs }:
pkgs.runCommand "tdl-generate-apex"
  {
    nativeBuildInputs = [
      pkgs.antlr4
      pkgs.gnumake
      pkgs.go_1_27 # ANTLR formats its Go output with gofmt
    ];
    src = pkgs.lib.fileset.toSource {
      root = ../../backend/salesforce/internal/apex;
      fileset = pkgs.lib.fileset.unions [
        ../../backend/salesforce/internal/apex/Makefile
        ../../backend/salesforce/internal/apex/grammar
        ../../backend/salesforce/internal/apex/apex_lexer.go
        ../../backend/salesforce/internal/apex/apex_parser.go
      ];
    };
  }
  ''
    cp -r $src work
    chmod -R u+w work
    make -B -C work
    diff -r $src work
    touch $out
  ''

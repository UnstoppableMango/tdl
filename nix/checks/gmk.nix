# Loads the make functions into GNU make and lists a model with them,
# from a subdirectory so paths are relative to the loading makefile.
{ pkgs }:
pkgs.runCommand "tdl-gmk"
  {
    nativeBuildInputs = [ pkgs.gnumake ];
  }
  ''
    mkdir -p project/model/sub project/shim
    cd project
    printf 'package shop\nimport "../shim/type.tdl" as _\n' > model/order.tdl
    echo 'package shop' > model/sub/money.tdl
    echo 'package shim' > shim/type.tdl
    printf 'load ${pkgs.tdl-gmk}/lib/tdl.so\nfiles := $(tdl-files model)\nimports := $(tdl-imports model/order.tdl)\nall: ; @echo "$(files)|$(imports)"\n' > Makefile
    got=$(cd model && make -s -f ../Makefile)
    want='model/order.tdl model/sub/money.tdl|model/order.tdl shim/type.tdl'
    if [ "$got" != "$want" ]; then
      echo "got:  $got" >&2
      echo "want: $want" >&2
      exit 1
    fi
    touch $out
  ''

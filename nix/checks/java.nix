{
  runCommand,
  jdk21,
  jspecify,
  tdl,
}:
runCommand "tdl-gen-java"
  {
    nativeBuildInputs = [
      jdk21
      tdl
    ];
  }
  ''
    cp ${../../testdata/gen/smoke/source.tdl} source.tdl
    tdl gen --target java -o java source.tdl
    mkdir classes
    find java -name '*.java' -print0 |
      xargs -0 javac --release 21 -Xlint:all -Werror -cp ${jspecify} -d classes
    touch $out
  ''

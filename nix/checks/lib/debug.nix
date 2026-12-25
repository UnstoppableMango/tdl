{ runCommand, tdl }:
lang: port:
runCommand "tdl-gen-${lang}-debug"
  {
    nativeBuildInputs = [
      tdl
      port
    ];
  }
  ''
    export HOME=$TMPDIR DOTNET_CLI_TELEMETRY_OPTOUT=1
    cp ${../../../testdata/plugin/catalog.tdl} go.tdl
    sed 's/^target debug /target ${lang}_debug /' go.tdl > ${lang}.tdl
    tdl gen -o go go.tdl 2> go.err
    tdl gen -o ${lang} ${lang}.tdl 2> ${lang}.err
    sed -i 's/^target ${lang}_debug$/target debug/' ${lang}/model.txt
    diff go/model.txt ${lang}/model.txt
    # The warnings too, with the file and target names swapped back.
    sed -i 's/^${lang}\.tdl:/go.tdl:/; s/${lang}_debug does not/debug does not/' ${lang}.err
    diff go.err ${lang}.err
    touch $out
  ''

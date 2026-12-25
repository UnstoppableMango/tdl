# Builds the csharp plugin's files with every warning an error and the SDK's
# analyzers, which the plugin's own tests do not run. The project references
# nothing but the framework, so it restores nothing from NuGet.
{ smokeCheck, dotnet-sdk }:
smokeCheck "csharp" [ dotnet-sdk ] ''
  export DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1 DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1
  cp ${../../testdata/csharp/check.csproj} out/check.csproj
  dotnet build out/check.csproj
''

# Checks the jsonschema backend's document against its metaschema, with a
# second implementation beside the one its tests use.
{ smokeCheck, check-jsonschema }:
smokeCheck "jsonschema" [ check-jsonschema ] "check-jsonschema --check-metaschema out/*.schema.json"

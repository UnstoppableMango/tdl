# Validates the smithy backend's output with the Smithy CLI, since no Go
# library can.
{ smokeCheck, smithy-cli }:
smokeCheck "smithy" [ smithy-cli ] "smithy validate --quiet --no-config out/*.smithy"

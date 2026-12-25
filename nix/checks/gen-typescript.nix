# Type checks the typescript backend's output with tsc --strict.
{ smokeCheck, typescript }:
smokeCheck "typescript" [ typescript ] "tsc --noEmit --strict out/*.ts"

# Type checks the zod backend's module against the oldest zod it supports, and
# loads it under node, which fails if a schema reads a const before it is
# initialized.
{
  smokeCheck,
  nodejs,
  typescript,
  zod,
}:
smokeCheck "zod" [ nodejs typescript ] ''
  cd out
  ln -s ${zod}/lib/node_modules node_modules
  echo '{"type": "module"}' > package.json
  tsc --strict --exactOptionalPropertyTypes \
    --module nodenext --moduleResolution nodenext --target es2022 *.zod.ts
  node --input-type=module \
    -e 'const m = await import("./smoke.zod.js"); m.Payment.parse({ kind: "Cash" });'
''

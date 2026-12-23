// tsc runs this from the package's directory for each project naming the
// mapper, and it runs tdl-gen-typescript from @unmango/tdl's platform package.
require("@unmango/tdl/resolve").run("tdl-gen-typescript", process.argv.slice(2));

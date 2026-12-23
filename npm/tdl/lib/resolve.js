// Finds a binary in the platform package npm installed beside @unmango/tdl,
// as esbuild finds its own, and runs it. Exported for
// @unmango/tdl-typescript and @unmango/remark-tdl-mermaid.

const { spawnSync } = require("node:child_process");
const path = require("node:path");

// process.platform and process.arch to the package carrying their binaries.
// nix/npm.nix writes one package per entry, and @unmango/tdl's
// optionalDependencies name each.
const packages = {
	"darwin arm64": "@unmango/tdl-darwin-arm64",
	"darwin x64": "@unmango/tdl-darwin-x64",
	"linux arm64": "@unmango/tdl-linux-arm64",
	"linux x64": "@unmango/tdl-linux-x64",
	"win32 arm64": "@unmango/tdl-win32-arm64",
	"win32 x64": "@unmango/tdl-win32-x64",
};

// packageFor names the platform package for a platform and an arch, or
// throws when none is shipped.
function packageFor(platform, arch) {
	const key = `${platform} ${arch}`;
	const pkg = packages[key];
	if (!pkg) {
		throw new Error(
			`@unmango/tdl has no binaries for ${key}; it ships ${Object.keys(packages).join(", ")}. ` +
				"Install with Nix, or build with go install github.com/unstoppablemango/tdl/cmd/tdl@latest.",
		);
	}
	return pkg;
}

// executable is a binary's file name on a platform: name.exe on Windows.
function executable(name, platform) {
	return platform === "win32" ? `${name}.exe` : name;
}

function binaryPath(name) {
	const pkg = packageFor(process.platform, process.arch);
	let manifest;
	try {
		manifest = require.resolve(`${pkg}/package.json`);
	} catch {
		throw new Error(
			`${pkg} is not installed. It is an optional dependency of @unmango/tdl, so an install that ` +
				"skipped optional dependencies (--omit=optional, or a lock file written on another platform) leaves it out.",
		);
	}
	return path.join(path.dirname(manifest), "bin", executable(name, process.platform));
}

// run runs a binary with arguments and stdio passed through and exits with
// its status. The platform package's binaries come first on PATH, since tdl
// finds a plugin such as tdl-gen-mermaid there.
function run(name, args) {
	let bin;
	try {
		bin = binaryPath(name);
	} catch (err) {
		console.error(err.message);
		process.exit(1);
	}
	const env = { ...process.env, PATH: [path.dirname(bin), process.env.PATH].filter(Boolean).join(path.delimiter) };
	const result = spawnSync(bin, args, { stdio: "inherit", env });
	if (result.error) {
		console.error(`${bin}: ${result.error.message}`);
		process.exit(1);
	}
	if (result.signal) {
		process.kill(process.pid, result.signal);
	}
	process.exit(result.status ?? 1);
}

module.exports = { binaryPath, executable, packageFor, packages, run };

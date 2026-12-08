const {execFileSync} = require("node:child_process");
const {copyFileSync, mkdtempSync, readFileSync, readdirSync, rmSync} = require("node:fs");
const {tmpdir} = require("node:os");
const {join, resolve} = require("node:path");

const root = resolve(__dirname, "..");
const assets = join(root, "internal", "web");
const output = mkdtempSync(join(tmpdir(), "logp-frontend-"));
const check = process.argv.includes("--check");

try {
  for (const config of ["tsconfig.json", "workers/tsconfig.json"]) {
    execFileSync(process.execPath, [require.resolve("typescript/bin/tsc"),
      "-p", join(root, "frontend", config), "--outDir", output], {stdio: "inherit"});
  }
  const names = readdirSync(output).sort();
  if (check) {
    const installed = readdirSync(assets).filter(name => name.endsWith(".js")).sort();
    if (names.join("\n") !== installed.join("\n") ||
        names.some(name => !readFileSync(join(output, name)).equals(readFileSync(join(assets, name))))) {
      console.error("Embedded JavaScript is stale. Run npm --prefix browser run build:frontend.");
      process.exitCode = 1;
    } else {
      console.log("Embedded JavaScript matches the TypeScript build.");
    }
  } else {
    for (const name of names) copyFileSync(join(output, name), join(assets, name));
  }
} catch (error) {
  if (typeof error.status !== "number") throw error;
  process.exitCode = error.status;
} finally {
  rmSync(output, {recursive: true});
}

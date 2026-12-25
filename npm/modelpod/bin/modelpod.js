#!/usr/bin/env node
// Launcher for the modelpod binary.
//
// The binary ships in a platform-specific package (@modelpod/cli-<os>-<cpu>)
// installed via optionalDependencies. No install scripts run and nothing is
// downloaded at install time.
"use strict";

const { spawnSync } = require("node:child_process");

const PACKAGES = {
  "darwin arm64": "@modelpod/cli-darwin-arm64",
  "darwin x64": "@modelpod/cli-darwin-x64",
  "linux arm64": "@modelpod/cli-linux-arm64",
  "linux x64": "@modelpod/cli-linux-x64",
  "win32 arm64": "@modelpod/cli-win32-arm64",
  "win32 x64": "@modelpod/cli-win32-x64",
};

function binaryPath() {
  const pkg = PACKAGES[`${process.platform} ${process.arch}`];
  if (!pkg) {
    throw new Error(
      `modelpod has no prebuilt binary for ${process.platform}/${process.arch}. ` +
        "Download one from https://github.com/modelpod/cli/releases",
    );
  }
  const file = process.platform === "win32" ? "modelpod.exe" : "modelpod";
  try {
    return require.resolve(`${pkg}/bin/${file}`);
  } catch {
    throw new Error(
      `The package ${pkg} is not installed. It is an optional dependency of ` +
        "modelpod: reinstall without --omit=optional (or --no-optional).",
    );
  }
}

function main() {
  let bin;
  try {
    bin = binaryPath();
  } catch (err) {
    console.error(`modelpod: ${err.message}`);
    process.exit(1);
  }
  const result = spawnSync(bin, process.argv.slice(2), { stdio: "inherit" });
  if (result.error) {
    console.error(`modelpod: cannot run ${bin}: ${result.error.message}`);
    process.exit(1);
  }
  if (result.signal) {
    process.kill(process.pid, result.signal);
    return;
  }
  process.exit(result.status === null ? 1 : result.status);
}

main();

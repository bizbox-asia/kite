#!/usr/bin/env node
'use strict';

const { spawn } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

const PLATFORM_MAP = {
  'darwin:arm64': { pkg: '@bizbox/kite-mcp-darwin-arm64', bin: 'bin/kite-mcp' },
  'darwin:x64':   { pkg: '@bizbox/kite-mcp-darwin-x64',   bin: 'bin/kite-mcp' },
  'linux:arm64':  { pkg: '@bizbox/kite-mcp-linux-arm64',  bin: 'bin/kite-mcp' },
  'linux:x64':    { pkg: '@bizbox/kite-mcp-linux-x64',    bin: 'bin/kite-mcp' },
  'win32:arm64':  { pkg: '@bizbox/kite-mcp-win32-arm64',  bin: 'bin/kite-mcp.exe' },
  'win32:x64':    { pkg: '@bizbox/kite-mcp-win32-x64',    bin: 'bin/kite-mcp.exe' },
};

function resolveBinary() {
  if (process.env.KITE_MCP_BIN && fs.existsSync(process.env.KITE_MCP_BIN)) {
    return process.env.KITE_MCP_BIN;
  }

  const key = `${process.platform}:${process.arch}`;
  const target = PLATFORM_MAP[key];
  if (!target) {
    process.stderr.write(
      `kite-mcp: unsupported platform ${process.platform}/${process.arch}.\n` +
      `Supported: ${Object.keys(PLATFORM_MAP).join(', ')}.\n`
    );
    process.exit(1);
  }

  try {
    const pkgJson = require.resolve(`${target.pkg}/package.json`);
    const binPath = path.join(path.dirname(pkgJson), target.bin);
    if (fs.existsSync(binPath)) {
      return binPath;
    }
  } catch {
    // Fall through to error message.
  }

  process.stderr.write(
    `kite-mcp: platform package ${target.pkg} is not installed.\n` +
    `Ensure optionalDependencies are enabled (do not pass --no-optional), or install via:\n` +
    `  go install github.com/bizbox-asia/kite/cmd/kite-mcp@latest\n`
  );
  process.exit(1);
}

const bin = resolveBinary();
const child = spawn(bin, process.argv.slice(2), { stdio: 'inherit' });

for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
  process.on(sig, () => {
    if (!child.killed) {
      child.kill(sig);
    }
  });
}

child.on('error', (err) => {
  process.stderr.write(`kite-mcp: failed to start binary (${bin}): ${err.message}\n`);
  process.exit(1);
});

child.on('exit', (code, signal) => {
  if (signal) {
    process.kill(process.pid, signal);
    return;
  }
  process.exit(code ?? 1);
});

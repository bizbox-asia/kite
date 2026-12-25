#!/usr/bin/env node
'use strict';

// Stages @bizbox-asia/kite-mcp and its 6 platform packages into dist/npm/
// from cross-compiled binaries in dist/<goos>-<goarch>/kite-mcp(.exe).
//
// Usage:
//   node scripts/pack_npm.mjs [--version 0.1.0] [--dist dist] [--out dist/npm]

import fs from 'node:fs';
import path from 'node:path';

const TARGETS = [
  { goos: 'linux',   goarch: 'amd64', npmOs: 'linux',  npmCpu: 'x64',   exe: '' },
  { goos: 'linux',   goarch: 'arm64', npmOs: 'linux',  npmCpu: 'arm64', exe: '' },
  { goos: 'darwin',  goarch: 'amd64', npmOs: 'darwin', npmCpu: 'x64',   exe: '' },
  { goos: 'darwin',  goarch: 'arm64', npmOs: 'darwin', npmCpu: 'arm64', exe: '' },
  { goos: 'windows', goarch: 'amd64', npmOs: 'win32',  npmCpu: 'x64',   exe: '.exe' },
  { goos: 'windows', goarch: 'arm64', npmOs: 'win32',  npmCpu: 'arm64', exe: '.exe' },
];

const args = process.argv.slice(2);
function getFlag(name, def) {
  const idx = args.indexOf(name);
  return idx >= 0 && idx + 1 < args.length ? args[idx + 1] : def;
}

const rootPkgPath = path.resolve('npm/kite-mcp/package.json');
const rootPkg = JSON.parse(fs.readFileSync(rootPkgPath, 'utf8'));
const version = getFlag('--version', rootPkg.version).replace(/^v/, '');
const distDir = path.resolve(getFlag('--dist', 'dist'));
const outDir = path.resolve(getFlag('--out', 'dist/npm'));

fs.rmSync(outDir, { recursive: true, force: true });
fs.mkdirSync(outDir, { recursive: true });

const optionalDeps = {};

for (const t of TARGETS) {
  const srcBin = path.join(distDir, `${t.goos}-${t.goarch}`, `kite-mcp${t.exe}`);
  if (!fs.existsSync(srcBin)) {
    throw new Error(`Missing cross-compiled binary: ${srcBin} (run 'make cross' first)`);
  }

  const pkgName = `@bizbox/kite-mcp-${t.npmOs}-${t.npmCpu}`;
  const pkgDirName = `kite-mcp-${t.npmOs}-${t.npmCpu}`;
  const pkgDir = path.join(outDir, pkgDirName);
  const binDir = path.join(pkgDir, 'bin');
  fs.mkdirSync(binDir, { recursive: true });

  const destBin = path.join(binDir, `kite-mcp${t.exe}`);
  fs.copyFileSync(srcBin, destBin);
  if (!t.exe) {
    fs.chmodSync(destBin, 0o755);
  }

  const pkgMeta = {
    name: pkgName,
    version,
    description: `Prebuilt kite-mcp binary for ${t.npmOs}/${t.npmCpu}.`,
    license: rootPkg.license,
    repository: rootPkg.repository,
    homepage: rootPkg.homepage,
    os: [t.npmOs],
    cpu: [t.npmCpu],
    files: ['bin/'],
    preferUnplugged: true,
    publishConfig: { access: 'public' },
  };
  fs.writeFileSync(path.join(pkgDir, 'package.json'), JSON.stringify(pkgMeta, null, 2) + '\n');
  optionalDeps[pkgName] = version;
}

const mainOut = path.join(outDir, 'kite-mcp');
fs.mkdirSync(path.join(mainOut, 'bin'), { recursive: true });
fs.copyFileSync(path.resolve('npm/kite-mcp/bin/kite-mcp.js'), path.join(mainOut, 'bin/kite-mcp.js'));
fs.chmodSync(path.join(mainOut, 'bin/kite-mcp.js'), 0o755);
fs.copyFileSync(path.resolve('npm/kite-mcp/README.md'), path.join(mainOut, 'README.md'));
fs.copyFileSync(path.resolve('LICENSE'), path.join(mainOut, 'LICENSE'));

const syncedRootPkg = { ...rootPkg, version, optionalDependencies: optionalDeps };
fs.writeFileSync(path.join(mainOut, 'package.json'), JSON.stringify(syncedRootPkg, null, 2) + '\n');

console.log(`Staged ${TARGETS.length + 1} npm packages (v${version}) in ${outDir}`);

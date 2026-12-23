#!/usr/bin/env node
'use strict'

const { spawn } = require('node:child_process')
const { createHash } = require('node:crypto')
const { readFileSync } = require('node:fs')
const { dirname, join } = require('node:path')
const { optionalDependencies, version } = require('../package.json')
const digests = require('./native-integrity.json')

const target = process.platform + '-' + process.arch
const name = 'subqcl-' + target

function fail(error, hint) {
  console.error(JSON.stringify({ error, target, version, hint }))
  process.exit(1)
}

if (optionalDependencies[name] !== version || !digests[target]) {
  fail('unsupported_platform', 'Supported platforms: ' + Object.keys(digests).join(', '))
}

// Resolve relative to this npm installation. Never run a PATH fallback or
// execute a JS entrypoint from the platform package.
let manifest
try {
  manifest = require.resolve(name + '/package.json')
} catch {
  fail('native_package_missing', 'Check registry availability and reinstall with --include=optional')
}

const exe = join(dirname(manifest), process.platform === 'win32' ? 'subqcl.exe' : 'subqcl')
try {
  const metadata = JSON.parse(readFileSync(manifest, 'utf8'))
  if (metadata.name !== name || metadata.version !== version) {
    fail('native_version_mismatch', 'Install the matching ' + name + '@' + version)
  }
  if (createHash('sha256').update(readFileSync(exe)).digest('hex') !== digests[target]) {
    fail('native_integrity_mismatch', 'Verify the package source before reinstalling')
  }
} catch {
  fail('native_package_invalid', 'Check the installed files for ' + name)
}
if (process.argv.length === 3 && process.argv[2] === '--version') {
  console.log(version)
  process.exit(0)
}

const child = spawn(exe, process.argv.slice(2), {
  stdio: 'inherit',
  env: { ...process.env, SUBQCL_LAUNCHER_PID: String(process.pid) },
  shell: false,
  windowsHide: true
})
for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
  process.on(signal, () => {
    if (child.pid && !child.killed) child.kill(signal)
  })
}
child.once('error', err => {
  console.error(JSON.stringify({ error: 'subqcl_start_failed', target, code: err.code }))
  process.exitCode = 1
})
child.once('exit', code => { process.exitCode = code ?? 1 })

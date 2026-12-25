import assert from 'node:assert/strict'
import { test } from 'node:test'
import { execFileSync, spawnSync } from 'node:child_process'
import path from 'node:path'
import fs from 'node:fs'
import os from 'node:os'

// Run only in the dedicated disposable Windows job. Never alter a developer's associations.
test('CC Switch discovery follows a real HKCU registration on hosted Windows', (t) => {
  assert.equal(process.platform, 'win32')
  assert.equal(process.env.RUNNER_ENVIRONMENT, 'github-hosted')
  const reg = path.join(process.env.SystemRoot, 'System32', 'reg.exe')
  const key = 'HKCU\\Software\\Classes\\ccswitch'
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'tok-host-'))
  t.after(() => fs.rmSync(home, { recursive: true, force: true }))
  const profile = path.join(home, '.codex')
  const env = {
    HOME: home,
    USERPROFILE: home,
    PATH: process.env.PATH,
    SystemRoot: process.env.SystemRoot,
    CODEX_HOME: profile.replace(/^[a-zA-Z]/, (v) =>
      v === v.toUpperCase() ? v.toLowerCase() : v.toUpperCase(),
    ),
  }
  const result = JSON.parse(
    execFileSync(process.execPath, ['bin/cli.cjs', 'install', '--client', 'codex'], {
      env,
      encoding: 'utf8',
    }),
  )
  assert.equal(result.mcp, 'handshake_and_read_verified')
  assert.ok(fs.existsSync(path.join(profile, 'config.toml')))
  const status = () =>
    JSON.parse(
      execFileSync(process.execPath, ['bin/cli.cjs', 'ccswitch', 'status'], {
        env: { ...process.env, HOME: home, USERPROFILE: home },
        encoding: 'utf8',
      }),
    )
  assert.equal(spawnSync(reg, ['query', key]).status, 1, 'refusing to replace an existing protocol')
  assert.equal(status().ccswitch_detected, false)
  execFileSync(reg, ['add', key, '/ve', '/d', 'URL:CC Switch Protocol', '/f'])
  try {
    assert.equal(status().ccswitch_handler, 'registered')
  } finally {
    execFileSync(reg, ['delete', key, '/f'])
  }
  assert.equal(status().ccswitch_detected, false)
})

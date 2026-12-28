// Run after release.py bundle. All registry requests are handled by the local fixture.
import test from 'node:test'
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'
import { createServer } from 'node:http'
import path from 'node:path'
import fs from 'node:fs'
import os from 'node:os'
import { fileURLToPath } from 'node:url'
const exec = promisify(execFile)
const root = fileURLToPath(new URL('../', import.meta.url))
const pkg = JSON.parse(fs.readFileSync(path.join(root, 'package.json')))
const tar = 'subqcl-' + pkg.version + '.tgz'
const bytes = fs.readFileSync(path.join(root, 'dist', pkg.version, tar))

test('fresh npm cache, exact upgrade from a fixture, MCP restart and offline rollback', async (t) => {
  const home = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'tok-e2e-')))
  t.after(() => fs.rmSync(home, { recursive: true, force: true }))
  const server = createServer((req, res) => {
    assert.equal(req.method, 'GET')
    assert.equal(req.headers.authorization, undefined)
    if (req.url === '/subqcl/-/' + tar) {
      res.setHeader('content-type', 'application/octet-stream')
      return res.end(bytes)
    }
    if (req.url !== '/subqcl') {
      res.statusCode = 404
      return res.end()
    }
    const dist = {
      tarball: base + '/subqcl/-/' + tar,
      integrity: 'sha512-' + createHash('sha512').update(bytes).digest('base64'),
    }
    res.setHeader('content-type', 'application/json')
    res.end(
      JSON.stringify({
        name: pkg.name,
        'dist-tags': { latest: pkg.version },
        versions: { [pkg.version]: { ...pkg, dist } },
      }),
    )
  })
  await new Promise((resolve, reject) => server.once('error', reject).listen(0, '127.0.0.1', resolve))
  t.after(() => server.close())
  const base = 'http://127.0.0.1:' + server.address().port
  const env = {
    HOME: home,
    USERPROFILE: home,
    PATH: process.env.PATH,
    npm_config_registry: base + '/',
    npm_config_cache: path.join(home, 'cache'),
    npm_config_ignore_scripts: 'true',
    npm_config_userconfig: os.devNull,
    npm_config_fetch_retries: '0',
    npm_config_audit: 'false',
    npm_config_fund: 'false',
  }
  const options = { cwd: home, env, timeout: 30000 }
  const cli = async (file, ...args) =>
    JSON.parse((await exec(process.execPath, [file, '--env', 'dev', ...args], options)).stdout)
  const original = await cli(path.join(root, 'test-dist/candidate.cjs'), 'install', '--client', 'workbuddy')
  assert.equal(original.version, '0.0.0')
  const old = original.executable
  const check = await cli(old, 'update', '--check', '--client', 'workbuddy')
  assert.equal(check.available, pkg.version)
  assert.equal(check.newer, true)
  assert.equal(fs.existsSync(env.npm_config_cache), false, 'update --check used the shared cache')
  const updated = await cli(old, 'update', '--client', 'workbuddy', '--version', pkg.version, '--confirm')
  assert.equal(updated.state, 'updated')
  assert.equal(fs.existsSync(env.npm_config_cache), false, 'update used the shared cache')
  const config = () =>
    JSON.parse(fs.readFileSync(path.join(home, '.workbuddy/mcp.json'))).mcpServers['tok-local-dev']
  const current = config().args[0]
  assert.notEqual(current, old)
  assert.equal((await cli(current, '--help')).version, pkg.version)
  const { stdout } = await exec(
    'npx',
    ['-y', '--ignore-scripts', 'subqcl@' + pkg.version, '--env', 'dev', 'install', '--client', 'workbuddy'],
    { ...options, env: { ...env, npm_config_cache: path.join(home, 'empty') } },
  )
  const r = JSON.parse(stdout)
  assert.equal(r.mcp, 'handshake_and_read_verified')
  assert.equal(r.changed, false)
  // Run the development B site's tarball command without a registry release.
  const direct = await exec(
    'npx',
    ['-y', '--ignore-scripts', base + '/subqcl/-/' + tar, '--env', 'subb', 'install', '--client', 'workbuddy'],
    { ...options, env: { ...env, npm_config_cache: path.join(home, 'subb-empty') } },
  )
  const subb = JSON.parse(direct.stdout)
  assert.equal(subb.mcp, 'handshake_and_read_verified')
  assert.equal(subb.server_name, 'tok-local-subb')
  assert.notEqual(subb.site, r.site)
  assert.equal(config().args[0], current)
  await exec(process.execPath, [subb.executable, 'uninstall', '--client', 'workbuddy', '--confirm', '--remove-skill'], options)
  const point = (await cli(current, 'backup', 'list')).backups.find(
    (x) => x.backup_id !== original.backup_id,
  )
  assert.equal((await cli(current, 'rollback', '--id', point.backup_id)).state, 'restored')
  assert.equal(config().args[0], old)
  assert.equal((await cli(old, '--help')).version, original.version)
})

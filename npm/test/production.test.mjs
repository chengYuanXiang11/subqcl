import { Client } from '@modelcontextprotocol/sdk/client/index.js'
import { StdioClientTransport } from '@modelcontextprotocol/sdk/client/stdio.js'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'
import { setTimeout as delay } from 'node:timers/promises'
import fs from 'node:fs'
import path from 'node:path'
import assert from 'node:assert/strict'
import test from 'node:test'
import { loopback } from './loopback.mjs'

test('production routing selects a healthy issuer and never forwards a session or write', async (t) => {
  const f = await loopback(t)
  // Route the two fixed hostnames to a real loopback TLS fixture only in this child.
  const shim = path.join(f.home, 'route.cjs')
  fs.writeFileSync(
    shim,
    `
 const send=global.fetch
 global.fetch=(url,opts)=>{
   const u=new URL(url)
   const region=u.origin==='https://token.autocoder.site'?'cn':u.origin==='https://tok.my'?'global':null
   if(!region||opts.redirect!=='error')throw Error("invalid production target")
   return send(process.env.SUBQCL_TEST_ORIGIN+u.pathname,{...opts,headers:{...opts.headers,'x-fixture-region':region}})
 }`,
  )
  const run = async (home, args, code = 0) => {
    const r = await promisify(execFile)(
      process.execPath,
      ['--require', shim, path.resolve('bin/cli.cjs'), ...args],
      { cwd: f.home, env: { ...f.env, HOME: home, USERPROFILE: home }, timeout: 12000 },
    ).then(
      (r) => ({ ...r, code: 0 }),
      (e) => e,
    )
    assert.equal(r.code, code, r.stderr.slice(0, 150))
    return JSON.parse(code ? r.stderr : r.stdout)
  }
  const cn = 'https://token.autocoder.site'
  const global = 'https://tok.my'
  await t.test(
    'install-only region survives a fresh WorkBuddy MCP process, without pinning a grant',
    async () => {
      const home = fs.mkdtempSync(path.join(f.home, 'install-only-'))
      const root = path.join(home, '.config', 'subqcl-js', 'prod')
      const install = ['--region', 'cn', 'install', '--client', 'workbuddy']
      f.mode('no-edge')
      assert.equal((await run(home, install)).site, cn)
      assert.equal((await run(home, install)).changed, false)
      assert.equal(fs.existsSync(path.join(root, 'origin.json')), false)
      assert.equal(f.traffic.length, 0)
      const registration = JSON.parse(fs.readFileSync(path.join(home, '.workbuddy', 'mcp.json'))).mcpServers[
        'tok-local'
      ]
      const session = new Client({ name: 'workbuddy', version: '1' })
      try {
        await session.connect(
          new StdioClientTransport({
            command: registration.command,
            args: ['--require', shim, ...registration.args],
            env: { ...f.env, HOME: home, USERPROFILE: home, TZ: 'America/Los_Angeles' },
            cwd: home,
          }),
        )
        const reply = await session.callTool({ name: 'login_start', arguments: {} })
        assert.equal(JSON.parse(reply.content[0].text).verification_uri, cn + '/devices')
      } finally {
        await session.close()
      }
      assert.deepEqual(
        f.traffic.map((x) => [x.region, x.method]),
        [
          ['cn', 'GET'],
          ['cn', 'POST'],
        ],
      )
      assert.equal(JSON.parse(fs.readFileSync(path.join(root, 'origin.json'))), cn)
      await run(home, ['--region', 'global', 'install', '--client', 'workbuddy'])
      assert.equal((await run(home, ['doctor', '--json'])).site, cn)
      assert.equal((await run(home, ['site', 'list'])).sites[0].site, cn)
      const saved = path.join(root, 'region')
      assert.equal(fs.readFileSync(saved, 'utf8'), 'global')
      await run(home, ['--env', 'prod', 'install', '--client', 'claude'])
      await run(home, ['--env', 'prod', 'uninstall', '--client', 'workbuddy', '--confirm'])
      assert.equal(fs.readFileSync(saved, 'utf8'), 'global')
      await run(home, ['--env', 'prod', 'uninstall', '--client', 'claude', '--confirm'])
      assert.equal(fs.existsSync(saved), false)
      assert.equal(JSON.parse(fs.readFileSync(path.join(root, 'origin.json'))), cn)
    },
  )
  for (const [mode, hint, expected] of [
    ['mainland', 'global', cn],
    ['overseas', 'cn', global],
    ['down-global', 'global', cn],
    ['down-cn', 'cn', global],
    ['no-edge', 'cn', cn],
    ['offline', 'global', null],
    ['wrong-origin', 'cn', null],
  ]) {
    const home = fs.mkdtempSync(path.join(f.home, 'prod-'))
    f.mode(mode)
    const start = f.traffic.length
    const pending = await run(home, ['--region', hint, 'login', '--start'], expected ? 0 : 6)
    const calls = f.traffic.slice(start)
    assert.ok(
      calls
        .filter((x) => x.discovery)
        .every((x) => x.method === 'GET' && !x.authorized && Object.keys(x.body).length === 0),
    )
    assert.equal(calls.filter((x) => !x.discovery).length, expected ? 1 : 0)
    if (!expected) {
      assert.equal(pending.error, 'production_unavailable')
      assert.match(pending.hint, /update --check/)
      assert.equal(pending.retry, false)
      continue
    }
    assert.equal(pending.verification_uri, expected + '/devices')
    assert.equal((await run(home, ['doctor', '--json'])).site, expected)
    if (mode !== 'mainland') continue
    await delay(Math.max(1, pending.retry_at * 1000 - Date.now() + 30))
    const connected = await run(home, ['--region', 'global', 'login', '--resume'])
    assert.equal(connected.site, cn)
    f.mode('down-cn')
    const from = f.traffic.length
    const failed = await run(home, ['--env', 'prod', 'subscriptions', '--include-plans'], 5)
    assert.match(failed.hint, /重新授权/)
    const during = f.traffic.slice(from)
    assert.deepEqual(
      during.filter((x) => !x.discovery).map((x) => [x.region, x.method, x.authorized]),
      [['cn', 'POST', true]],
    )
    assert.ok(during.some((x) => x.region === 'global' && x.discovery && !x.authorized))
    f.mode('offline')
    assert.match((await run(home, ['status'], 5)).hint, /update --check/)
    assert.equal((await run(home, ['doctor', '--json'])).site, cn)
  }
  assert.ok(f.traffic.every((x) => x.region !== 'global' || !x.authorized))
})

import { test } from 'node:test'
import { once } from 'node:events'
import fs from 'node:fs'
import { promisify } from 'node:util'
import { execFile, spawn } from 'node:child_process'
import path from 'node:path'
import assert from 'node:assert/strict'
import api from '../test-dist/api.cjs'
import { loopback } from './loopback.mjs'

test('command contract: every advertised help is side-effect free and aliases resolve', async (t) => {
  const f = await loopback(t)
  const root = await f.cli(['--help'])
  const docs = await f.cli(['docs', '--json'])
  const all = await f.cli(['help', 'all'])
  assert.deepEqual(all.commands, docs.cli.commands)
  assert.ok(root.commands.length <= 10)
  assert.ok(root.commands.every((v) => all.commands.includes(v)))
  const groups = await Promise.all(root.topics.map((x) => f.cli(['help', x])))
  assert.deepEqual(groups.flatMap((v) => v.commands).sort(), all.commands)
  assert.equal(root.commands.length, new Set(root.commands).size)
  assert.equal(
    root.commands.some((n) => n.startsWith('admin')),
    false,
  )
  assert.equal(
    root.commands.some((n) => n === 'account_overview'),
    false,
  )
  assert.equal(root.commands.includes('account overview'), true)
  const before = fs.readdirSync(f.home, { recursive: true })
  for (const name of all.commands) {
    const details = await f.cli([...name.split(' '), '--help'])
    assert.ok(details.command || details.usage, name)
  }
  for (const [alias, target] of Object.entries(api.names)) {
    const words = alias.split(' ')
    assert.equal(api.resolveCommand(words), target)
    assert.equal(words.length, 0)
    if (!target.startsWith('admin_')) await f.cli([...alias.split(' '), '--help'])
  }
  for (const argv of [
    ['backup', 'list', 'unknown'],
    ['update'],
    ['help', 'admin'],
    ['ccswitch', 'status', 'extra'],
    ['login', '--open', '--no-open'],
    ['login', '--start', '--wait'],
    ['--fields', 'id', '--fields', 'id', 'me'],
    ['gateway', 'connect', '--dry-run', '--wait'],
    ['update', '--check', '--confirm'],
    ['rollback', '--id', 'x', '--target', 'env'],
    ['admin', 'users', 'list', '--bad', '1'],
  ])
    assert.equal((await f.cli(argv, { error: true, exit: 2 })).error, 'invalid_arguments')
  assert.deepEqual(fs.readdirSync(f.home, { recursive: true }), before)
  assert.equal(f.traffic.length, 0)
})
test('pairing generation: a revoked waiter cannot consume a replacement pairing', async (t) => {
  const f = await loopback(t)
  const proc = spawn(
    process.execPath,
    [path.resolve('test-dist/client.cjs'), 'login', '--wait', '--no-open'],
    { env: f.env, cwd: f.home, stdio: ['ignore', 'pipe', 'pipe'] },
  )
  t.after(() => {
    if (proc.exitCode === null) proc.kill()
  })
  const closed = once(proc, 'close')
  let errors = ''
  proc.stderr.on('data', (s) => (errors += s))
  const data = JSON.parse((await once(proc.stdout, 'data'))[0])
  assert.equal(data.browser, undefined)
  assert.match(data.resume_command, /--env dev login --resume$/)
  assert.equal(f.traffic[0].body.cli_version, api.version)
  assert.equal(f.traffic[0].body.platform, process.platform)
  assert.equal(f.traffic[0].body.hostname, undefined)
  assert.equal(f.traffic[0].body.device_fingerprint, undefined)
  await f.cli(['revoke', '--slot', 'pending'])
  const next = await f.cli(['login', '--open', '--start'])
  assert.equal(next.browser, 'manual')
  assert.equal((await closed)[0], 4)
  assert.equal(JSON.parse(errors).error, 'authorization_replaced')
  assert.deepEqual(
    f.traffic.map((v) => v.op),
    ['code', 'revoke', 'code'],
  )
  assert.equal((await f.cli(['accounts', 'list'])).authorization_pending, true)
})
test('transport diagnostics on an untrusted TLS connection contain no request secrets', async (t) => {
  const f = await loopback(t)
  const result = await f.cli(['login'], { error: true, exit: 6, extra: { NODE_EXTRA_CA_CERTS: '' } })
  assert.equal(result.error, 'network_error')
  assert.equal(result.network_stage, 'tls')
  assert.doesNotMatch(JSON.stringify(result), /127\.0\.0\.1|Bearer|authorization|tls\.crt/i)
  assert.equal(f.traffic.length, 0)
})
test('browser destinations reject off-site, malformed and privileged links', () => {
  const c = api.context('dev')
  for (const url of [
    c.site + '.example.org/zh/workspace?panel=recharge',
    c.site + '/admin/users',
    c.site + '/zh/workspace?panel=recharge&next=evil',
    c.site + '/zh/workspace?panel=recharge#token',
  ]) {
    assert.equal(api.destination(c, 'recharge_quote', { recharge_page: url }), undefined)
  }
  const ok = c.site + '/zh/workspace?panel=recharge'
  assert.equal(api.destination(c, 'recharge_quote', { recharge_page: ok }), ok)
  assert.equal(api.destination(c, 'admin_execute', { manage: ok }), undefined)
})

test('loopback handoff pins the actor, rejects wrong Host and state and expires without a browser', async (t) => {
  const f = await loopback(t)
  await f.signIn(17)
  const { stdout, stderr } = await promisify(execFile)(process.execPath, [path.resolve('test/browser.mjs')], {
    env: f.env,
    cwd: f.home,
    timeout: 12000,
  })
  assert.equal(stderr, '')
  const start = f.traffic.filter((x) => x.op === 'browser/start')
  assert.equal(start.length, 4)
  assert.equal(start[0].who, 17)
  assert.equal(start[0].body.challenge, stdout.trim())
  assert.notEqual(start[0].body.challenge, start[1].body.challenge)
  assert.equal(start[0].body.amount, 20)
  assert.equal(start[0].body.operation, 'recharge_quote')
  assert.equal(start[0].body.proof, undefined)
})

test('Windows home paths normalize case but reject parent, sibling, drive and UNC escapes', () => {
  const home = 'C:/Users/Alice'
  for (const valid of ['c:/USERS/alice/AppData/Roaming', 'c:/Users/Alice/.codex/config.toml']) {
    assert.equal(api.underHome(home, valid, path.win32), true)
  }
  for (const unsafe of [
    'C:/Users/Alice2/config',
    'D:/Users/Alice/.codex',
    '//other/share/config',
    'c:/Users/Alice/../other/config',
    home,
  ]) {
    assert.equal(api.underHome(home, unsafe, path.win32), false)
  }
  assert.equal(api.underHome('/Users/Alice', '/Users/alice/.codex', path.posix), false)
  assert.equal(api.underHome('//host/share/me', '//HOST/SHARE/me/.config', path.win32), true)
})

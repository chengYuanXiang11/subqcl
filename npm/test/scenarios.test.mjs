import { Client as MCPClient } from '@modelcontextprotocol/sdk/client/index.js'
import { StdioClientTransport } from '@modelcontextprotocol/sdk/client/stdio.js'
import { loopback } from './loopback.mjs'
import fs from 'node:fs'
import { execFileSync } from 'node:child_process'
import path from 'node:path'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import api from '../test-dist/api.cjs'

const examples = [
  ['Q14', 'billing_export', ['--billing-type', 'balance'], 'personal'],
  ['Q16', 'subscriptions', ['--include-plans'], 'personal'],
  ['Q17', 'recharge_quote', [], 'personal'],
  ['Q18', 'recharge_quote', ['--amount', '20'], 'personal'],
  ['referral', 'promotions', [], 'personal'],
  ['public changes', 'changes_list', ['--period', 'yesterday'], 'personal'],
  ['B41', 'users create', ['--email', 'demo@example.org', '--is-partner', '--preview'], 'admin'],
  [
    'Q21',
    'users create',
    ['--email', 'demo@example.org', '--allowed-groups', '1,2', '--priority', '0', '--preview'],
    'admin',
  ],
  ['Q22', 'users list', ['--email', 'demo@example.org'], 'admin'],
  ['Q23', 'billing summary', ['--id', '42', '--timezone', 'Asia/Shanghai'], 'admin'],
  ['T081', 'users balance-history', ['--id', '42'], 'admin'],
  ['ops', 'ops status', ['--period', 'today', '--timezone', 'Asia/Shanghai'], 'admin'],
  ['changes', 'changes list', ['--period', 'last_week'], 'admin'],
  [
    'admin download',
    'billing download',
    ['--id', '42', '--export-id', '00000000-0000-4000-a000-000000000001'],
    'admin',
  ],
]
test('real argv, bound identity, TLS transport, output and receipt across historical task shapes', async (t) => {
  const f = await loopback(t)
  await f.signIn(17)
  await f.signIn(19)
  for (const [id, name, args, slot] of examples)
    await t.test(id, async () => {
      const admin = slot === 'admin'
      const start = f.traffic.length
      const argv = admin ? ['admin', ...name.split(' ')] : name.split('_')
      const result = await f.cli([...argv, ...args, ...(id === 'Q14' ? ['--wait'] : [])])
      const calls = f.traffic.slice(start)
      assert.equal(calls.length, id === 'Q14' ? 2 : 1)
      assert.ok(calls.every((x) => x.who === (admin ? 19 : 17)))
      assert.equal(calls[0].op, 'actions/' + (admin ? 'admin_execute' : name))
      if (admin) {
        assert.equal(result.actor_account_id, 19)
        assert.equal(result.operation, name.replace(' ', '.'))
        const params = JSON.parse(calls[0].body.params)
        if (id === 'Q21') assert.deepEqual(params.body.allowed_groups, [1, 2])
        if (id === 'B41') assert.equal(params.body.is_partner, true)
        if (id === 'admin download') assert.equal(params.path.export_id, args[3])
        if (id === 'T081') assert.equal(result.data.items[0].value, 1.25)
        if (id === 'Q23') assert.equal(result.data.target_user_id, 42)
      }
      if (id === 'Q14') {
        assert.equal(result.row_count, 8)
        assert.deepEqual(calls[1].body, { export_id: result.export_id })
      }
      if (id === 'Q16') assert.equal(result.plans[0].id, 23)
      if (id === 'Q17') assert.equal(result.recharge_available, true)
      if (id === 'Q18') assert.equal(result.quote.credited_amount, 29)
      if (id === 'referral') assert.equal(result.referral.frozen, 3)
      if (id === 'public changes') assert.equal(result.items[0].category, 'announcement')
    })
  const order = await f.cli(['admin', 'orders', 'list', '--order-no', 'sub2_example'])
  assert.equal(order.operation, 'orders.list')
  assert.deepEqual(JSON.parse(f.traffic.at(-1).body.params), { query: { order_no: 'sub2_example' } })
  f.mode('budget')
  const denied = await f.cli(['admin', 'users', 'credit', '--id', '42', '--balance', '2', '--preview'], {
    error: true,
    exit: 5,
  })
  assert.equal(denied.execution, 'web')
  assert.equal(denied.next_action, 'open_dashboard')
  assert.equal(denied.request_id, 'limit-001')
  assert.deepEqual(denied.limits, { per_admin_day: 2000, currency: 'USD' })
  assert.equal(denied.retry, false)
  f.mode('')
  f.mode('guard')
  const beforeGuard = f.traffic.length
  const blocked = await f.cli(['admin', 'users', 'credit', '--id', '42', '--balance', '2', '--preview'], {
    error: true,
    exit: 4,
  })
  assert.equal(blocked.retry_after_seconds, 566)
  assert.equal(blocked.next_action, 'end_turn')
  assert.equal(blocked.executed, false)
  assert.match(blocked.hint, /10 分钟.*站点后台/)
  assert.equal(f.traffic.length, beforeGuard + 1)
  f.mode('')
  const beforeRevoke = f.traffic.length
  for (const args of [['revoke'], ['accounts', 'revoke']])
    assert.equal((await f.cli(args, { error: true, exit: 2 })).error, 'invalid_arguments')
  await f.cli(['revoke --help'])
  const doctor = await f.cli(['doctor', '--json'])
  assert.deepEqual(doctor.bindings, { personal: 17, admin: 19 })
  assert.doesNotMatch(JSON.stringify(doctor), /token|user_code|display_name/)
  assert.equal(f.traffic.length, beforeRevoke)
  await f.cli(['accounts', 'revoke', '--account-id', '17'])
  const status = await f.cli(['status'])
  assert.deepEqual(status.bindings, { personal: null, admin: 19 })
  assert.equal(status.slots.admin.account_id, 19)
  assert.equal(status.state, 'authorized')
  assert.equal((await f.cli(['me'], { error: true })).error, 'login_required')
  assert.equal((await f.cli(['revoke', '--slot', 'admin'])).account_id, 19)
  assert.equal((await f.cli(['status'])).state, 'not_authorized')
})

test('host files, project cwd, modes and transport boundaries with real subprocesses', async (t) => {
  const f = await loopback(t)
  await t.test('manual does not need login, model or key', async () => {
    const r = await f.cli(['gateway', 'check', '--mode', 'manual', '--target', 'claude-code'])
    assert.equal(r.mode, 'manual')
    assert.equal(r.target, 'claude')
    assert.equal(r.writes, false)
    assert.equal(r.keys_url, f.origin + '/zh/workspace?panel=keys')
    assert.equal(f.traffic.length, 0)
  })
  await f.signIn(17)
  await t.test('dry-run stays on the read-only transport for all connection spellings', async () => {
    const start = f.traffic.length
    for (const cmd of [
      ['ccswitch', 'import'],
      ['gateway', 'connect', '--mode', 'direct'],
      ['key', 'configure'],
    ]) {
      const r = await f.cli([
        ...cmd,
        '--dry-run',
        '--key-id',
        '4',
        '--target',
        'claude-code',
        '--model',
        'demo',
      ])
      assert.equal(r.writes, false)
      assert.equal(r.key_id, 4)
      assert.equal(r.target, 'claude')
    }
    assert.deepEqual(
      f.traffic.slice(start).map((x) => x.op),
      Array(3).fill('actions/model_capabilities'),
    )
  })
  await t.test('direct and CC Switch check an exact key and model without configuring', async () => {
    for (const mode of ['direct', 'ccswitch']) {
      const input = ['gateway', 'check', '--mode', mode, '--target', 'claude-code']
      assert.equal((await f.cli(input, { error: true })).field, 'key_id')
      const r = await f.cli([...input, '--key-id', '4', '--model', 'demo'])
      assert.equal(r.target, 'claude')
      assert.equal(r.mode, mode)
      assert.equal(r.writes, false)
      if (mode === 'ccswitch')
        assert.ok(['ccswitch_unavailable', 'import_confirmation_required'].includes(r.state))
      else assert.equal(r.state, 'checked')
    }
  })
  await t.test('WorkBuddy resaves a public mode file; secret never leaves it', async () => {
    const x = await f.cli([
      'key',
      'configure',
      '--key-id',
      '4',
      '--target',
      'workbuddy',
      '--model',
      'demo',
      '--skip-probe',
    ])
    fs.chmodSync(x.file, 0o644)
    assert.equal((await f.cli(['gateway', 'status'])).backups[0].entry_matches, true)
    for (const cmd of ['diagnose', 'probe']) {
      const r = await f.cli(['gateway', cmd, 'workbuddy', x.backup_id])
      assert.equal(r.entry_verified, true)
      assert.equal(r.runtime_verified, false)
      if (cmd === 'probe') assert.match(r.hint, /实测均已通过.*新开会话/)
      else assert.equal(r.hint, undefined)
    }
    const rotated = await f.cli([
      'gateway',
      'rotate',
      '--target',
      'workbuddy',
      '--backup-id',
      x.backup_id,
      '--key-id',
      '5',
      '--skip-probe',
    ])
    assert.equal(rotated.changed, true)
  })
  await t.test('git ignored project under a symlinked base; file symlink stays forbidden', async () => {
    const dir = path.join(f.home, 'project'),
      alias = path.join(f.home, 'alias')
    fs.mkdirSync(dir)
    fs.symlinkSync(dir, alias, 'dir')
    execFileSync('git', ['init', '-q', dir])
    fs.writeFileSync(path.join(dir, '.gitignore'), '.env.local\n')
    const args = ['key', 'configure', '--target', 'project', '--key-id', '4']
    const r = await f.cli(args, { cwd: alias })
    assert.ok(fs.existsSync(path.join(dir, '.env.local')))
    assert.equal(
      (await f.cli(['gateway', 'diagnose', '--target', 'project'], { cwd: dir })).file_verified,
      true,
    )
    await f.cli(['rollback', '--id', r.backup_id], { cwd: alias })
    const other = path.join(dir, 'untouched')
    fs.writeFileSync(other, 'keep')
    fs.symlinkSync(other, path.join(dir, '.env.local'))
    assert.equal((await f.cli(args, { cwd: dir, error: true })).error, 'unsafe_config')
    assert.equal(fs.readFileSync(other, 'utf8'), 'keep')
  })
  await t.test('poll errors preserve export identity and fail on stderr', async () => {
    f.mode('poll-error')
    const start = f.traffic.length
    const r = await f.cli(['billing', 'export', '--wait', '--fields', 'row_count'], {
      error: true,
      exit: 5,
    })
    assert.equal(r.poll_error, 'export_file_unavailable')
    assert.ok(r.export_id)
    assert.equal(f.traffic.length - start, 2)
  })
  await t.test('real fetch rejects redirects, foreign identity and mixed site state', async () => {
    f.mode('redirect')
    assert.equal((await f.cli(['me'], { error: true })).error, 'network_error')
    assert.ok(f.traffic.every((x) => x.who || ['token', 'code'].includes(x.op)))
    f.mode('wrong-user')
    assert.equal((await f.cli(['me'], { error: true })).error, 'identity_mismatch')
    f.mode('forbidden')
    assert.equal((await f.cli(['me'], { error: true, exit: 4 })).error, 'insufficient_scope')
    f.mode('reject')
    const rejected = await f.cli(['me'], { error: true, exit: 5 })
    assert.equal(rejected.http_status, 422)
    assert.equal(rejected.secret, undefined)
    f.mode('broken')
    assert.equal((await f.cli(['me'], { error: true, exit: 6 })).error, 'network_error')
    const count = f.traffic.length
    const x = await f.cli(['me'], { extra: { SUBQCL_TEST_ORIGIN: 'https://127.0.0.1:1' }, error: true })
    assert.equal(x.error, 'invalid_store')
    assert.equal(f.traffic.length, count)
  })
  await t.test('one 401 refresh for a read, no automatic replay of a paid call', async () => {
    f.mode('expired')
    const start = f.traffic.length
    const x = await f.cli(['chat', '--key-id', '4', '--model', 'demo', '--prompt', 'sample'], {
      error: true,
    })
    assert.equal(x.error, 'access_expired')
    assert.equal(f.traffic.length - start, 1)
    assert.equal((await f.cli(['me'])).id, 17)
    assert.deepEqual(
      f.traffic.slice(start + 1).map((x) => x.op),
      ['me', 'token', 'me'],
    )
  })
  await t.test('timeout aborts the real request', async () => {
    f.mode('hang')
    const start = f.traffic.length
    const failure = await f.cli(['me'], { error: true, exit: 6 })
    assert.equal(failure.error, 'network_error')
    assert.equal(failure.network_stage, 'timeout')
    assert.equal(failure.network_code, 'ETIMEDOUT')
    assert.equal(f.traffic.length - start, 1)
    assert.ok(f.traffic.every((x) => x.version === api.version))
  })
})
test('admin confirmation is outside the signed business params', () => {
  const args = ['--id', '42', '--balance', '10', '--request-id', 'receipt-test-1']
  const review = api.shortcut('users credit', [...args, '--preview']).input
  const execute = api.shortcut('users credit', [...args, '--confirmation-id', 'a'.repeat(32)]).input
  assert.equal(review.params, execute.params)
  assert.equal(execute.confirmation_id, 'a'.repeat(32))
  assert.equal(review.request_id, execute.request_id)
  assert.throws(() =>
    api.shortcut('users create', ['--email', 'demo@example.org', '--password', 'forbidden']),
  )
})
test('only 44 personal definitions and 2 admin tools are advertised', () => {
  const tools = api.visibleTools(false)
  assert.equal(tools.length, 44)
  assert.deepEqual(
    api
      .visibleTools(true)
      .filter((t) => !tools.includes(t))
      .sort(),
    ['admin_catalog', 'admin_execute'],
  )
  assert.equal(
    tools.some((t) => ['subscription_plans', 'recharge_offers', 'referral'].includes(t)),
    false,
  )
  const bytes = Buffer.byteLength(
    JSON.stringify(
      tools.map((name) => ({
        name,
        description: api.tools[name].description,
        inputSchema: api.schema(api.tools[name]),
        annotations: { readOnlyHint: !api.tools[name].mutating },
      })),
    ),
  )
  assert.ok(bytes < 28000, 'unexpected schema size ' + bytes)
})

test('0.13.2 safe delivery, publication, device receipts and cold start', async (t) => {
  const f = await loopback(t)
  await f.signIn(17)
  const root = path.join(f.home, '.config', 'subqcl-js', 'dev')
  assert.ok(fs.existsSync(path.join(root, 'private', 'credentials.json')))
  assert.doesNotMatch(fs.readFileSync(path.join(root, 'status.json'), 'utf8'), /token|user_code|display_name/)
  f.mode('version')
  const status = await f.cli(['status'])
  assert.equal(status.meta.update.available, '99.0.1')
  assert.match(status.update_notice, /99.0.1.*是否现在更新/)
  assert.equal((await f.cli(['status'])).update_notice, undefined)
  await f.cli(['update', '--skip', '99.0.1'])
  assert.equal((await f.cli(['status'])).meta?.update, undefined)
  f.mode('archive')
  const exported = await f.cli(['billing', 'export', '--save', 'bill.zip'])
  assert.equal(exported.download_confirmed, true)
  assert.equal(exported.file, path.join(fs.realpathSync(f.home), 'Downloads', 'bill.zip'))
  assert.equal(fs.readFileSync(exported.file).subarray(0, 2).toString(), 'PK')
  assert.equal(
    (await f.cli(['billing', 'export', '--export-id', exported.export_id, '--save', 'bill.zip']))
      .download_error,
    'file_exists',
  )
  const resume = ['billing', 'export', '--export-id', exported.export_id]
  const first = await f.cli(resume)
  assert.equal(first.download_confirmed, true)
  const again = await f.cli(resume)
  assert.equal(again.file, first.file)
  assert.equal(again.reused_existing, true)
  assert.equal(again.download_confirmed, true)
  const different = Buffer.alloc(first.bytes, 1)
  fs.writeFileSync(first.file, different)
  const conflict = await f.cli(resume)
  assert.equal(conflict.download_error, 'file_exists')
  assert.equal(conflict.download_confirmed, false)
  assert.equal(conflict.file, undefined)
  assert.match(conflict.hint, /同名文件/)
  assert.deepEqual(fs.readFileSync(first.file), different)
  if (process.platform !== 'win32') {
    fs.unlinkSync(first.file)
    fs.symlinkSync(exported.file, first.file)
    const link = await f.cli(resume)
    assert.equal(link.download_confirmed, false)
    assert.equal(link.file, undefined)
    assert.ok(fs.lstatSync(first.file).isSymbolicLink())
  }
  const start = f.traffic.length
  await f.cli(['billing', 'export', '--save', '../unsafe.zip'], { error: true, exit: 2 })
  assert.equal(f.traffic.length, start)
  f.mode('')
  await f.signIn(19)
  const args = ['admin', 'users', 'create', '--email', 'create@example.org']
  const original = path.join(f.home, 'input.txt')
  fs.writeFileSync(original, 'Synthetic-Pass-42', { mode: 0o600 })
  if (process.platform !== 'win32') {
    const link = path.join(f.home, 'unsafe.txt')
    fs.symlinkSync(original, link)
    const before = f.traffic.length
    assert.equal((await f.cli([...args, '--password-file', link], { error: true })).error, 'unsafe_config')
    assert.equal(f.traffic.length, before)
  }
  f.mode('password')
  const created = await f.cli(args)
  assert.ok(created.password_file)
  assert.equal(fs.readFileSync(created.password_file, 'utf8').trim(), 'local-test-material')
  if (process.platform !== 'win32') assert.equal(fs.statSync(created.password_file).mode & 0o777, 0o600)
  assert.match(path.basename(path.dirname(created.password_file)), /^subqcl-initial-/)
  fs.unlinkSync(created.password_file)
  fs.rmdirSync(path.dirname(created.password_file))
  f.mode('unknown')
  const since = f.traffic.length
  const reply = await f.cli(args, { error: true, exit: 5 })
  assert.equal(reply.error, 'operation_unconfirmed')
  assert.equal(reply.retry, false)
  const traffic = f.traffic.slice(since)
  assert.deepEqual(
    traffic.map((r) => r.body.operation),
    ['users.create', 'status'],
  )
  assert.equal(traffic[0].body.request_id, traffic[1].body.request_id)
  assert.equal((await f.cli(['admin', 'receipt', '--request-id', reply.request_id])).state, 'unknown')
})

test('daily notices from business responses survive fields and respect concurrent, later and skip rules', async (t) => {
  const f = await loopback(t)
  await f.signIn(17)
  await f.signIn(19)
  const root = path.join(f.home, '.config', 'subqcl-js', 'dev')
  const notified = path.join(root, 'notified.json')
  const op = ['subscriptions', '--include-plans', '--fields', 'plans']
  const admin = ['admin', 'dashboard']
  f.mode('version')
  const start = f.traffic.length
  const first = await f.cli(op)
  assert.match(first.update_notice, /99\.0\.1/)
  assert.equal(f.traffic.length, start + 1)
  assert.equal((await f.cli(admin)).update_notice, undefined)
  const expire = () => fs.writeFileSync(notified, JSON.stringify({ version: '99.0.1', until: 1 }))
  expire()
  assert.match((await f.cli(admin)).update_notice, /99\.0\.1/)
  expire()
  const both = await Promise.all([f.cli(op), f.cli(['recharge', 'quote'])])
  assert.equal(both.filter((x) => x.update_notice).length, 1)
  await f.cli(['update', '--later', '99.0.1'])
  expire()
  assert.equal((await f.cli(op)).update_notice, undefined)
  const pref = path.join(root, 'update-notice.json')
  assert.ok(Math.abs(JSON.parse(fs.readFileSync(pref)).until - Date.now() / 1000 - 7 * 86400) < 10)
  fs.writeFileSync(pref, JSON.stringify({ version: '99.0.1', until: 1 }))
  assert.match((await f.cli(op)).update_notice, /99\.0\.1/)
  await f.cli(['update', '--skip', '99.0.1'])
  expire()
  assert.equal((await f.cli(op)).update_notice, undefined)
  f.mode('new-release')
  const session = new MCPClient({ name: 'local-test', version: '1' })
  try {
    await session.connect(
      new StdioClientTransport({
        command: process.execPath,
        args: [path.resolve('test-dist/client.cjs'), '--env', 'dev', 'mcp'],
        env: f.env,
        cwd: f.home,
      }),
    )
    const result = await session.callTool({ name: 'subscriptions', arguments: { include_plans: true } })
    assert.match(JSON.parse(result.content[0].text).update_notice, /99\.0\.2/)
  } finally {
    await session.close()
  }
  assert.equal((await f.cli(op)).update_notice, undefined)
})

test('missing site API stops without login, retries or cross-site fallback', async (t) => {
  const f = await loopback(t)
  await f.signIn(17)
  for (const mode of ['html', 'missing-api']) {
    f.mode(mode)
    const start = f.traffic.length
    const r = await f.cli(['subscriptions', '--include-plans'], { error: true, exit: 5 })
    assert.equal(r.retry, false)
    assert.equal(r.next_action, 'stop')
    assert.match(r.hint, /接口不可用/)
    assert.doesNotMatch(JSON.stringify(r), /untrusted-response/)
    assert.deepEqual(
      f.traffic.slice(start).map((x) => x.op),
      ['actions/subscriptions'],
    )
  }
})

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
  await f.cli(['accounts', 'revoke', '--account-id', '17'])
  const status = await f.cli(['status'])
  assert.deepEqual(status.bindings, { personal: null, admin: 19 })
  assert.equal(status.slots.admin.account_id, 19)
  assert.equal(status.state, 'authorized')
  assert.equal((await f.cli(['me'], { error: true })).error, 'login_required')
  assert.equal((await f.cli(['revoke'])).account_id, 19)
  assert.equal((await f.cli(['status'])).state, 'not_authorized')
})

test('host files, project cwd, modes and transport boundaries with real subprocesses', async (t) => {
  const f = await loopback(t)
  await t.test('manual does not need login, model or key', async () => {
    const r = await f.cli(['gateway', 'check', '--mode', 'manual', '--target', 'claude-code'])
    assert.equal(r.mode, 'manual')
    assert.equal(r.target, 'claude')
    assert.equal(r.writes, false)
    assert.equal(r.keys_url, f.origin + '/keys')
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

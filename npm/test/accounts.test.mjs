import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import api from '../test-dist/api.cjs'

function fixture(t) {
  const home = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'tok-test-')))
  t.after(() => fs.rmSync(home, { recursive: true, force: true }))
  const ctx = { ...api.context('dev'), home, root: path.join(home, 'dev') }
  let now = Date.now()
  const elapsed = (ms) => {
    now += ms
  }
  t.mock.method(Date, 'now', () => now)
  const roles = new Map(),
    requests = []
  const expires = api.now() + 3000
  let id
  const tok = (user, s) => user.toString(16).padStart(32, '0') + '.' + s.repeat(43)
  const accounts = new api.Accounts(ctx, async (method, endpoint, body, access) => {
    if (endpoint === 'code')
      return {
        device_code: tok(id, 'c'),
        user_code: 'ABCD-ABCD-ABCD',
        interval: 1,
        verification_uri: ctx.site + '/devices',
        expires_in: 300,
      }
    if (endpoint === 'revoke') return {}
    if (endpoint === 'token') {
      const data = new URLSearchParams(body)
      const device = data.get('device_code') ?? data.get('refresh_token')
      const actor = parseInt(device.split('.')[0], 16)
      requests.push({ endpoint, actor })
      return {
        access_token: tok(actor, 'a'),
        refresh_token: tok(actor, 'r'),
        expires_at: expires,
        access_expires_at: api.now() + 300,
      }
    }
    const actor = parseInt(access.split('.')[0], 16)
    requests.push({ endpoint, actor })
    if (endpoint === 'status')
      return {
        id: tok(actor, 'a').split('.')[0],
        state: 'active',
        account_id: actor,
        role: roles.get(actor),
        expires_at: expires,
        finance: true,
        usage: true,
        balance: true,
        sensitive_access: false,
        admin_read: roles.get(actor) === 'admin',
      }
    if (endpoint === 'me') return { id: actor }
    if (endpoint === 'actions/admin_catalog' && roles.get(actor) !== 'admin') api.fail('admin_required')
    return { actor }
  })
  const add = async (user, role) => {
    id = user
    roles.set(user, role)
    const pending = await accounts.login(true, true)
    assert.equal(pending.device_code, undefined)
    assert.equal(pending.state, 'authorization_pending')
    elapsed(2500)
    const done = await accounts.login(false)
    assert.equal(done.account_id, user)
    assert.equal(done.role, role)
  }
  return { accounts, app: new api.Client(ctx, accounts), ctx, add, requests, roles, elapsed }
}

test('explicit personal/admin bindings remain stable across logins, reads and revocation', async (t) => {
  const { accounts, app, add, requests, ctx, elapsed } = fixture(t)
  await add(17, 'user')
  await assert.rejects(app.execute('admin_catalog', {}), { code: 'admin_login_required' })
  await add(19, 'admin')
  await add(21, 'admin')
  assert.deepEqual(accounts.list().bindings, { personal: 17, admin: 21 })
  assert.equal(new api.Accounts(ctx).adminVisible(), true)
  assert.ok(!JSON.stringify(accounts.list()).includes('token'))
  await assert.rejects(accounts.select(17, 'admin'), { code: 'admin_required' })
  await accounts.select(19, 'admin')
  requests.length = 0
  const tools = api.visibleTools(accounts.adminVisible())
  assert.equal(tools.length, 48)
  assert.equal(requests.length, 0)
  elapsed(290000)
  const [me, adm, account, catalog] = await Promise.all([
    app.execute('me', {}),
    app.execute('admin_execute', { operation: 'users.list' }),
    app.execute('account_overview', {}),
    app.execute('admin_catalog', { coverage: true }),
  ])
  assert.deepEqual([me.id, adm.actor, account.actor, catalog.actor], [17, 19, 17, 19])
  assert.equal(adm.actor_account_id, 19)
  assert.equal(requests.filter((r) => r.endpoint === 'token').length, 2)
  assert.equal((await app.preflight('billing_export')).state, 'ready')
  assert.equal((await app.preflight('admin_read')).state, 'ready')
  assert.deepEqual((await app.preflight('admin_write')).missing, ['sensitive_access'])
  await accounts.revoke(19)
  assert.deepEqual(accounts.list().bindings, { personal: 17, admin: null })
  assert.equal(api.visibleTools(accounts.adminVisible()).length, 46)
  await assert.rejects(app.execute('admin_execute', { operation: 'users.list' }), {
    code: 'admin_login_required',
  })
})
test('first admin can use personal tools, later admin cannot take over personal', async (t) => {
  const { accounts, add, app, roles, elapsed } = fixture(t)
  await add(1, 'admin')
  assert.deepEqual(accounts.list().bindings, { personal: 1, admin: 1 })
  await add(2, 'admin')
  assert.deepEqual(accounts.list().bindings, { personal: 1, admin: 2 })
  await add(3, 'user')
  assert.deepEqual(accounts.list().bindings, { personal: 3, admin: 2 })
  roles.set(2, 'user')
  await assert.rejects(app.execute('admin_catalog', {}), { code: 'admin_required' })
  assert.deepEqual(accounts.list().bindings, { personal: 3, admin: null })
  await accounts.select(1, 'admin')
  elapsed(3000 * 1000)
  assert.equal(accounts.adminVisible(), false)
  await assert.rejects(app.execute('admin_catalog', {}), { code: 'expired_token' })
})
test('a lease cannot change account, site, slot, or replay a pending write', async (t) => {
  const { accounts, add, app, ctx, requests } = fixture(t)
  await add(1, 'admin')
  const personal = await accounts.lease('personal', false)
  await assert.rejects(personal.call('admin_catalog'), { code: 'wrong_slot' })
  await add(2, 'user')
  await assert.rejects(personal.call('me'), { code: 'device_changed' })
  assert.throws(() => new api.Accounts({ ...ctx, site: api.sites.prod }).list(), { code: 'invalid_store' })
  await accounts.login(true, true)
  await assert.rejects(app.execute('admin_execute', { operation: 'users.create' }), {
    code: 'authorization_pending',
  })
  assert.equal(
    requests.some((r) => r.endpoint === 'actions/admin_execute'),
    false,
  )
  await assert.rejects(accounts.revoke(), { code: 'invalid_arguments' })
  await accounts.revoke(undefined, 'pending')
  assert.deepEqual(accounts.list().bindings, { personal: 2, admin: 1 })
})
test('structured errors and short commands share the same field conventions', async (t) => {
  const { app, requests } = fixture(t)
  await assert.rejects(
    app.execute('billing', { group_by: 'key' }),
    (e) => e.detail.field === 'group_by' && e.detail.allowed.includes('day'),
  )
  assert.throws(
    () => api.shortcut('users list', ['--bad', '1']),
    (e) => e.detail.field === 'bad',
  )
  assert.equal(requests.length, 0)
  assert.equal(
    JSON.parse(api.shortcut('ops status', ['--time-range', '24h']).input.params).query.time_range,
    '24h',
  )
  assert.equal(api.flags(api.tools.admin_catalog, ['--coverage', 'false']).coverage, false)
  assert.ok(api.tools.admin_catalog.properties.coverage)
  assert.equal(api.flags(api.tools.billing, ['--group-by=day']).group_by, 'day')
  assert.throws(
    () => api.flags(api.tools.billing, ['--group-by=day', '--group_by=model']),
    (e) => e.detail.reason === 'duplicate',
  )
})

test('admin-only status and revoke leave the personal pointer empty', async (t) => {
  const { add, accounts } = fixture(t)
  await add(17, 'user')
  await add(19, 'admin')
  await accounts.revoke(17)
  const state = await accounts.login(false)
  assert.equal(state.authenticated, true)
  assert.deepEqual(state.bindings, { personal: null, admin: 19 })
  assert.equal(state.slots.personal, null)
  assert.equal(state.slot, 'admin')
  await assert.rejects(accounts.lease('personal', false), { code: 'login_required' })
  await assert.rejects(accounts.revoke(), { code: 'invalid_arguments' })
  assert.equal((await accounts.revoke(undefined, 'admin')).account_id, 19)
  assert.equal((await accounts.login(false)).authenticated, false)
})

test('personal-only mode never reads or refreshes the separate admin grant', async (t) => {
  const { add, accounts, ctx, requests } = fixture(t)
  await add(17, 'user')
  await add(19, 'admin')
  const scoped = new api.Accounts(ctx, accounts.request, true)
  assert.equal(scoped.adminVisible(), false)
  assert.deepEqual(scoped.list().accounts.map((e) => e.account_id), [17])
  assert.equal(scoped.doctor().bindings.admin, null)
  assert.equal((await scoped.login(false)).slots.admin, null)
  await assert.rejects(scoped.lease('admin', false), { code: 'insufficient_scope' })
  await assert.rejects(scoped.revoke(19), { code: 'insufficient_scope' })
  await accounts.revoke(17)
  requests.length = 0
  const status = await scoped.login(false)
  assert.equal(status.authenticated, false)
  assert.deepEqual(status.bindings, { personal: null, admin: null })
  assert.equal(status.manage, undefined)
  assert.equal(requests.length, 0)
  assert.equal(accounts.list().bindings.admin, 19)
})

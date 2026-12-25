import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import os from 'node:os'
import api from '../test-dist/api.cjs'

function fixture(t) {
  const home = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'tok gateway ')))
  t.after(() => fs.rmSync(home, { recursive: true, force: true }))
  const ctx = { ...api.context('dev'), home, root: path.join(home, '.config', 'subqcl-js', 'dev') }
  const calls = []
  const user = {
    id: 1,
    slot: 'personal',
    call: async (op, args) => {
      calls.push(op)
      switch (op) {
        case 'model_capabilities':
          return {
            ...args,
            group_id: 3,
            basis: 'key_group',
            candidate_endpoints: ['chat', 'responses', 'messages'],
            supports_tools: true,
          }
        case 'configure_module':
          return {
            id: args.key_id,
            group_id: 3,
            key_name: 'demo',
            key: 'test-secret-' + args.key_id,
            operation_id: 'a'.repeat(32),
          }
        case 'connection_check':
          return { key_id: args.key_id, target: args.target, model: args.model, state: 'gateway_visible' }
        case 'probe_module':
          api.fail('sensitive_access_required')
        default:
          assert.fail(op)
      }
    },
  }
  const input = { target: 'workbuddy', key_id: 5, model: 'example', skip_probe: true }
  return { home, ctx, calls, user, input, run: (name, args) => api.gateway(ctx, user, name, args, false) }
}
test('WorkBuddy direct preview, configuration, rotation and rollback preserve unrelated entries', async (t) => {
  const { run, input, calls, ctx } = fixture(t)
  assert.equal((await run('gateway_check', { ...input, mode: 'direct' })).writes, false)
  assert.deepEqual(calls, ['model_capabilities'])
  assert.equal(api.verifyGateway(ctx, 1, input).state, 'not_configured')
  const a = await run('key_configure', input)
  fs.chmodSync(a.file, 0o644)
  assert.equal(api.gatewayStatus(ctx, 1).backups[0].entry_matches, true)
  assert.equal(a.test_state, 'skipped')
  assert.equal(api.verifyGateway(ctx, 1, input).state, 'files_verified')
  assert.equal(JSON.stringify(a).includes('test-secret'), false)
  const b = await run('key_configure', { ...input, model: 'second', key_id: 8 })
  assert.equal(
    (await run('gateway_diagnose', { target: input.target, backup_id: a.backup_id })).entry_verified,
    true,
  )
  const rotated = await run('gateway_rotate', { target: input.target, backup_id: a.backup_id, key_id: 7 })
  assert.equal(rotated.test_state, 'skipped')
  assert.equal(calls.filter((op) => op === 'probe_module').length, 1)
  const rows = () => JSON.parse(fs.readFileSync(a.file, 'utf8'))
  assert.deepEqual(
    rows().map((x) => x.apiKey),
    ['test-secret-7', 'test-secret-8'],
  )
  assert.equal(rows()[0].supportsToolCall, true)
  await api.rollback(ctx, rotated.backup_id)
  assert.deepEqual(
    rows().map((x) => x.apiKey),
    ['test-secret-5', 'test-secret-8'],
  )
  fs.writeFileSync(a.file, '[]')
  assert.equal(api.verifyGateway(ctx, 1, input).state, 'configuration_changed')
  await assert.rejects(api.rollback(ctx, b.backup_id), { code: 'config_conflict' })
})
test('credential is never requested on config conflict; unknown results stop a paid plan', async (t) => {
  const { run, ctx, home, input, calls } = fixture(t)
  fs.mkdirSync(path.join(home, '.workbuddy'))
  fs.writeFileSync(
    path.join(home, '.workbuddy/models.json'),
    JSON.stringify([{ id: 'example', apiKey: 'keep' }]),
  )
  await assert.rejects(run('key_configure', input), { code: 'config_conflict' })
  assert.deepEqual(calls, ['model_capabilities'])
  const seen = []
  const app = new api.Client(ctx, {
    lease: async () => ({
      call: async (op, p) => {
        seen.push(p.index)
        if (p.index === 1) api.fail('network_error')
        return {
          index: p.index,
          count: 3,
          state: 'probe_succeeded',
          billable_call_verified: true,
          model: 'demo',
        }
      },
    }),
  })
  const out = await app.execute('model_probe', { confirm: 'a'.repeat(32) })
  assert.equal(out.partial, true)
  assert.equal(out.retry, false)
  assert.deepEqual(seen, [0, 1])
})
test('private locks serialize processes and recover ownership after an interrupted process', async (t) => {
  const { ctx } = fixture(t)
  const orphan = spawnSync(process.execPath, [
    '-e',
    `const api=require('./test-dist/api.cjs');api.locked(process.argv[1],async()=>{process.exit(19)})`,
    ctx.root,
  ])
  assert.equal(orphan.status, 19)
  await api.locked(ctx.root, async () => {
    await assert.rejects(
      api.locked(ctx.root, async () => assert.fail('contended'), 10),
      { code: 'device_busy' },
    )
  })
  assert.equal(fs.readdirSync(ctx.root).length, 0)
})
test('dashboard dates require offsets and a bounded nonempty interval', () => {
  const command = (...args) => api.shortcut('ops status', args)
  assert.throws(
    () => command('--time-range', 'today'),
    (e) => e.detail.allowed.includes('24h'),
  )
  assert.throws(
    () => command('--start-time', '2026-12-01', '--end-time', '2026-12-02'),
    (e) => e.detail.reason === 'expected_rfc3339',
  )
  assert.throws(
    () => command('--start-time', '2026-12-01T00:00:00Z', '--end-time', '2027-01-01T00:00:00Z'),
    (e) => e.detail.field === 'end_time',
  )
  assert.equal(
    JSON.parse(
      command('--start-time', '2026-12-01T00:00:00+08:00', '--end-time', '2026-12-02T00:00:00+08:00').input
        .params,
    ).query.end_time,
    '2026-12-02T00:00:00+08:00',
  )
})

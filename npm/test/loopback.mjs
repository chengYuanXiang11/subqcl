// Network fixture for the CLI protocol only. The database suite in the server
// repository separately exercises the production business handlers and DTOs.
import { execFile, execFileSync } from 'node:child_process'
import { createServer } from 'node:https'
import { promisify } from 'node:util'
import { once } from 'node:events'
import fs from 'node:fs'
import path from 'node:path'
import os from 'node:os'
import { setTimeout as delay } from 'node:timers/promises'
import assert from 'node:assert/strict'

const run = promisify(execFile)
const job = '00000000-0000-4000-a000-000000000001'
const device = (id) => id.toString(16).padStart(32, '0')
const token = (id, ch) => device(id) + '.' + ch.repeat(43)

export async function loopback(t) {
  const temp = process.platform === 'darwin' ? '/tmp' : os.tmpdir()
  const home = fs.mkdtempSync(path.join(temp, 'tok cli test-'))
  t.after(() => fs.rmSync(home, { recursive: true, force: true }))
  const key = path.join(home, 'tls.key'),
    cert = path.join(home, 'tls.crt')
  fs.writeFileSync(
    path.join(home, 'tls.cnf'),
    '[req]\nprompt=no\ndistinguished_name=dn\nx509_extensions=ext\n[dn]\nCN=localhost\n[ext]\nsubjectAltName=IP:127.0.0.1\nbasicConstraints=critical,CA:TRUE\n',
  )
  execFileSync(
    'openssl',
    [
      'req',
      '-x509',
      '-newkey',
      'rsa:2048',
      '-nodes',
      '-days',
      '1',
      '-config',
      'tls.cnf',
      '-keyout',
      key,
      '-out',
      cert,
    ],
    { cwd: home, stdio: 'pipe' },
  )
  const traffic = [],
    expires = Math.floor(Date.now() / 1000) + 3600
  let actor = 17,
    origin,
    mode = '',
    refresh = 0
  const server = createServer(
    { key: fs.readFileSync(key), cert: fs.readFileSync(cert) },
    async (req, res) => {
      let raw = ''
      for await (const chunk of req) raw += chunk
      const op = req.url.slice('/api/v1/device/'.length)
      const body = raw.startsWith('{') ? JSON.parse(raw) : Object.fromEntries(new URLSearchParams(raw))
      const who = [17, 19].find((n) => req.headers.authorization?.startsWith('Bearer ' + device(n) + '.'))
      traffic.push({ op, who, body, version: req.headers['x-subqcl-version'] })
      const send = (obj, code = 200) => {
        res.writeHead(code, { 'content-type': 'application/json' })
        res.end(JSON.stringify(obj))
      }
      const region = req.headers['x-fixture-region']
      const site = region === 'cn' ? 'https://token.autocoder.site' : 'https://tok.my'
      if (region) {
        const discovery = req.url === '/.well-known/oauth-protected-resource/mcp'
        Object.assign(traffic.at(-1), {
          region,
          discovery,
          method: req.method,
          authorized: !!req.headers.authorization,
        })
        if (discovery) {
          if (mode === 'offline' || mode === 'down-' + region) return send({}, 503)
          if (mode === 'wrong-origin')
            return send({ resource: 'https://other.invalid/mcp', authorization_servers: [site] })
          return send({
            resource: site + '/mcp',
            authorization_servers: [site],
            subqcl_region: mode === 'mainland' ? 'cn' : mode === 'overseas' ? 'global' : undefined,
          })
        }
        if (mode === 'offline' || mode === 'down-' + region) {
          res.writeHead(404, { 'content-type': 'text/plain' })
          return res.end('not available')
        }
      }
      if (mode === 'version' || mode === 'new-release')
        res.setHeader('X-Subqcl-Latest', mode === 'version' ? '99.0.1' : '99.0.2')
      if (mode === 'version' && op === 'status')
        return send({
          state: 'active',
          role: 'user',
          id: token(17, 'a').split('.')[0],
          account_id: 17,
          expires_at: expires,
        })
      if (mode === 'guard' && op === 'actions/admin_execute')
        return send({ error: 'external_read_guard', retry_after_seconds: 566 }, 403)
      if (mode === 'unknown' && op === 'actions/admin_execute') {
        if (body.operation === 'status') return send({ state: 'unknown', request_id: body.request_id })
        return send({ error: 'internal_error', request_id: body.request_id, state: 'unknown' }, 422)
      }
      if (mode === 'password' && op === 'actions/admin_execute')
        return send({ state: 'succeeded', initial_password: 'local-test-material', data: { id: 350 } })
      if (mode === 'archive' && op === 'actions/billing_export') {
        if (req.headers.accept === 'application/zip') {
          const zip = Buffer.from(
            '504b0304140000000000000021000000000000000000000000000100000061504b010214001400000000000000210000000000000000000000000001000000000000000000000000000000000061504b050600000000010001002f0000001f0000000000',
            'hex',
          )
          res.writeHead(200, { 'Content-Type': 'application/zip', 'Content-Length': zip.length })
          res.end(zip)
          return
        }
        return send({
          local_download: true,
          status: 'completed',
          export_id: job,
          row_count: 0,
          download_available: true,
          next_action: 'download',
        })
      }
      if (op === 'code')
        return send({
          verification_uri: (region ? site : origin) + '/devices',
          device_code: token(actor, 'c'),
          user_code: 'ABCD-ABCD-ABCD',
          expires_in: 120,
          interval: 1,
        })
      if (op === 'token') {
        const n = parseInt((body.refresh_token ?? body.device_code).split('.')[0], 16)
        if (body.refresh_token) refresh++
        return send({
          access_token: token(n, refresh ? 'b' : 'a'),
          refresh_token: token(n, 'r'),
          expires_at: expires,
          access_expires_at: expires - 100,
        })
      }
      if (op === 'revoke') return send({ state: 'revoked' })
      if (!who) return send({ error: 'invalid_grant' }, 401)
      if (mode === 'html' || mode === 'missing-api') {
        res.writeHead(mode === 'html' ? 200 : 404, {
          'content-type': mode === 'html' ? 'text/html' : 'text/plain',
        })
        return res.end('untrusted-response')
      }
      if (mode === 'redirect') {
        res.writeHead(302, { Location: origin + '/trap' })
        return res.end()
      }
      if (mode === 'hang') return
      if (mode === 'broken') {
        res.writeHead(200, { 'content-type': 'application/json' })
        res.write('{')
        setTimeout(() => res.destroy(), 100)
        return
      }
      if (mode === 'reject')
        return send({ error: 'billing_rejected', secret: 'sensitive-never-returned' }, 422)
      if (mode === 'expired' && req.headers.authorization.endsWith('a'.repeat(43)))
        return send({ error: 'access_expired' }, 401)
      if (mode === 'forbidden') return send({ error: 'insufficient_scope' }, 403)
      if (mode === 'wrong-user') return send({ id: 99 })
      if (op === 'browser/start') return send({ view_id: body.amount === 11 ? 'invalid' : 'e'.repeat(32) })
      if (mode === 'budget')
        return send(
          {
            error: 'device_daily_limit_exceeded',
            request_id: 'limit-001',
            state: 'rejected',
            limits: { per_admin_day: 2000, currency: 'USD', secret: 'never-return' },
          },
          422,
        )
      if (op === 'status')
        return send({
          state: 'active',
          id: device(who),
          account_id: who,
          role: who === 19 ? 'admin' : 'user',
          expires_at: expires,
          assistant: true,
          finance: true,
          balance: true,
          usage: true,
          sensitive_access: true,
        })
      if (op === 'me') return send({ id: who, role: who === 19 ? 'admin' : 'user' })
      if (op === 'actions/admin_execute') {
        if (who !== 19) return send({ error: 'admin_required' }, 403)
        const p = JSON.parse(body.params)
        return send({
          state: body.preview ? 'preview' : 'succeeded',
          operation: body.operation,
          data: { target_user_id: p.path?.id, items: [{ id: 42, value: 1.25 }] },
        })
      }
      if (who !== 17) return send({ error: 'wrong_slot' }, 403)
      if (op === 'actions/billing_export') {
        if (!body.export_id)
          return send({
            status: 'queued',
            export_id: job,
            next_action: 'check_export',
            poll_after_seconds: 1,
          })
        if (mode === 'poll-error') return send({ error: 'export_file_unavailable' }, 422)
        return send({ status: 'completed', export_id: job, row_count: 8, download_available: true })
      }
      if (op === 'actions/recharge_quote')
        return send({
          order_created: false,
          recharge_available: true,
          quote: body.amount ? { credited_amount: 29 } : undefined,
        })
      if (op === 'actions/promotions') return send({ referral: { frozen: 3 } })
      if (op === 'actions/subscriptions')
        return send({ active_count: 0, plans: body.include_plans ? [{ id: 23 }] : [] })
      if (op === 'actions/order_refund_check')
        return send({ order_id: body.order_id === 777 ? 778 : body.order_id, status: mode === 'lost-refund' ? 'REFUND_REQUESTED' : 'COMPLETED', eligible: mode !== 'lost-refund' })
      if (op === 'actions/order_refund_request') {
        if (mode === 'lost-refund') return res.destroy()
        if (mode === 'refund-timeout') return send({ error: 'request_timeout' }, 408)
        if (mode === 'refund-duplicate' || mode === 'refund-rounded') {
          res.writeHead(200, { 'content-type': 'application/json' })
          const target = mode === 'refund-duplicate' ? '41,"order_id":42' : '42.00000000000000001'
          return res.end(`{"order_id":${target},"state":"requested","status":"REFUND_REQUESTED"}`)
        }
        if (mode === 'blocked-refund') return send({ error: 'sensitive_access_required' }, 403)
        return send({
          state: 'requested', order_id: body.order_id, status: 'REFUND_REQUESTED',
          ...(mode === 'refund-false' && { success: false }),
          ...(mode === 'refund-error' && { error: 'failed' }),
        })
      }
      if (op === 'actions/changes_list') return send({ items: [{ category: 'announcement' }], partial: true })
      if (op === 'actions/models') return send({ models: [{ id: 'demo' }] })
      if (op === 'actions/model_capabilities')
        return send({
          key_id: body.key_id,
          group_id: 8,
          model: 'demo',
          basis: 'key_group',
          candidate_endpoints: ['chat', 'messages', 'responses'],
        })
      if (op === 'actions/configure_module')
        return send({
          id: body.key_id,
          group_id: 8,
          operation_id: 'c'.repeat(32),
          key: 'local-test-material-' + body.key_id,
        })
      if (op === 'actions/connection_check' || op === 'actions/probe_module') {
        if (['project', 'env'].includes(body.target)) return send({ error: 'invalid_request' }, 400)
        return send({
          billable_call_verified: op.endsWith('probe_module'),
          state: op.endsWith('probe_module') ? 'probe_succeeded' : 'gateway_visible',
          target: body.target,
          key_id: body.key_id,
          model: body.model,
        })
      }
      return send({ error: 'unexpected_call' }, 400)
    },
  )
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  origin = 'https://127.0.0.1:' + server.address().port
  t.after(() => {
    server.closeAllConnections()
    server.close()
  })
  const env = {
    PATH: process.env.PATH,
    HOME: home,
    USERPROFILE: home,
    SystemRoot: process.env.SystemRoot,
    NODE_EXTRA_CA_CERTS: cert,
    SUBQCL_TEST_ORIGIN: origin,
  }
  const cli = async (args, { cwd = home, error = false, exit, extra = {}, table = false } = {}) => {
    const result = await run(
      process.execPath,
      [path.resolve('test-dist/client.cjs'), '--env', 'dev', ...args],
      { cwd, env: { ...env, ...extra }, timeout: 30000 },
    ).then(
      (r) => ({ ...r, code: 0 }),
      (e) => e,
    )
    assert.equal(result.killed ?? false, false)
    const out = result.stdout.trim(),
      err = result.stderr.trim()
    if (exit != null) assert.equal(result.code, exit, err.slice(0, 160))
    assert.equal(result.code === 0, !error, args[0] + ' ' + result.code + ' ' + err.slice(0, 100))
    assert.equal((error ? out : err).length, 0, 'incorrect output channel: ' + args[0])
    assert.doesNotMatch(out + err, /local-test-material|access_token|refresh_token|device_code/)
    return table ? out : JSON.parse(error ? err : out)
  }
  const signIn = async (id) => {
    actor = id
    const pending = await cli(id === 17 ? ['login', '--start'] : ['switch-account', '--new'])
    await delay(Math.max(1, pending.retry_at * 1000 - Date.now() + 50))
    assert.equal((await cli(['login', '--resume'])).account_id, id)
  }
  return {
    home,
    cli,
    origin,
    traffic,
    env,
    signIn,
    mode: (v) => {
      mode = v
    },
  }
}

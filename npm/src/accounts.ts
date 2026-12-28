import fs from 'node:fs'
import { connectionHint, selectNewLogin, isProduction, pinnedOrigin } from './production'
import { recordPublished } from './update'
import { exactRefundTarget } from './refund-json'
import path from 'node:path'
import { networkFailure } from './diagnostics'
import { deviceInfo } from './device'
import {
  Context,
  Data,
  issue,
  ensureDir,
  Failure,
  atomic,
  fail,
  locked,
  now,
  object,
  pretty,
  read,
  uid,
  version,
} from './core'

export type Slot = 'personal' | 'admin'
export type Transport = (
  method: 'GET' | 'POST',
  path: string,
  body?: Data | string,
  access?: string,
  archive?: boolean,
) => Promise<Data>
type Grant = { access_token: string; refresh_token: string; expires_at: number; access_expires_at: number }
type Entry = Grant & { id: number; role: 'admin' | 'user'; display_name?: string }
type Pair = {
  personal_only?: true
  generation: string
  device_code: string
  user_code: string
  verification_uri: string
  expires_at: number
  interval: number
  next: number
}
type State = {
  site: string
  installation_id: string
  accounts: Record<string, Entry>
  bindings: Partial<Record<Slot, number>>
  pending?: Pair
  unverified?: Grant & { personal_only?: true }
}
export type Lease = {
  slot: Slot
  id: number
  device: string
  call: (name: string, input?: Data) => Promise<Data>
}
const token = /^[0-9a-f]{32}\.[A-Za-z0-9_-]{43}$/
const unbound = (slot: Slot) =>
  fail(slot === 'admin' ? 'admin_login_required' : 'login_required', {
    slot,
    next_action: 'ask_authorization',
    retry: false,
    hint:
      slot === 'admin'
        ? '本站未绑定管理员。仅在本人要求时发起授权，不要换站。'
        : '本站未授权。先询问本人是否连接，禁止自行登录或换站。',
  })
export const route = (name: string): Slot => (name.startsWith('admin_') ? 'admin' : 'personal')
export function http(ctx: Context): Transport {
  return async (method, action, input, access, archive = false) => {
    const headers: Record<string, string> = {
      accept: archive ? 'application/zip' : 'application/json',
      'X-Subqcl-Version': version,
      'X-Subqcl-Delivery': 'private-file',
    }
    if (access) headers.authorization = 'Bearer ' + access
    if (input !== undefined)
      headers['content-type'] =
        typeof input === 'string' ? 'application/x-www-form-urlencoded' : 'application/json'
    const timeout = ['actions/probe_module', 'actions/chat', 'actions/model_probe_run'].includes(action)
      ? 120000
      : 20000
    let res: Response
    try {
      res = await fetch(ctx.site + '/api/v1/device/' + action, {
        method,
        headers,
        redirect: 'error',
        signal: AbortSignal.timeout(timeout),
        body: typeof input === 'string' ? input : JSON.stringify(input),
      })
    } catch (err) {
      networkFailure(err, ctx.env === 'prod' ? await connectionHint(ctx) : undefined)
    }
    const type = res.headers.get('content-type')?.split(';')[0].trim().toLowerCase()
    if (type === 'text/html' || (res.status === 404 && type !== 'application/json')) {
      await res.body?.cancel()
      fail('protocol_error', {
        site: ctx.site,
        http_status: res.status,
        retry: false,
        next_action: 'stop',
        hint:
          ctx.env === 'prod'
            ? await connectionHint(ctx)
            : '本站助手接口不可用。请核对站点或联系站点管理员，勿尝试登录、切站或重试。',
      })
    }
    if (res.status === 200 && access) recordPublished(ctx, res.headers.get('x-subqcl-latest'))
    if (archive && res.status === 200) {
      if (type !== 'application/zip' || !res.body) {
        await res.body?.cancel()
        fail('protocol_error')
      }
      return { stream: res.body, length: Number(res.headers.get('content-length')) }
    }
    if (type !== 'application/json' || !res.body) fail('protocol_error')
    let data: unknown
    try {
      const buf: Buffer[] = []
      let n = 0
      for await (const chunk of res.body as any) {
        n += chunk.length
        if (n > 8 * 1024 * 1024) fail('response_too_large')
        buf.push(chunk)
      }
      const text = Buffer.concat(buf).toString()
      if (res.status === 200 && (action === 'actions/order_refund_request' || action === 'actions/order_refund_check') &&
          !exactRefundTarget(text, false))
        throw new SyntaxError('ambiguous refund target')
      data = JSON.parse(text)
    } catch (err) {
      if (!(err instanceof SyntaxError)) networkFailure(err)
      fail('protocol_error', { retry: false })
    }
    if (!object(data)) fail('protocol_error')
    if (res.status !== 200) {
      const code =
        typeof data.error === 'string' && /^[a-z_]{2,64}$/.test(data.error)
          ? data.error
          : res.status === 429
            ? 'rate_limited'
            : 'operation_failed'
      const detail: Data = { retry: false, http_status: res.status }
      if (Number.isInteger(data.upstream_status) && data.upstream_status >= 400 && data.upstream_status < 600)
        detail.upstream_status = data.upstream_status
      if (['invalid_arguments', 'invalid_request', 'confirmation_required'].includes(code)) {
        for (const k of ['allowed', 'field', 'reason', 'next_action', 'hint'])
          if (data[k] != null) detail[k] = data[k]
      }
      if (code === 'external_read_guard') {
        const seconds = data.retry_after_seconds
        let wait = ''
        if (Number.isSafeInteger(seconds) && seconds > 0) {
          detail.retry_after_seconds = seconds
          wait = seconds < 60 ? `约剩 ${seconds} 秒。` : `约剩 ${Math.ceil(seconds / 60)} 分钟。`
        }
        detail.next_action = 'end_turn'
        detail.executed = false
        detail.hint = `管理账号近期读取过外部内容，本次操作未执行。${wait}紧急操作可由本人在站点后台办理。请勿自动等待、重试或切换工具。`
      }
      if (code === 'insufficient_scope' && data.reason === 'partner_restricted') detail.reason = data.reason
      if (typeof data.request_id === 'string' && /^[a-zA-Z0-9_-]{8,64}$/.test(data.request_id)) {
        detail.request_id = data.request_id
        detail.state = data.state
        if (code !== 'external_read_guard')
          detail.next_action = data.state === 'unknown' || data.state === 'pending' ? 'check_receipt' : 'stop'
      }
      if (['device_limit_exceeded', 'device_daily_limit_exceeded', 'admin_web_required'].includes(code)) {
        detail.execution = 'web'
        detail.next_action = 'open_dashboard'
        if (typeof data.field === 'string' && /^[a-z_]{1,40}$/.test(data.field)) detail.field = data.field
        if (object(data.limits)) {
          detail.limits = Object.fromEntries(
            [
              'per_operation',
              'per_admin_day',
              'promotion_usd_per_day',
              'partner_accounts_per_day',
              'bonus_amount',
              'max_uses',
              'min_uses',
              'aff_rebate_rate_percent',
            ]
              .filter((key) => Number.isFinite(data.limits[key]))
              .map((key) => [key, data.limits[key]]),
          )
          if (data.limits.currency === 'USD') detail.limits.currency = 'USD'
          if (data.limits.timezone === 'Asia/Shanghai') detail.limits.timezone = 'Asia/Shanghai'
        }
      }
      if (code === 'sensitive_access_required' && access)
        Object.assign(detail, {
          manage: ctx.site + '/profile/devices#sensitive-' + access.split('.')[0],
          next_action: 'authorize_sensitive',
        })
      fail(code, detail)
    }
    return data
  }
}
function validateGrant(d: Data, device: string): Grant {
  if (
    !token.test(d.access_token) ||
    !token.test(d.refresh_token) ||
    !d.access_token.startsWith(device + '.') ||
    !d.refresh_token.startsWith(device + '.') ||
    !Number.isSafeInteger(d.access_expires_at) ||
    !Number.isSafeInteger(d.expires_at) ||
    d.access_expires_at <= now() ||
    d.expires_at < d.access_expires_at
  )
    fail('protocol_error')
  return {
    access_token: d.access_token,
    refresh_token: d.refresh_token,
    access_expires_at: d.access_expires_at,
    expires_at: d.expires_at,
  }
}
function handoff(p: Pair, ctx: Context): Data {
  return {
    state: 'authorization_pending',
    next_action: 'show_authorization',
    verification_uri: p.verification_uri,
    resume_command: ctx.cli + ' login --resume',
    verification_uri_complete: p.verification_uri + '#code=' + p.user_code,
    user_code: p.user_code,
    expires_at: p.expires_at,
    retry_at: p.next,
    hint: '立即展示授权链接、备用地址、配对码和期限，结束本轮。本人确认后继续原只读请求。',
  }
}
function identity(s: Data, g: Grant): Entry {
  if (
    s.state !== 'active' ||
    s.id !== g.access_token.split('.')[0] ||
    s.expires_at !== g.expires_at ||
    !Number.isSafeInteger(s.account_id) ||
    s.account_id <= 0 ||
    !['user', 'admin'].includes(s.role)
  )
    fail('identity_mismatch')
  return { ...g, id: s.account_id, role: s.role, display_name: s.display_name }
}
function bind(s: State, e: Entry) {
  s.accounts[e.id] = e
  if (e.role === 'admin') {
    s.bindings.admin = e.id
    s.bindings.personal ??= e.id
  } else {
    s.bindings.personal = e.id
    if (s.bindings.admin === e.id) delete s.bindings.admin
  }
}
function detach(s: State, id: number) {
  for (const k of ['admin', 'personal'] as const) if (s.bindings[k] === id) delete s.bindings[k]
  delete s.accounts[id]
}
function slotInfo(s: State, personalOnly: boolean) {
  const { personal } = s.bindings
  const admin = personalOnly ? undefined : s.bindings.admin
  return {
    bindings: { personal: personal ?? null, admin: admin ?? null },
    slots: {
      personal: visible(s.accounts[personal ?? 0]) ?? null,
      admin: visible(s.accounts[admin ?? 0]) ?? null,
    },
  }
}
function visible(e: Entry | undefined) {
  return (
    e && {
      account_id: e.id,
      role: e.role,
      display_name: e.display_name,
      expires_at: e.expires_at,
      expired: e.expires_at <= now(),
    }
  )
}
function expiredAccess(e: unknown) {
  return e instanceof Failure && e.code === 'access_expired' && e.detail.http_status === 401
}
export class Accounts {
  readonly file: string
  constructor(
    readonly ctx: Context,
    readonly request: Transport = http(ctx),
    readonly personalOnly = false,
  ) {
    this.file = path.join(ctx.root, 'private', 'credentials.json')
  }
  private load(): [State, string | undefined] {
    const raw = read(this.file, true) ?? read(path.join(this.ctx.root, 'sessions.json'), true)
    if (raw === undefined)
      return [{ site: this.ctx.site, installation_id: uid(), accounts: {}, bindings: {} }, raw]
    let s: State
    try {
      s = JSON.parse(raw)
    } catch {
      fail('invalid_store')
    }
    if (!object(s) || !object(s.accounts) || !object(s.bindings)) fail('invalid_store')
    if (
      this.ctx.env === 'prod' &&
      isProduction(s.site) &&
      !Object.keys(s.accounts).length &&
      !s.pending &&
      !s.unverified
    )
      s.site = this.ctx.site
    if (s.site !== this.ctx.site) {
      // Another process may have completed the first production pairing.
      // Never derive a destination from an unverified string in the grant.
      if (this.ctx.env !== 'prod' || !isProduction(s.site) || s.site !== pinnedOrigin(this.ctx))
        fail('invalid_store')
      fail('site_mismatch', {
        retry: false,
        next_action: 'reconnect',
        hint: '本站连接入口已变化，请重新连接本地 MCP。',
      })
    }
    for (const [key, e] of Object.entries(s.accounts)) {
      if (
        !object(e) ||
        !Number.isSafeInteger(e.id) ||
        e.id <= 0 ||
        String(e.id) !== key ||
        !['admin', 'user'].includes(e.role) ||
        !token.test(e.access_token) ||
        !token.test(e.refresh_token)
      )
        fail('invalid_store')
    }
    if (
      s.pending &&
      (s.pending.verification_uri !== this.ctx.site + '/devices' ||
        !/^[0-9a-f]{32}$/.test(s.pending.generation) ||
        !/^[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$/.test(s.pending.user_code))
    )
      fail('invalid_store')
    return [s, raw]
  }
  private async change<T>(cb: (state: State, save: () => void) => Promise<T>) {
    return locked(this.ctx.root, async () => {
      const [s, before] = this.load()
      const legacy = path.join(this.ctx.root, 'sessions.json')
      if (before !== undefined && read(this.file, true) === undefined) {
        ensureDir(path.dirname(this.file))
        if (read(legacy, true) !== before) fail('config_conflict')
        fs.renameSync(legacy, this.file)
      }
      let prev = before
      const save = () => {
        const next = pretty(s)
        if (next !== prev) atomic(this.file, next, prev)
        prev = next
        // Non-authoritative diagnostic snapshot. Never serialize a grant or display name.
        const file = path.join(this.ctx.root, 'status.json')
        const status = pretty({
          personal: s.bindings.personal ?? null,
          admin: s.bindings.admin ?? null,
          pending: !!s.pending || !!s.unverified,
        })
        try {
          const old = read(file, true)
          if (old !== status) atomic(file, status, old)
        } catch {
          /* Diagnostics cannot invalidate a completed login. */
        }
      }
      const result = await cb(s, save)
      save()
      return result
    })
  }
  private form(op: string, body: Record<string, string>) {
    return this.request('POST', op, new URLSearchParams({ client_id: 'subqcl', ...body }).toString())
  }
  adminVisible() {
    if (this.personalOnly) return false
    const [s] = this.load(),
      entry = s.accounts[s.bindings.admin ?? 0]
    return entry?.role === 'admin' && entry.expires_at > now()
  }
  list() {
    const [s, raw] = this.load()
    return {
      site: s.site,
      installation_id: raw ? s.installation_id : undefined,
      ...slotInfo(s, this.personalOnly),
      accounts: Object.values(s.accounts)
        .filter((e) => !this.personalOnly || e.id === s.bindings.personal)
        .map(visible),
      authorization_pending: !!s.pending || !!s.unverified,
    }
  }
  private async fresh(s: State, e: Entry, save: () => void, force = false) {
    if (e.expires_at <= now()) fail('expired_token')
    if (force || e.access_expires_at <= now() + 15) {
      try {
        const d = await this.form('token', { grant_type: 'refresh_token', refresh_token: e.refresh_token })
        const g = validateGrant(d, e.access_token.split('.')[0])
        if (g.expires_at !== e.expires_at) fail('identity_mismatch')
        Object.assign(e, g)
        save()
      } catch (err) {
        if (err instanceof Failure && ['expired_token', 'invalid_grant'].includes(err.code)) {
          detach(s, e.id)
          save()
        }
        throw err
      }
    }
    return e
  }
  private async complete(s: State, save: () => void): Promise<Data | undefined> {
    const p = s.pending
    if (this.personalOnly && ((p && !p.personal_only) || (s.unverified && !s.unverified.personal_only)))
      fail('authorization_pending', { next_action: 'complete_in_original_client' })
    if (p) {
      if (p.expires_at <= now()) {
        delete s.pending
        save()
        fail('expired_token')
      }
      if (p.next > now()) return handoff(p, this.ctx)
      try {
        const reply = await this.form('token', {
          grant_type: 'urn:ietf:params:oauth:grant-type:device_code',
          device_code: p.device_code,
        })
        s.unverified = validateGrant(reply, p.device_code.split('.')[0])
        if (p.personal_only) s.unverified.personal_only = true
        delete s.pending
        save()
      } catch (err) {
        if (!(err instanceof Failure)) throw err
        if (['authorization_pending', 'slow_down'].includes(err.code)) {
          if (err.code === 'slow_down') p.interval = Math.min(p.interval + 5, 300)
          p.next = now() + p.interval + 1
          return handoff(p, this.ctx)
        }
        if (['access_denied', 'expired_token', 'invalid_grant'].includes(err.code)) {
          delete s.pending
          save()
        }
        throw err
      }
    }
    if (!s.unverified) return
    const g = s.unverified
    if (g.expires_at <= now()) {
      delete s.unverified
      save()
      fail('expired_token')
    }
    if (g.access_expires_at <= now() + 15) {
      const reply = await this.form('token', {
        grant_type: 'refresh_token',
        refresh_token: g.refresh_token,
      })
      s.unverified = validateGrant(reply, g.access_token.split('.')[0])
      if (g.personal_only) s.unverified.personal_only = true
      save()
    }
    const status = await this.request('GET', 'status', undefined, s.unverified.access_token)
    const e = identity(status, s.unverified)
    const existing = s.accounts[e.id]
    if (existing && existing.expires_at > now() && existing.access_token !== e.access_token) {
      // An accidental re-pair must not replace a live device or its consent.
      await this.form('revoke', { token: e.refresh_token })
      delete s.unverified
      save()
      fail('account_slot_occupied', { account_id: e.id, next_action: 'bind_existing' })
    }
    if (s.unverified.personal_only) {
      s.accounts[e.id] = e
      s.bindings.personal = e.id
    } else bind(s, e)
    delete s.unverified
    return { ...this.statusView(status), ...slotInfo(s, this.personalOnly) }
  }
  private statusView(d: Data): Data {
    const { id, hostname, device_hint, ...profile } = d
    const scope = [
      'me',
      ...['balance', 'usage', 'finance', 'sensitive_access', 'admin_read', 'admin_access'].filter(
        (k) => d[k] === true,
      ),
    ]
    if (d.assistant) scope.push('keys', 'models')
    if (d.usage) scope.push('records')
    return {
      ...profile,
      scope,
      authenticated: true,
      state: 'authorized',
      site: this.ctx.site,
      device: id.slice(0, 8),
      manage: this.ctx.site + '/profile/devices#sensitive-' + id,
    }
  }
  async login(
    start: boolean,
    add = false,
    waiter?: { generation?: string; shareDevice?: boolean },
  ): Promise<Data> {
    return this.change(async (s, save) => {
      if (waiter?.generation && waiter.generation !== s.pending?.generation)
        fail('authorization_replaced', { next_action: 'check_status' })
      if (waiter && s.pending) waiter.generation = s.pending.generation
      const result = await this.complete(s, save)
      if (result) return result
      const personal = s.accounts[s.bindings.personal ?? 0]
      const slot: Slot =
        !this.personalOnly && !start && (!personal || personal.expires_at <= now()) ? 'admin' : 'personal'
      const current = s.accounts[s.bindings[slot] ?? 0]
      if (!add && current && current.expires_at > now()) {
        await this.fresh(s, current, save)
        let d: Data
        try {
          d = await this.request('GET', 'status', undefined, current.access_token)
        } catch (error) {
          if (!expiredAccess(error)) throw error
          await this.fresh(s, current, save, true)
          d = await this.request('GET', 'status', undefined, current.access_token)
        }
        const e = identity(d, current)
        if (e.id !== current.id) fail('identity_mismatch')
        if (e.role !== 'admin' && s.bindings.admin === e.id) delete s.bindings.admin
        s.accounts[e.id] = e
        if (slot === 'admin' && e.role !== 'admin') {
          save()
          unbound('admin')
        }
        return { ...this.statusView(d), slot, ...slotInfo(s, this.personalOnly) }
      }
      if (!start)
        return { ...slotInfo(s, this.personalOnly), state: 'not_authorized', authenticated: false, sensitive_access: false }
      if (this.ctx.env === 'prod' && !Object.keys(s.accounts).length && !s.pending && !s.unverified) {
        await selectNewLogin(this.ctx)
        s.site = this.ctx.site
        save()
      }
      const d = await this.form('code', deviceInfo(this.ctx, s.installation_id, !!waiter?.shareDevice))
      if (
        !token.test(d.device_code) ||
        !/^[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$/.test(d.user_code) ||
        d.verification_uri !== s.site + '/devices' ||
        !Number.isInteger(d.expires_in) ||
        d.expires_in < 1 ||
        d.expires_in > 600 ||
        !Number.isInteger(d.interval) ||
        d.interval < 1 ||
        d.interval > 60
      )
        fail('protocol_error')
      s.pending = {
        ...(this.personalOnly && { personal_only: true as const }),
        generation: uid(),
        device_code: d.device_code,
        user_code: d.user_code,
        verification_uri: d.verification_uri,
        expires_at: now() + d.expires_in,
        interval: d.interval,
        next: now() + d.interval + 1,
      }
      if (waiter) waiter.generation = s.pending.generation
      return handoff(s.pending, this.ctx)
    })
  }
  async select(id: number, slot?: Slot) {
    if (this.personalOnly) fail('insufficient_scope')
    return this.change(async (s, save) => {
      if (s.pending || s.unverified) fail('authorization_pending')
      const e = s.accounts[id] ?? fail('account_not_saved')
      const d = await this.request('GET', 'status', undefined, (await this.fresh(s, e, save)).access_token)
      const verified = identity(d, e)
      if (verified.id !== id) fail('identity_mismatch')
      if (verified.role !== 'admin' && s.bindings.admin === id) {
        delete s.bindings.admin
        s.accounts[id] = verified
        save()
      }
      if (slot === 'admin' && verified.role !== 'admin') fail('admin_required')
      if (slot) {
        s.accounts[id] = verified
        s.bindings[slot] = id
      } else bind(s, verified)
      return { ...this.statusView(d), bindings: s.bindings }
    })
  }
  doctor() {
    let snapshot: Data = {}
    try {
      snapshot = JSON.parse(read(path.join(this.ctx.root, 'status.json'), true) ?? '{}')
    } catch {
      return { state: 'repair_required', site: this.ctx.site, version }
    }
    const id = (v: unknown) => (Number.isSafeInteger(v) ? v : null)
    const script = path.join(this.ctx.root, 'bin', 'subqcl.cjs')
    return {
      version,
      site: this.ctx.site,
      state: 'checked',
      local_mcp: this.ctx.server,
      cli_argv: [process.execPath, script, ...this.ctx.args],
      installed: read(script, true) !== undefined,
      bindings: { personal: id(snapshot?.personal), admin: this.personalOnly ? null : id(snapshot?.admin) },
      authorization_pending: snapshot?.pending === true,
      snapshot_only: true,
    }
  }
  async revoke(id?: number, slot?: Slot | 'pending') {
    if (this.personalOnly && slot !== 'personal') fail('insufficient_scope')
    if ((id == null) === (slot == null))
      issue('account_id', 'choose_account_id_or_slot', ['personal', 'admin', 'pending'])
    if (slot !== undefined && !['admin', 'personal', 'pending'].includes(slot))
      issue('slot', 'invalid_choice')
    return this.change(async (s) => {
      if (id !== undefined && (!Number.isSafeInteger(id) || id <= 0)) fail('account_not_saved')
      if (slot === 'pending') {
        if (!s.pending && !s.unverified) return { state: 'not_authorized' }
        await this.form('revoke', { token: s.pending?.device_code ?? s.unverified!.refresh_token })
        delete s.pending
        delete s.unverified
      } else {
        if (slot && s.bindings.personal != null && s.bindings.personal === s.bindings.admin)
          issue('account_id', 'shared_grant_requires_account_id')
        const e = s.accounts[id ?? (slot && s.bindings[slot]) ?? 0]
        if (!e) return { state: 'not_authorized' }
        await this.form('revoke', { token: e.refresh_token })
        detach(s, e.id)
        return { state: 'revoked', account_id: e.id, ...slotInfo(s, this.personalOnly) }
      }
      return { state: 'revoked', ...slotInfo(s, this.personalOnly) }
    })
  }
  async lease(slot: Slot, write: boolean): Promise<Lease> {
    if (this.personalOnly && slot !== 'personal') fail('insufficient_scope')
    return this.change(async (s, save) => {
      if (s.pending || s.unverified) {
        if (this.personalOnly && write) fail('authorization_pending')
        if (write) fail('authorization_pending', s.pending ? handoff(s.pending, this.ctx) : {})
        const outcome = await this.complete(s, save)
        if (outcome?.state === 'authorization_pending') {
          save()
          fail('authorization_pending', outcome)
        }
      }
      const e = s.accounts[s.bindings[slot] ?? 0] ?? unbound(slot)
      if (slot === 'admin' && e.role !== 'admin') unbound(slot)
      await this.fresh(s, e, save)
      const device = e.access_token.split('.')[0]
      // Pin both the account and grant for every step, including exports and probes.
      const call = async (name: string, body: Data = {}) => {
        const lookup = (expired?: string) =>
          this.change(async (state, persist) => {
            const current = state.accounts[e.id]
            if (state.bindings[slot] !== e.id || !current || current.access_token.split('.')[0] !== device)
              fail('device_changed')
            await this.fresh(state, current, persist, expired === current.access_token)
            return current.access_token
          })
        const archive = name === 'billing_file' || name === 'admin_billing_file'
        const endpoint =
          name === 'billing_file' ? 'billing_export' : name === 'admin_billing_file' ? 'admin_execute' : name
        const get = ['me', 'status', 'balance', 'usage'].includes(name)
        if (route(name) !== slot && name !== 'status' && name !== 'browser_view') fail('wrong_slot')
        try {
          const token = await lookup()
          const send = (access: string) =>
            this.request(
              get ? 'GET' : 'POST',
              get ? name : name === 'browser_view' ? 'browser/start' : 'actions/' + endpoint,
              get ? undefined : body,
              access,
              archive,
            )
          let result: Data
          try {
            result = await send(token)
          } catch (err) {
            // One refresh for an explicit access expiry on an idempotent read.
            // Never retry an action that may have written or charged anything.
            if (!get || write || !expiredAccess(err)) throw err
            result = await send(await lookup(token))
          }
          if (
            (name === 'me' && result.id !== e.id) ||
            (result.account_id != null && result.account_id !== e.id)
          )
            fail('identity_mismatch')
          if (name === 'status') {
            const verified = identity(result, e)
            if (verified.id !== e.id) fail('identity_mismatch')
            if (slot === 'admin' && verified.role !== 'admin') fail('admin_required')
            return this.statusView(result)
          }
          return result
        } catch (error) {
          if (
            error instanceof Failure &&
            ['admin_required', 'invalid_grant', 'expired_token'].includes(error.code)
          ) {
            await this.change(async (state) => {
              const current = state.accounts[e.id]
              if (current?.access_token.split('.')[0] !== device) return
              if (error.code === 'admin_required') {
                if (state.bindings.admin === e.id) delete state.bindings.admin
                current.role = 'user'
              } else detach(state, e.id)
            })
          }
          throw error
        }
      }
      return { id: e.id, device, slot, call }
    })
  }
}

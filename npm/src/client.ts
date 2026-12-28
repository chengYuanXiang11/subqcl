import { setTimeout as delay } from 'node:timers/promises'
import path from 'node:path'
import { Context, Data, Failure, atomic, fail, issue, now, uid, asError } from './core'
import { Accounts, Lease, route } from './accounts'
import { manualSetup, available, gateway, gatewayStatus } from './gateway'
import { install } from './install'
import { update } from './update'
import { runAdmin, validateSave, exportDelivery } from './delivery'
import { openPage } from './open'
import { tools, tasks, validate } from './tools'

export function enrich(data: Data): Data {
  for (const k of ['expires_at', 'retry_at', 'as_of', 'sensitive_expires_at', 'created_at']) {
    const v = data[k]
    if (!v) continue
    const d = typeof v === 'number' ? new Date(v * 1000) : new Date(v)
    if (!Number.isFinite(d.valueOf())) continue
    const zone = -d.getTimezoneOffset()
    const pad = (n: number) => String(Math.floor(n)).padStart(2, '0')
    data[k + '_local'] =
      new Date(d.getTime() + zone * 60000).toISOString().slice(0, 19) +
      (zone < 0 ? '-' : '+') +
      pad(Math.abs(zone) / 60) +
      ':' +
      pad(Math.abs(zone) % 60)
  }
  if (data.connection) enrich(data.connection)
  if (Array.isArray(data.data?.items)) data.returned_count = data.data.items.length
  if (Array.isArray(data.data)) data.returned_count = data.data.length
  if (data.test_state === 'skipped' && data.backup_id)
    data.test_action = {
      tool: 'gateway_probe',
      target: data.target,
      backup_id: data.backup_id,
      chargeable: true,
      requires_user_request: true,
    }
  return data
}
async function probe(u: Lease, input: Data) {
  if (!input.confirm) return u.call('model_probe_plan', input)
  if (Object.keys(input).length !== 1 || !/^[a-f0-9]{32}$/.test(input.confirm))
    issue('confirm', 'exclusive_plan_id')
  const rows: Data[] = [],
    verified = new Set<string>(),
    summary = { verified: 0, skipped: 0, inconclusive: 0 }
  let total = 1
  for (let index = 0; index < total; index++) {
    try {
      const row = await u.call('model_probe_run', { confirm: input.confirm, index })
      if (
        !Number.isInteger(row.count) ||
        row.count < 1 ||
        row.count > 64 ||
        row.index !== index ||
        (index && row.count !== total)
      )
        fail('protocol_error')
      total = row.count
      if (row.state === 'probe_succeeded' && row.billable_call_verified === true && !row.error && row.model) {
        verified.add(row.model)
        summary.verified++
      } else if (row.state === 'skipped') summary.skipped++
      else summary.inconclusive++
      rows.push(row)
    } catch (e) {
      if (!index) throw e
      return {
        state: 'interrupted',
        partial: true,
        ...asError(e),
        results: rows,
        summary,
        verified_models: verified.size,
        unconfirmed: total - index,
        retry: false,
      }
    }
  }
  return { state: 'completed', results: rows, summary, verified_models: verified.size, retry: false }
}
async function exportUsage(c: Context, u: Lease, input: Data) {
  let csv = '',
    total: number | undefined
  for (let page = 1; page <= 100; page++) {
    const r = await u.call('usage_export', { ...input, page })
    if (
      typeof r.csv !== 'string' ||
      r.page !== page ||
      !Number.isInteger(r.source_total) ||
      r.source_total > 10000
    )
      fail('narrow_time_range')
    if (total !== undefined && total !== r.source_total) fail('usage_changed')
    total = r.source_total
    input = { ...input, start: r.start, end: r.end }
    csv +=
      page === 1
        ? r.csv.replace(/,total_cost,actual_cost\r?\n/, ',total_cost_usd,actual_cost_usd\n')
        : r.csv.slice(r.csv.indexOf('\n') + 1)
    if (!r.more) {
      const file = path.join(c.root, 'exports', 'usage-' + uid() + '.csv')
      atomic(file, csv, undefined)
      return { file, rows: csv.trimEnd().split('\n').length - 1, source_total: total }
    }
  }
  fail('narrow_time_range')
}
export class Client {
  constructor(
    readonly ctx: Context,
    readonly accounts = new Accounts(ctx),
    readonly switchDetector?: () => boolean,
  ) {}
  async setup(action: string, client: string, options: Data = {}) {
    const result = await install(this.ctx, action, client, options)
    if (result.state === 'installed' && action === 'setup') {
      const connection = await this.accounts.login(true)
      result.site = this.ctx.site
      result.connection = connection
      result.next_action = connection.next_action ?? 'account_overview'
      result.hint = connection.hint ?? '使用 account_overview 或按 fallback_argv 查询本站概况。'
    }
    return result
  }
  async preflight(task: string) {
    if (!Object.hasOwn(tasks, task)) issue('task', 'invalid_choice', Object.keys(tasks))
    const spec = tasks[task]
    const out: Data = { site: this.ctx.site, task, ...spec, writes: false, chargeable: !!spec.chargeable }
    let status: Data
    try {
      status = await (await this.accounts.lease(spec.slot, false)).call('status')
    } catch (e) {
      if (e instanceof Failure && ['login_required', 'admin_login_required'].includes(e.code))
        return { ...out, state: e.code, next_action: 'ask_authorization', retry: false }
      throw e
    }
    const missing: string[] = []
    if (spec.slot === 'admin' && status.role !== 'admin')
      return { ...out, state: 'admin_required', next_action: 'bind_admin' }
    if (task === 'billing_export') {
      if (status.is_partner) return { ...out, state: 'insufficient_scope', next_action: 'stop' }
      for (const k of ['finance', 'balance', 'usage']) if (status[k] !== true) missing.push(k)
    }
    if (
      (spec.sensitive && (spec.slot === 'admin' ? !status.admin_access : !status.sensitive_access)) ||
      (task === 'admin_read' && !status.admin_read && !status.admin_access)
    )
      missing.push('sensitive_access')
    Object.assign(out, {
      account_id: status.account_id,
      role: status.role,
      authenticated: true,
      device: status.device,
      sensitive_access: status.sensitive_access,
      sensitive_expires_at: status.sensitive_expires_at,
      missing,
    })
    if (missing.length)
      return {
        ...out,
        state: 'permission_required',
        manage: status.manage,
        next_action: task === 'billing_export' ? 'review_login_scope' : 'authorize_sensitive',
      }
    return {
      ...out,
      state: 'ready',
      next_action:
        task === 'regression'
          ? 'preview_then_confirm'
          : task === 'admin_write'
            ? 'preview'
            : task === 'test_connection'
              ? 'select_snapshot'
              : 'review_inputs',
    }
  }
  async execute(name: string, input: Data, wait?: (value: Data) => void, open = false): Promise<Data> {
    if (!Object.hasOwn(tools, name)) issue('command', 'unknown_or_unavailable')
    const spec = tools[name]
    if (input.target === 'claude-code' && Object.hasOwn(spec.properties, 'target'))
      input = { ...input, target: 'claude' }
    validate(spec, input)
    if (name === 'gateway_check' && input.mode === 'manual') return manualSetup(this.ctx, input.target)
    if (name === 'gateway_check' && input.mode && !input.key_id) issue('key_id', 'required')
    if (name === 'login_start' || name === 'login_resume' || name === 'status') {
      const result = await this.accounts.login(name === 'login_start')
      if (open && name === 'status' && result.state === 'authorized') {
        const lease = await this.accounts.lease(result.slot ?? 'personal', false)
        if (lease.id !== result.account_id || !result.manage.endsWith('#sensitive-' + lease.device))
          fail('device_changed')
        return openPage(this.ctx, name, result, lease)
      }
      return result
    }
    if (name === 'revoke') return this.accounts.revoke(input.account_id, input.slot)
    if (name === 'gateway_status')
      return gatewayStatus(this.ctx, this.accounts.list().bindings.personal ?? undefined)
    if (name === 'gateway_check' && !input.mode)
      return available(this.ctx, input.target, this.switchDetector?.())
    if (name === 'update_notice') return update(this.ctx, input)
    if (name === 'order_refund_request' &&
        ([...input.reason.trim()].length > 256 || input.reason.includes('\0')))
      issue('reason', 'invalid_value')
    let save: string | undefined
    if (name === 'billing_export') {
      save = input.save
      validateSave(this.ctx, save)
      input = { ...input }
      delete input.save
    }
    if (name === 'billing_export' && input.export_id && Object.keys(input).length > 1)
      issue('export_id', 'exclusive')
    const u = await this.accounts.lease(
      route(name),
      spec.mutating && name !== 'admin_execute' ? true : name === 'admin_execute' && !input.preview,
    )
    if (name === 'key_configure' || name.startsWith('gateway_')) {
      const call = () => gateway(this.ctx, u, name, input, this.switchDetector?.())
      try {
        return await call()
      } catch (e) {
        if (!(e instanceof Failure) || e.code !== 'sensitive_access_required' || !wait) throw e
        const handoff = {
          state: 'sensitive_access_required',
          manage: this.ctx.site + '/profile/devices#sensitive-' + u.device,
          next_action: 'authorize_sensitive',
        }
        wait(handoff)
        const end = now() + 300
        while (now() < end) {
          await delay(3000)
          const s = await u.call('status')
          if (s.sensitive_access) return call()
        }
        fail('module_wait_ended')
      }
    }
    if (name === 'model_probe') return probe(u, input)
    if (name === 'export') return exportUsage(this.ctx, u, input)
    if (name === 'report' || name === 'records') {
      const r = await u.call('usage_' + name, input)
      if (name === 'report') {
        for (const obj of [r.current?.sum, r.baseline?.sum])
          if (obj) for (const k of ['actual_cost', 'total_cost']) obj[k] = decimal8(obj[k])
        if (r.actual_cost_change !== undefined) r.actual_cost_change = decimal8(r.actual_cost_change)
      }
      return r
    }
    if (name === 'order_refund_check') {
      const result = await u.call(name, input)
      if (result.order_id !== input.order_id || result.success === false || result.error)
        fail('protocol_error', { retry: false })
      return result
    }
    if (name === 'order_refund_request') {
      try {
        const result = await u.call(name, input)
        if (
          result.order_id !== input.order_id ||
          result.status !== 'REFUND_REQUESTED' ||
          result.state !== 'requested' ||
          result.success === false ||
          result.error
        )
          fail('operation_unconfirmed')
        return result
      } catch (err) {
        const e = asError(err)
        if (e.http_status >= 400 && e.http_status < 500 && e.http_status !== 408 &&
            e.error !== 'operation_unconfirmed') throw err
        // Read the original order after an uncertain write. Never submit again.
        const check = { order_id: input.order_id }
        const observed = await u.call('order_refund_check', check).catch(() => undefined)
        fail('operation_unconfirmed', {
          ...check,
          retry: false,
          next_action: 'order_refund_check',
          ...(observed && !observed.error && observed.success !== false && observed.order_id === input.order_id &&
            typeof observed.status === 'string' && { observed_status: observed.status }),
        })
      }
    }
    let out = name === 'admin_execute' ? await runAdmin(this.ctx, u, input) : await u.call(name, input)
    if (name === 'billing_export' && out.local_download && !open)
      return exportDelivery(this.ctx, u, out, input, save)
    if (name === 'chat' && !out.content?.trim()) fail('empty_completion', { retry: false })
    if (name === 'billing_export' && wait && out.export_id) {
      const end = now() + 60,
        id = out.export_id
      while (out.next_action === 'check_export' && now() < end) {
        await delay(Math.min(10, Math.max(1, Number(out.poll_after_seconds) || 5)) * 1000)
        try {
          const next = await u.call(name, { export_id: id })
          if (next.export_id !== id) fail('protocol_error')
          out = next
        } catch (e) {
          const { error, network_stage, network_code, http_status } = asError(e)
          out = { ...out, poll_error: error, network_stage, network_code, http_status, retry: false }
          break
        }
      }
    }
    if (wait && name === 'billing_export' && out.next_action === 'check_export' && !out.poll_error) {
      out = { ...out, poll_error: 'poll_timeout', retry: false }
    }
    if (
      name === 'billing_export' &&
      out.next_action === 'check_export' &&
      /^[0-9a-f-]{36}$/.test(out.export_id)
    )
      out.resume_command = this.ctx.cli + ' billing export --export-id ' + out.export_id + ' --wait'
    if (route(name) === 'admin') out.actor_account_id = u.id
    if (open) return openPage(this.ctx, name, out, u, input)
    return out
  }
}
function decimal8(v: unknown) {
  const s = String(v)
  if (!/^-?\d+(?:\.\d{1,8})?$/.test(s)) return s
  const [n, decimal = ''] = s.split('.')
  return n + '.' + decimal.padEnd(8, '0')
}

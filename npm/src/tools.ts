import specs from './spec.json'
import aliases from './aliases.json'
import { Data, fail, issue, object, parse, Context, version } from './core'
import type { Slot } from './accounts'

export interface Spec {
  description: string
  properties: Record<string, { type: string; enum?: string[]; description?: string }>
  required: string[]
  mutating: boolean
}
export const tools: Record<string, Spec> = specs
export const names: Record<string, string> = aliases
export const schema = (s: Spec) => ({
  type: 'object' as const,
  additionalProperties: false,
  properties: s.properties,
  required: s.required,
})
export const visibleTools = (admin: boolean) =>
  Object.keys(tools).filter((n) => !n.startsWith('admin_') || admin)
export const tasks: Record<string, { slot: Slot; tool: string; sensitive?: boolean; chargeable?: boolean }> =
  {
    connect: { slot: 'personal', tool: 'key_configure', sensitive: true, chargeable: true },
    configure_only: { slot: 'personal', tool: 'key_configure', sensitive: true },
    test_connection: { slot: 'personal', tool: 'gateway_probe', sensitive: true, chargeable: true },
    regression: { slot: 'personal', tool: 'model_probe', sensitive: true, chargeable: true },
    chat: { slot: 'personal', tool: 'chat', sensitive: true, chargeable: true },
    key_create: { slot: 'personal', tool: 'key_create', sensitive: true },
    billing_export: { slot: 'personal', tool: 'billing_export' },
    admin_read: { slot: 'admin', tool: 'admin_execute' },
    admin_write: { slot: 'admin', tool: 'admin_execute', sensitive: true },
  }
const flag = (field: string) => '--' + field.replaceAll('_', '-')
export function help(ctx: Context, name: string, s: Spec) {
  const keys = Object.keys(s.properties)
  const flag_options = Object.fromEntries(
    keys.map((k) => {
      const p = s.properties[k]
      return [
        flag(k),
        { type: p.type, description: p.description, allowed: p.enum, required: s.required.includes(k) },
      ]
    }),
  )
  const flags =
    name === 'pricing'
      ? ctx.cli + ' pricing --search glm-5.3'
      : [
          ctx.cli,
          name,
          ...keys.map((k) => {
            const form = flag(k) + (s.properties[k].type === 'boolean' ? '' : ' ' + k.toUpperCase())
            return s.required.includes(k) ? form : '[' + form + ']'
          }),
        ].join(' ')
  const examples: Data =
    name === 'billing_export'
      ? {
          wait_command: flags + ' --wait',
          resume_command: ctx.cli + ' billing export --export-id <export_id> --wait',
        }
      : {}
  return {
    ...examples,
    command: name,
    description: s.description,
    mutating: s.mutating,
    required: s.required,
    fields: Object.fromEntries(keys.map((k) => [k, s.properties[k].type])),
    flag_options,
    inputSchema: schema(s),
    flags,
    syntax: flags,
  }
}
export function reference(ctx: Context) {
  return {
    version,
    site: ctx.site,
    commands: Object.fromEntries(visibleTools(false).map((n) => [n, help(ctx, n, tools[n])])),
    aliases: Object.fromEntries(Object.entries(names).filter(([k]) => !k.startsWith('admin '))),
    preflight_tasks: Object.keys(tasks).filter((n) => !n.startsWith('admin_')),
  }
}
function distance(left: string, right: string) {
  let row = Array.from({ length: right.length + 1 }, (_, i) => i)
  for (let i = 0; i < left.length; i++) {
    const next = [i + 1]
    for (let j = 0; j < right.length; j++)
      next.push(Math.min(row[j + 1] + 1, next[j] + 1, row[j] + Number(left[i] !== right[j])))
    row = next
  }
  return row[right.length]
}
function unknown(key: string, allowed: string[]) {
  const candidate = key.length < 65 && key.length > 2 ? allowed.find((k) => distance(key, k) <= 2) : undefined
  fail('invalid_arguments', {
    field: /^[a-z][a-z0-9_]{0,40}$/.test(key) ? key : 'flag',
    reason: 'unknown_flag',
    allowed,
    did_you_mean: candidate,
    next_action: 'correct_arguments',
  })
}
export function validate(s: Spec, data: Data) {
  if (!object(data)) issue('arguments', 'invalid_object')
  for (const [k, v] of Object.entries(data)) {
    if (!Object.hasOwn(s.properties, k)) unknown(k, Object.keys(s.properties))
    const { type, enum: allowed } = s.properties[k]
    if (
      type === 'integer'
        ? !Number.isSafeInteger(v) || v < 1
        : type === 'number'
          ? !Number.isFinite(v) || v < 0
          : typeof v !== type
    )
      issue(k, 'invalid_type', [type])
    if (type === 'string' && (!v.trim() || v.length > 65536)) issue(k, 'invalid_value')
    if (allowed && !allowed.includes(v)) issue(k, 'invalid_choice', allowed)
  }
  for (const k of s.required) if (!Object.hasOwn(data, k)) issue(k, 'required')
  return data
}
export function flags(s: Spec, args: string[]) {
  if (args.length === 1 && args[0].trimStart().startsWith('{')) {
    // JSON.parse accepts duplicate keys and rounds numbers before validation.
    if (s === tools.order_refund_request || s === tools.order_refund_check)
      issue('order_id', 'use_explicit_order_id_flag')
    return validate(s, parse(args[0]))
  }
  const data: Data = Object.create(null)
  for (let i = 0; i < args.length; i++) {
    const a = args[i],
      at = a.indexOf('=')
    const key = (at < 0 ? a : a.slice(0, at)).slice(2).replaceAll('-', '_')
    if (!a.startsWith('--') || !Object.hasOwn(s.properties, key)) unknown(key, Object.keys(s.properties))
    if (Object.hasOwn(data, key)) issue(key, 'duplicate')
    const t = s.properties[key].type
    let v = at < 0 ? undefined : a.slice(at + 1)
    if (v === undefined) {
      if (t === 'boolean' && (!args[i + 1] || args[i + 1].startsWith('--'))) v = 'true'
      else v = args[++i]
    }
    if (v === undefined || v.startsWith('--')) issue(key, 'missing_value')
    if (t === 'boolean') {
      if (!['true', 'false'].includes(v)) issue(key, 'invalid_boolean', ['true', 'false'])
      data[key] = v === 'true'
    } else if (t === 'integer' || t === 'number') {
      if (t === 'integer' && !/^[1-9]\d*$/.test(v)) issue(key, 'invalid_type', ['integer'])
      if (!/^(?:0|[1-9]\d*)(?:\.\d+)?$/.test(v)) issue(key, 'invalid_number')
      data[key] = Number(v)
    } else data[key] = v
  }
  return validate(s, data)
}
export function localSpec(fields: string, description = ''): Spec {
  const props: Spec['properties'] = {},
    required: string[] = []
  for (const item of fields.split(' ').filter(Boolean)) {
    const [k, type = 'string'] = item.replace(/^!/, '').split(':')
    if (item.startsWith('!')) required.push(k)
    props[k] = { type }
  }
  return { properties: props, required, description, mutating: false }
}
const id = '!id:integer',
  page = 'page:integer page_size:integer'
const userFields =
  ' username is_partner:boolean is_test_account:boolean balance:number concurrency:integer rpm_limit:number tpm_limit:number priority:number allowed_groups restrict_public_groups:boolean notes'
const billFields =
  ' start_time end_time timezone group_id:integer ungrouped:boolean model billing_type group_by'
export const shortcuts: Record<string, [string, string, 'path' | 'body' | 'query']> = {
  'users keys': ['users.keys', id + ' ' + page, 'query'],
  'users subscriptions': ['users.subscriptions', id + ' ' + page, 'query'],
  'users partner-preview': ['users.partner-preview', id, 'path'],
  'billing summary': ['billing.summary', id + billFields, 'query'],
  'billing breakdown': ['billing.breakdown', id + billFields, 'query'],
  'billing entries': ['billing.entries', id + billFields + ' cursor ' + page, 'query'],
  'billing filters': ['billing.filters', id + billFields, 'query'],
  'billing export': ['billing.export', id + billFields, 'body'],
  'billing status': ['billing.status', id + ' !export_id', 'path'],
  'billing download': ['billing.download', id + ' !export_id', 'path'],
  'changes list': ['changes.list', 'period start end timezone category page:integer', 'query'],
  'users list': ['users.list', 'search email ' + page + ' status role', 'query'],
  'users get': ['users.get', id, 'path'],
  'users create': ['users.create', '!email credit_limit:number' + userFields, 'body'],
  'users update': ['users.update', id + ' status' + userFields, 'body'],
  'users enable': ['users.update', id, 'body'],
  'users disable': ['users.update', id, 'body'],
  'users credit': ['users.credit', id + ' !balance:number', 'body'],
  'users usage': ['users.usage', id + ' period', 'query'],
  'users balance-history': ['users.balance-history', id + ' ' + page, 'query'],
  'orders list': ['orders.list', page + ' user_id:integer status order_no', 'query'],
  'groups list': ['groups.list', page + ' search', 'query'],
  'subscriptions list': ['subscriptions.list', page + ' user_id:integer group_id:integer status', 'query'],
  dashboard: ['dashboard', '', 'query'],
  'users count': ['dashboard', '', 'query'],
  'ops status': [
    'ops.status',
    'period timezone time_range start_time end_time platform group_id:integer',
    'query',
  ],
}
export function shortcut(key: string, args: string[]) {
  const [operation, fields, area] = shortcuts[key]
  const spec = localSpec(fields + ' preview:boolean request_id confirmation_id')
  if (operation === 'ops.status')
    spec.properties.time_range.enum = ['5m', '30m', '1h', '6h', '24h', '7d', '30d']
  if (operation === 'ops.status' || operation === 'changes.list')
    spec.properties.period.enum = ['today', 'yesterday', 'last_week']
  if (operation === 'users.usage') spec.properties.period.enum = ['day', 'week', 'month', 'all']
  if (args.includes('--help')) return { spec }
  const { preview, request_id, confirmation_id, id, export_id, ...values } = flags(spec, args)
  if (
    operation === 'ops.status' &&
    values.period &&
    (values.start_time || values.end_time || values.time_range)
  )
    issue('period', 'exclusive')
  if (operation === 'ops.status' && (values.start_time || values.end_time)) {
    if (values.time_range || !values.start_time || !values.end_time)
      issue('time_range', 'use_duration_or_both_dates')
    const dates = [values.start_time, values.end_time]
    if (dates.some((v) => !/(?:Z|[+-]\d\d:\d\d)$/.test(v) || !Number.isFinite(Date.parse(v))))
      issue('start_time', 'expected_rfc3339')
    const span = Date.parse(values.end_time) - Date.parse(values.start_time)
    if (span <= 0 || span > 30 * 86400000) issue('end_time', 'expected_range_up_to_30_days')
  }
  if (key === 'users enable' || key === 'users disable')
    values.status = key.endsWith('enable') ? 'active' : 'disabled'
  const params: Data = {}
  if (id) params.path = { id, ...(export_id ? { export_id } : {}) }
  if (values.allowed_groups) {
    const raw = values.allowed_groups
    if (raw !== '[]' && !/^[1-9]\d*(,[1-9]\d*)*$/.test(raw))
      issue('allowed_groups', 'expected_comma_separated_ids')
    const ids = raw === '[]' ? [] : raw.split(',').map(Number)
    if (ids.some((n: number) => !Number.isSafeInteger(n)) || new Set(ids).size !== ids.length)
      issue('allowed_groups', 'invalid_ids')
    values.allowed_groups = ids
  }
  if (Object.keys(values).length) params[area] = values
  const input: Data = { operation, params: JSON.stringify(params) }
  if (preview !== undefined) input.preview = preview
  if (request_id) input.request_id = request_id
  if (confirmation_id) input.confirmation_id = confirmation_id
  return { input }
}

import { Context, Data, issue } from './core'
import { help, localSpec, names, tools, visibleTools } from './tools'
import { exitCodes } from './diagnostics'

// One public spelling for each action. MCP identifiers and historic aliases are accepted silently.
export const hosts = [
  'setup',
  'install',
  'uninstall',
  'doctor',
  'mcp install',
  'mcp check',
  'mcp repair',
  'skills install',
  'skills sync',
]
const operations: Record<string, string> = {
  site: 'site list | site default prod|pre|dev|subb|clear',
  login: 'login [--start | --resume | --wait] [--open | --no-open] [--share-device]',
  'accounts list': 'accounts list',
  'accounts bind': 'accounts bind --slot personal|admin --account-id ID',
  'accounts revoke': 'accounts revoke (--account-id ID | --slot personal|admin|pending)',
  'switch-account': 'switch-account --new | --account-id ID [--slot personal|admin]',
  preflight: 'preflight --task TASK',
  'backup list': 'backup list',
  rollback: 'rollback --id ID | --target TARGET',
  'gateway disconnect': 'gateway disconnect --target TARGET | --id ID',
  'ccswitch status': 'ccswitch status',
  update:
    'update --check [--client CLIENT] | --client CLIENT --version X.Y.Z --confirm | --later VERSION | --skip VERSION',
  mcp: 'mcp',
  help: 'help [all | TOPIC]',
  docs: 'docs --json',
}
const special: Record<string, string> = {
  'gateway connect': 'gateway_connect',
  'gateway verify': 'gateway_verify',
  'gateway disconnect': 'gateway_disconnect',
  'accounts bind': 'accounts_bind',
  'accounts list': 'accounts_list',
  'accounts revoke': 'accounts_revoke',
  'accounts switch': 'accounts_switch',
  'backup list': 'backup_list',
}
export function resolveCommand(args: string[]) {
  const first = args.shift()!
  const key = first + ' ' + args[0]
  const mapping = Object.hasOwn(names, key)
    ? names[key]
    : Object.hasOwn(special, key)
      ? special[key]
      : hosts.includes(key)
        ? key
        : undefined
  if (mapping) {
    args.shift()
    return mapping
  }
  if (first === 'accounts') return 'accounts_list'
  if (first === 'permissions') return 'status'
  if (first === 'gateway_doctor') return 'gateway_status'
  return first
}
function byTask(name: string) {
  const word = name.split(' ')[0]
  if (['gateway', 'ccswitch', 'key', 'keys', 'backup', 'rollback'].includes(word)) return 'gateway'
  if (['billing', 'report', 'usage', 'export', 'transactions', 'records'].includes(word)) return 'billing'
  if (['orders', 'promotions', 'recharge', 'recharges', 'subscriptions', 'redeem', 'balance', 'wallet'].includes(word))
    return 'purchase'
  if (['model', 'models', 'available', 'groups', 'changes', 'pricing', 'quotas', 'chat'].includes(word))
    return 'models'
  if (['help', 'update', 'setup', 'install', 'uninstall', 'mcp', 'doctor', 'diagnose', 'docs'].includes(word))
    return 'setup'
  return word === 'admin' ? 'admin' : 'accounts'
}
export function commandIndex(admin: boolean, topic?: string) {
  const { commands, ...info } = catalog(admin)
  const topics: string[] = [...new Set(commands.map(byTask))].sort()
  if (topic && topic !== 'all' && !topics.includes(topic))
    issue('topic', 'invalid_choice', [...topics, 'all'])
  if (topic === 'all') return { commands, ...info, topics }
  if (topic) return { commands: commands.filter((n) => byTask(n) === topic), topic }
  const primary = [
    'setup',
    'login',
    'status',
    'accounts list',
    'account overview',
    'recharge quote',
    'billing',
    'models offers',
    'gateway check',
    'update',
  ]
  if (admin) primary.push('admin catalog')
  return { commands: primary, topics, usage: ['help TOPIC', 'help all', 'COMMAND --help'] }
}
export function catalog(admin: boolean) {
  const canonical = visibleTools(admin)
    .filter((n) => !['login_start', 'login_resume'].includes(n))
    .map((n) =>
      n.startsWith('order_refund_')
        ? 'orders refund-' + n.slice('order_refund_'.length)
        : n.startsWith('model_') && Object.hasOwn(names, 'models ' + n.slice(6))
          ? 'models ' + n.slice(6)
          : (Object.keys(names).find((k) => names[k] === n && k === n.replaceAll('_', ' ')) ?? n),
    )
  return {
    commands: [
      ...new Set([
        ...canonical,
        ...Object.keys(operations),
        'gateway connect',
        'gateway verify',
        ...hosts.filter((name) => !name.includes(' ')),
      ]),
    ].sort(),
    global_options: [
      '--env prod|dev|subb|pre',
      '--region cn|global (production preference)',
      '--format json|pretty|table|markdown',
      '--fields NAME,...',
      '--help',
      '--version',
    ],
    exit_codes: exitCodes,
  }
}
const actionFlags: Record<string, string[]> = {
  gateway_rotate: ['--wait'],
  gateway_probe: ['--wait'],
  billing_export: ['--wait', '--open', '--no-open'],
  gateway_connect: ['--wait', '--dry-run'],
  gateway_check: ['--dry-run'],
  key_configure: ['--wait', '--dry-run'],
  status: ['--open', '--no-open'],
  recharge_quote: ['--open', '--no-open'],
  subscriptions: ['--open', '--no-open'],
}
export function switchesFor(cmd: string, args: string[]) {
  const allowed = Object.hasOwn(actionFlags, cmd) ? actionFlags[cmd] : []
  const result = new Set<string>()
  for (let i = 0; i < args.length; ) {
    const v = args[i]
    if (!allowed.includes(v)) {
      i++
      continue
    }
    if (result.has(v)) issue(v, 'duplicate')
    result.add(v)
    args.splice(i, 1)
  }
  if (result.has('--open') && result.has('--no-open')) issue('open', 'exclusive')
  if (result.has('--wait') && result.has('--dry-run')) issue('wait', 'exclusive')
  return result
}
export function cliHelp(c: Context, cmd: string, extras: Data) {
  const op =
    Object.entries(special).find(([, n]) => n === cmd)?.[0] ??
    (cmd === 'ccswitch_status' ? 'ccswitch status' : cmd)
  if (Object.hasOwn(operations, op)) return { usage: operations[op], ...extras }
  if (hosts.includes(cmd)) {
    const s = hostSpec(cmd)
    return { ...help(c, cmd, s), ...extras }
  }
  const spec = cmd === 'gateway_connect' || cmd === 'gateway_verify' ? tools.gateway_check : tools[cmd]
  if (!Object.hasOwn(tools, cmd) && cmd !== 'gateway_connect' && cmd !== 'gateway_verify')
    issue('command', 'unknown_or_unavailable')
  const flags = actionFlags[cmd] ?? []
  return {
    ...help(c, cmd, spec),
    ...(cmd === 'gateway_connect'
      ? { mutating: true, description: '直连写配置前加 --dry-run 只读预检。' }
      : {}),
    cli_options: flags,
    ...extras,
  }
}
export function hostSpec(cmd: string) {
  const s = localSpec(cmd === 'uninstall' ? '!client remove_skill:boolean confirm:boolean' : 'client')
  s.mutating = !['doctor', 'mcp check'].includes(cmd)
  s.description = '使用 --client CLIENT 选择宿主。多个宿主用逗号分隔。'
  return s
}

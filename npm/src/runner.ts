import fs from 'node:fs'
import { boundSite, requireSite, setDefault, siteList } from './sites'
import path from 'node:path'
import { exitCode } from './diagnostics'
import { resolveCommand, catalog, commandIndex, hosts, cliHelp, hostSpec, switchesFor } from './commands'
import { openPage } from './open'
import { setTimeout as delay } from 'node:timers/promises'
import { Server } from '@modelcontextprotocol/sdk/server/index.js'
import { StdioServerTransport } from '@modelcontextprotocol/sdk/server/stdio.js'
import { ListToolsRequestSchema, CallToolRequestSchema } from '@modelcontextprotocol/sdk/types.js'
import { Client, enrich } from './client'
import { Accounts } from './accounts'
import { checkedStdin } from './stdio'
import { Data, asError, fail, issue, now, version, read } from './core'
import {
  tools,
  flags,
  help,
  localSpec,
  reference,
  shortcuts,
  shortcut,
  schema,
  tasks,
  visibleTools,
} from './tools'
import { clients } from './install'
import { switchStatus, verifyGateway } from './gateway'
import { list, rollback } from './files'
import { update, offerUpdate } from './update'

async function attachNotice(app: Client, name: string, result: Data) {
  if (
    result.error ||
    result.poll_error ||
    result.state === 'authorization_pending' ||
    [
      'gateway_status',
      'update_notice',
      'update',
      'login_start',
      'login_resume',
      'login',
      'revoke',
      'accounts_revoke',
    ].includes(name)
  )
    return
  if (
    !Object.hasOwn(tools, name) &&
    !['admin', 'gateway_connect', 'gateway_verify', 'preflight'].includes(name)
  )
    return
  const notice = await offerUpdate(app.ctx)
  if (notice) {
    result.meta = { ...result.meta, update: notice }
    result.update_notice = `TOK 助手有新版本 ${notice.available}，当前为 ${notice.current}，是否现在更新？`
  }
}

async function serve(app: Client) {
  const managed = !!boundSite(__filename)
  const server = new Server(
    { name: 'subqcl', version },
    {
      capabilities: { tools: { listChanged: true } },
      ...(managed && {
        instructions: `当前站点为 ${app.ctx.env}。仅本人明确选站才传 site_env。未指定且无默认站点就询问本人，不试探其他站点。收到 update_notice 时在答复末尾提示一次。`,
      }),
    },
  )
  server.setRequestHandler(ListToolsRequestSchema, async () => ({
    tools: visibleTools(app.accounts.adminVisible()).map((name) => {
      const t = tools[name]
      return {
        name,
        description: t.description,
        inputSchema: managed
          ? {
              ...schema(t),
              properties: {
                ...t.properties,
                site_env: { type: 'string', enum: [app.ctx.env] },
              },
            }
          : schema(t),
        annotations: { readOnlyHint: !t.mutating },
      }
    }),
  }))
  server.setRequestHandler(CallToolRequestSchema, async (req) => {
    const { name } = req.params
    try {
      const input = { ...req.params.arguments }
      if (managed) {
        requireSite(app.ctx, input.site_env)
        delete input.site_env
      }
      const before = app.accounts.adminVisible()
      const result = enrich(await app.execute(name, input))
      await attachNotice(app, name, result)
      if (before !== app.accounts.adminVisible()) await server.sendToolListChanged().catch(() => {})
      return {
        ...(result.error || result.poll_error ? { isError: true } : {}),
        content: [{ type: 'text', text: JSON.stringify(result) }],
      }
    } catch (e) {
      return { isError: true, content: [{ type: 'text', text: JSON.stringify(enrich(asError(e))) }] }
    }
  })
  await server.connect(new StdioServerTransport(checkedStdin()))
}
function printFailure(result: Data) {
  process.stderr.write(JSON.stringify(result) + '\n')
  process.exitCode = exitCode(result)
}
const print = (o: Data) => process.stdout.write(JSON.stringify(o) + '\n')
async function run(app: Client, words: string[]): Promise<Data> {
  const c = app.ctx
  if (words[0] === 'docs' && words.length === 2 && words[1] === '--json')
    return { ...reference(c), cli: catalog(false) }
  // A quoted zsh help query is always read-only. Do not split arbitrary inputs.
  if (words.length === 1 && /^[a-z_][a-z0-9_-]*(?: [a-z_][a-z0-9_-]*)* --help$/.test(words[0]))
    words = words[0].split(' ')
  const wantHelp = words.at(-1) === '--help'
  const args = wantHelp ? words.slice(0, -1) : words.slice()
  if (!args.length || (args[0] === 'help' && !wantHelp)) {
    if (args.length > 2) issue('topic', 'unexpected')
    const admin = app.accounts.adminVisible()
    return {
      version,
      site: c.site,
      local_mcp: c.server,
      ...commandIndex(admin, args[1]),
    }
  }
  if (wantHelp && args[0] === 'admin' && args.length === 1) {
    if (!app.accounts.adminVisible()) fail('admin_required', { next_action: 'bind_admin' })
    return {
      commands: [
        'admin catalog',
        'admin execute',
        'admin receipt',
        ...Object.keys(shortcuts).map((k) => 'admin ' + k),
      ],
    }
  }
  if (args[0] === 'admin' && args[1] === 'receipt') {
    if (wantHelp) return { usage: 'admin receipt --request-id ID', mutating: false }
    const { request_id } = flags(localSpec('!request_id'), args.slice(2))
    return app.execute('admin_execute', { operation: 'status', request_id })
  }
  if (args[0] === 'admin' && !['catalog', 'execute'].includes(args[1])) {
    const key = Object.hasOwn(shortcuts, args.slice(1, 3).join(' ')) ? args.slice(1, 3).join(' ') : args[1]
    if (!Object.hasOwn(shortcuts, key)) issue('command', 'unknown_or_unavailable')
    const params = words.slice(key.split(' ').length + 1)
    const passwordFile = key === 'users create' ? options(params, '--password-file') : undefined
    const resolved = shortcut(key, params)
    if (resolved.spec) {
      if (!app.accounts.adminVisible()) fail('admin_login_required')
      return {
        ...help(c, 'admin ' + key, resolved.spec),
        ...(key === 'users create'
          ? {
              cli_options: ['--password-file PRIVATE_FILE'],
              hint: '不传则自动生成，初始密码只写本机私有文件。',
            }
          : {}),
      }
    }
    if (passwordFile) {
      // macOS exposes its system temp roots as /var and /tmp symlinks.
      // Keep the file and all user-controlled path components under lstat checks.
      const absolute = path.resolve(passwordFile)
      const canonical =
        process.platform === 'darwin' ? absolute.replace(/^\/(var|tmp)\//, '/private/$1/') : absolute
      const value = read(canonical, true)?.replace(/\r?\n$/, '')
      if (!value || /[\r\n]/.test(value) || Buffer.byteLength(value) > 72)
        issue('password_file', 'invalid_value')
      const data = JSON.parse(resolved.input.params)
      data.body.password = value
      resolved.input.params = JSON.stringify(data)
    }
    return app.execute('admin_execute', resolved.input)
  }
  const alias = args.slice(0, 2).join(' ')
  const cmd = resolveCommand(args)
  if (wantHelp) {
    if (cmd.startsWith('admin_') && !app.accounts.adminVisible()) fail('admin_required')
    return cliHelp(
      c,
      cmd,
      hosts.includes(cmd)
        ? { clients: clients(c) }
        : cmd === 'preflight'
          ? {
              tasks: Object.keys(tasks).filter((n) => !n.startsWith('admin_') || app.accounts.adminVisible()),
              writes: false,
            }
          : {},
    )
  }
  if (cmd === 'site') {
    if (args.length === 1 && args[0] === 'list') return siteList(c)
    if (args.length === 2 && args[0] === 'default') return setDefault(c, args[1])
    issue('site', 'expected_list_or_default')
  }
  if (cmd === 'login') {
    const allowed = ['--start', '--wait', '--resume', '--open', '--no-open', '--share-device']
    if (args.some((a) => !allowed.includes(a))) issue('login', 'invalid_choice', allowed)
    if (new Set(args).size !== args.length) issue('login', 'duplicate')
    if (
      args.filter((a) => ['--start', '--wait', '--resume'].includes(a)).length > 1 ||
      (args.includes('--no-open') && args.includes('--open')) ||
      (args.includes('--resume') && args.includes('--share-device'))
    )
      issue('login', 'exclusive')
    const waiter = { shareDevice: args.includes('--share-device') }
    let result = await app.accounts.login(!args.includes('--resume'), false, waiter)
    if (args.includes('--open')) await openPage(c, cmd, result)
    if (args.includes('--wait') && result.state === 'authorization_pending') {
      print(enrich(result))
      while (result.state === 'authorization_pending') {
        await delay(Math.max(1, result.retry_at - now()) * 1000)
        result = await app.accounts.login(false, false, waiter)
      }
    }
    return result
  }
  if (cmd === 'ccswitch_status' || cmd === 'backup_list') {
    if (args.length) issue('arguments', 'unexpected')
    if (cmd === 'ccswitch_status') return switchStatus(app.switchDetector?.())
    return { backups: list(c).map((s) => ({ backup_id: s.id, target: s.target, state: s.state })) }
  }
  if (cmd === 'doctor' && (args.length === 0 || (args.length === 1 && args[0] === '--json')))
    return app.accounts.doctor()
  if (cmd === 'accounts_revoke') return app.execute('revoke', flags(tools.revoke, args))
  if (cmd === 'accounts_list') {
    if (args.length) issue('arguments', 'unexpected')
    return app.accounts.list()
  }
  if (['switch-account', 'switch_account', 'accounts_switch', 'accounts_bind'].includes(cmd)) {
    if (args.length === 1 && args[0] === '--new' && cmd !== 'accounts_bind')
      return app.accounts.login(true, true)
    const d = flags(localSpec('!account_id:integer slot'), args)
    if ((cmd === 'accounts_bind' || d.slot) && !['admin', 'personal'].includes(d.slot))
      issue('slot', 'invalid_choice', ['admin', 'personal'])
    return app.accounts.select(d.account_id, d.slot)
  }
  if (cmd === 'preflight') return app.preflight(flags(localSpec('!task'), args).task)
  if (hosts.includes(cmd)) {
    const d = flags(hostSpec(cmd), args)
    return app.setup(cmd, d.client, d)
  }
  if (cmd === 'update') {
    if (!args.length) issue('update', 'expected_action', ['--check', '--confirm', '--skip', '--later'])
    if (['--skip', '--later'].includes(args[0]) && args.length === 2)
      return update(c, { action: args[0].slice(2), version: args[1] })
    const d = flags(localSpec('client confirm:boolean check:boolean version'), args)
    if (!d.check && !d.confirm) issue('update', 'expected_action', ['--check', '--confirm'])
    return update(c, { ...d, action: d.check ? 'check' : 'update' })
  }
  if (cmd === 'rollback' || cmd === 'gateway_disconnect') {
    const d = flags(localSpec('id target'), args)
    if (Boolean(d.id) === Boolean(d.target)) issue('target', 'choose_id_or_target')
    if (d.target === 'claude-code') d.target = 'claude'
    const id = d.id ?? list(c).find((s) => s.state === 'applied' && s.target === d.target)?.id
    if (!id) fail('snapshot_required')
    return rollback(c, id)
  }
  const switches = switchesFor(cmd, args)
  const wait = switches.has('--wait')
  const dry = switches.has('--dry-run')
  if (alias === 'ccswitch import') args.unshift('--mode', 'ccswitch')
  if (cmd === 'gateway_connect' || cmd === 'gateway_verify') {
    const input = flags(tools.gateway_check, args)
    if (input.target === 'claude-code') input.target = 'claude'
    if (cmd === 'gateway_verify') {
      const accountID = app.accounts.list().bindings.personal ?? fail('login_required')
      return verifyGateway(c, accountID, input)
    }
    if (!dry && cmd === 'gateway_connect' && input.mode === 'direct') {
      if (!input.model) issue('model', 'required_for_mode')
      delete input.mode
      return app.execute('key_configure', input, wait ? print : undefined)
    }
    return app.execute('gateway_check', input)
  }
  if (!Object.hasOwn(tools, cmd)) issue('command', 'unknown_or_unavailable')
  if (
    ['gateway_probe', 'gateway_diagnose'].includes(cmd) &&
    args[0] &&
    !args[0].startsWith('-') &&
    !args[0].startsWith('{')
  ) {
    if (args.length > 2) issue('arguments', 'too_many')
    return app.execute(
      cmd,
      { target: args[0], ...(args[1] ? { backup_id: args[1] } : {}) },
      wait ? print : undefined,
    )
  }
  if (args.length === 1 && args[0] === '-') args[0] = fs.readFileSync(0, 'utf8')
  const input = flags(tools[cmd], args)
  if (dry && cmd === 'key_configure')
    return app.execute('gateway_check', { target: 'env', ...input, mode: 'direct' })
  return app.execute(cmd, input, wait ? print : undefined, switches.has('--open'))
}
function options(args: string[], flag: string) {
  const i = args.findIndex((x) => x === flag || x.startsWith(flag + '='))
  if (i < 0) return
  if (args.slice(i + 1).some((x) => x === flag || x.startsWith(flag + '='))) issue(flag, 'duplicate')
  const v = args[i] === flag ? args.splice(i, 2)[1] : args.splice(i, 1)[0].slice(flag.length + 1)
  if (!v || v.startsWith('--')) issue(flag, 'missing_value')
  return v
}
export async function launch(app: Client, args: string[]) {
  try {
    if (args[0] === '--personal-only') {
      args.shift()
      app = new Client(app.ctx, new Accounts(app.ctx, app.accounts.request, true))
    }
    if (args.length === 1 && args[0] === 'mcp') {
      await serve(app)
      return
    }
    if (args.length === 1 && args[0] === '--version') {
      console.log(version)
      return
    }
    if (args.includes('--help') && args.indexOf('--help') !== args.length - 1) issue('help', 'expected_last')
    const fields = options(args, '--fields')?.split(',')
    const format = options(args, '--format') ?? 'json'
    if (!['pretty', 'table', 'json', 'markdown'].includes(format)) issue('format', 'invalid_choice')
    if (fields?.some((f) => !/^[A-Za-z0-9_]{1,64}$/.test(f))) issue('fields', 'invalid_choice')
    let result = enrich(await run(app, args))
    if (result.error || result.poll_error) return printFailure(result)
    if (args.length && !args.includes('--help') && args[0] !== 'help')
      await attachNotice(app, resolveCommand([...args]), result)
    if (fields && !result.connection && !result.error && result.state !== 'authorization_pending') {
      const keep = new Set([
        ...fields,
        'state',
        'site',
        'hint',
        'next_action',
        'manage',
        'browser',
        'file',
        'password_file',
        'download_confirmed',
        'download_error',
        'password_delivery',
        'download_page',
        'purchase_page',
        'recharge_page',
        'resume_command',
        'warnings',
        'warning_codes',
        'partial',
        'coverage',
        'changed',
        'backup_id',
        'test_state',
        'export_id',
        'status',
        'retry',
        'order_id',
        'account_id',
        'actor_account_id',
        'request_id',
        'confirmation_id',
        'target_user_id',
        'target_ids',
        'changes',
        'plan_id',
        'poll_error',
        'update_notice',
        'bindings',
      ])
      result = Object.fromEntries(Object.entries(result).filter(([k]) => keep.has(k)))
    }
    if (format === 'markdown') console.log('```json\n' + JSON.stringify(result, null, 2) + '\n```')
    else if (format === 'table') {
      const rows = result.items ?? result.data?.items ?? result
      console.table(rows)
      if (rows !== result && result.update_notice) console.log(result.update_notice)
    } else console.log(JSON.stringify(result, null, format === 'pretty' ? 2 : 0))
  } catch (e) {
    printFailure(enrich(asError(e)))
  }
}

import { execFileSync } from 'node:child_process'
import path from 'node:path'
import { parse as parseToml, stringify as toml } from 'smol-toml'
import {
  projectRoot,
  Context,
  Data,
  fail,
  issue,
  object,
  read,
  pretty,
  hash,
  now,
  uid,
  asError,
} from './core'
import { Lease } from './accounts'
import { hostPaths } from './install'
import { Change, Snapshot, changes, configLock, list, matches, jsonConfig } from './files'

const protocols: Record<string, string> = {
  workbuddy: 'chat',
  opencode: 'chat',
  claude: 'messages',
  codex: 'responses',
  'codex-desktop': 'responses',
}
const direct = ['workbuddy', 'opencode', 'claude', 'codex', 'codex-desktop', 'env', 'project']
const switchClients = [
  'workbuddy',
  'opencode',
  'claude',
  'codex',
  'grokbuild',
  'gemini',
  'agy',
  'openclaw',
  'hermes',
  'pi',
  'mcode',
  'kimi',
  'dsh',
  'omp',
  'copilot',
  'zcode',
]
const modelPattern = /^[\w][\w.\/:+@-]{0,255}$/
export function switchStatus(forced?: boolean) {
  let registered = forced ?? false
  if (forced === undefined) {
    try {
      if (process.platform === 'darwin') {
        const code =
          'ObjC.import("AppKit");const u=$.NSWorkspace.sharedWorkspace.URLForApplicationToOpenURL($.NSURL.URLWithString("ccswitch://v1/import"));if(!u.isNil()&&!ObjC.unwrap(u.path).includes("/.Trash/")) ObjC.unwrap($.NSBundle.bundleWithURL(u).bundleIdentifier)'
        registered =
          execFileSync('/usr/bin/osascript', ['-l', 'JavaScript', '-e', code], {
            timeout: 1800,
            stdio: ['ignore', 'pipe', 'ignore'],
          })
            .toString()
            .trim() === 'com.ccswitch.desktop'
      } else if (process.platform === 'win32') {
        const registry = path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'reg.exe')
        registered = ['HKCU\\Software\\Classes\\ccswitch', 'HKCR\\ccswitch'].some((key) => {
          try {
            // Read only the protocol registration, never launch the associated command.
            const result = execFileSync(registry, ['query', key, '/ve'], {
              timeout: 1500,
              windowsHide: true,
              stdio: ['ignore', 'pipe', 'ignore'],
            })
            return /\bREG_(?:EXPAND_)?SZ\b\s+[^\r\n]+/i.test(result.toString())
          } catch {
            return false
          }
        })
      } else if (process.platform === 'linux') {
        registered = /^(cc-switch|com.ccswitch.desktop)\.desktop$/.test(
          execFileSync('/usr/bin/xdg-mime', ['query', 'default', 'x-scheme-handler/ccswitch'], {
            timeout: 1500,
            stdio: ['ignore', 'pipe', 'ignore'],
          })
            .toString()
            .trim(),
        )
      }
    } catch {}
  }
  return {
    ccswitch_detected: registered,
    ccswitch_handler: registered ? 'registered' : 'unknown',
    ccswitch_install_url: 'https://github.com/farion1231/cc-switch/releases',
  }
}
function safeLabel(label: unknown) {
  return typeof label === 'string' && !/(?:^|[^a-z0-9])sk-|sk-[a-z0-9_-]{20,}/i.test(label)
    ? label.trim().replace(/\s+/g, ' ')
    : ''
}
function workEntries(raw: string | undefined) {
  const rows = JSON.parse(raw || '[]', (_name, value) => {
    if (typeof value === 'number' && Number.isInteger(value) && !Number.isSafeInteger(value))
      fail('unsafe_config')
    return value
  })
  if (!Array.isArray(rows) || rows.some((x) => !object(x) || typeof x.id !== 'string' || !x.id))
    fail('unsafe_config')
  return rows as Data[]
}
function entry(s: Snapshot) {
  if (!s.file || (s.target === 'project' && s.file !== path.join(projectRoot(), '.env.local'))) return false
  if (s.target !== 'workbuddy') return matches(s)
  if (s.state !== 'applied') return false
  const rows = workEntries(read(s.file)).filter((x) => x.id === s.model)
  return rows.length === 1 && s.entryHash === hash(JSON.stringify(rows[0]))
}
function existing(c: Context, u: Lease, target: string, id?: string, model?: string) {
  const rows = list(c).filter(
    (s) =>
      s.account_id === u.id &&
      s.target === target &&
      (!id || id === s.id) &&
      (!model || model === s.model) &&
      entry(s),
  )
  if (rows.length > 1) fail('snapshot_ambiguous')
  if (!rows.length) fail('snapshot_required')
  return rows[0]
}
export function gatewayStatus(c: Context, user?: number) {
  const backups = list(c)
    .filter((s) => s.state !== 'restored' && (!s.account_id || s.account_id === user))
    .map((s) => ({
      backup_id: s.id,
      target: s.target,
      model: s.model,
      key_id: s.key_id,
      group_id: s.group_id,
      created_at: Math.floor(s.created_at / 1000),
      files_match: matches(s),
      entry_matches: entry(s),
      state: s.state,
      rollback: c.cli + ' rollback --id ' + s.id,
    }))
  return { version, site: c.site, writes: false, backups, runtime_verified: false }
}
import { version } from './core'

function config(c: Context, u: Lease, t: string, k: number) {
  if (t === 'project') {
    const dir = projectRoot()
    try {
      execFileSync('git', ['check-ignore', '-q', '.env.local'], {
        cwd: dir,
        stdio: 'ignore',
        timeout: 3000,
      })
    } catch {
      fail('project_not_private')
    }
    return path.join(dir, '.env.local')
  }
  if (t === 'opencode') return hostPaths(c, t).file
  if (t === 'codex-desktop') return hostPaths(c, t).file
  const codex = t === 'codex' ? hostPaths(c, t).file : undefined
  const name = 'tok' + (c.env === 'prod' ? '' : '-' + c.env)
  const targets: Record<string, string> = {
    env: path.join(c.root, 'keys', String(u.id), String(k) + '.env'),
    claude: '.claude/settings.json',
    workbuddy: '.workbuddy/models.json',
    codex: path.join(path.dirname(codex ?? c.home), name + '.config.toml'),
  }
  if (!Object.hasOwn(targets, t)) issue('target', 'unsupported_target', direct)
  const dest = path.resolve(c.home, targets[t])
  if (codex) {
    const base = parseToml(read(codex) ?? '') as Data
    if (base.profile === name || base.profiles?.[name] || base.model_providers?.[name])
      fail('config_conflict')
  }
  return dest
}

async function choose(u: Lease, target: string, key_id: number, requested?: string) {
  let model = requested ?? ''
  if (model && !modelPattern.test(model)) issue('model', 'invalid_name')
  if (!model || ['project', 'env'].includes(target)) {
    const { models } = await u.call('models', { key_id })
    if (!models?.length || (model && !models.some((m: Data) => m.id === model))) fail('model_unavailable')
    if (['project', 'env'].includes(target)) return { model, group_id: 0 } as Data
    if (!model && models.length !== 1) fail('model_required')
    model = model || models[0].id
  }
  if (!modelPattern.test(model) || ['__proto__', 'constructor', 'prototype'].includes(model))
    issue('model', 'invalid_name')
  const caps = await u.call('model_capabilities', { key_id, model })
  const protocol = protocols[target] ?? (target === 'gemini' || target === 'agy' ? 'gemini' : 'chat')
  if (caps.model !== model || caps.key_id !== key_id || !(caps.group_id > 0)) fail('protocol_error')
  if (caps.basis === 'non_text') fail('protocol_mismatch')
  if (!['key_group', 'group_routes'].includes(caps.basis) || !caps.candidate_endpoints?.length)
    fail('protocol_unverified')
  if (!caps.candidate_endpoints.includes(protocol)) fail('protocol_mismatch')
  return caps
}
function createFiles(
  c: Context,
  u: Lease,
  target: string,
  k: number,
  model: string,
  label: string,
  key: string,
  prior?: Snapshot,
  supportsTools?: boolean,
) {
  const file = config(c, u, target, k),
    before = read(file),
    entries: Change[] = []
  let after: string, entryHash: string | undefined, launch: string | undefined
  if (prior && file !== prior.file) fail('config_conflict')
  if (target === 'workbuddy') {
    const rows = workEntries(before),
      matched = rows.filter((r) => r.id === model)
    if (matched.length > 1 || (matched.length && !prior)) fail('config_conflict')
    const row: Data = {
      ...matched[0],
      id: model,
      name: label,
      vendor: 'Custom',
      url: c.site + '/v1/chat/completions',
      apiKey: key,
      useCustomProtocol: false,
    }
    if (typeof supportsTools === 'boolean') row.supportsToolCall = supportsTools
    if (matched[0]) rows[rows.indexOf(matched[0])] = row
    else rows.push(row)
    after = pretty(rows)
    entryHash = hash(JSON.stringify(row))
  } else if (target === 'claude') {
    const doc = jsonConfig(before),
      env = (doc.env ??= {})
    if (
      !object(env) ||
      env.ANTHROPIC_API_KEY ||
      (!prior && ['ANTHROPIC_BASE_URL', 'ANTHROPIC_AUTH_TOKEN', 'ANTHROPIC_MODEL'].some((k) => k in env))
    )
      fail('config_conflict')
    Object.assign(env, { ANTHROPIC_BASE_URL: c.site, ANTHROPIC_AUTH_TOKEN: key, ANTHROPIC_MODEL: model })
    env.CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC ??= '1'
    after = pretty(doc)
  } else if (target === 'project' || target === 'env') {
    if (before && !prior && /^\s*(?:export\s+)?TOK_API_KEY\s*=/m.test(before)) fail('config_conflict')
    const line = 'TOK_API_KEY=' + key
    after = prior
      ? (before ?? '').replace(/^TOK_API_KEY=.*$/m, line)
      : (before ? before.trimEnd() + '\n' : '') + line + '\n'
  } else {
    const tokenPath = path.join(c.root, 'keys', String(u.id), uid() + '.token')
    entries.push({ file: tokenPath, after: key })
    const suffix = c.env === 'prod' ? '' : '-' + c.env
    if (target === 'opencode') {
      const doc = jsonConfig(before),
        providers = (doc.provider ??= {})
      const id = 'tok' + suffix
      if (!object(providers) || doc.providers || (providers[id] && !prior)) fail('config_conflict')
      providers[id] = {
        npm: '@ai-sdk/openai-compatible',
        name: 'TOK' + suffix,
        options: { baseURL: c.site + '/v1', apiKey: '{file:' + tokenPath.replaceAll('\\', '/') + '}' },
        models: { [model]: { name: model } },
      }
      after = pretty(doc)
    } else {
      const desktop = target === 'codex-desktop'
      const id = (desktop ? 'tok-desktop' : 'tok') + suffix
      const provider = {
        name: 'TOK' + suffix,
        base_url: c.site + '/v1',
        wire_api: 'responses',
        auth: {
          command: process.execPath,
          args: ['-e', 'process.stdout.write(require("node:fs").readFileSync(process.argv[1]))', tokenPath],
        },
      }
      if (!desktop) {
        if (before && !prior) fail('config_conflict')
        after = toml({ model_provider: id, model, model_providers: { [id]: provider } }) + '\n'
        launch = 'codex --profile ' + id
      } else {
        const doc: Data = parseToml(before ?? '')
        if (doc.model_providers?.[id] && !prior) fail('config_conflict')
        const marker = '# TOK ' + id
        const section =
          marker +
          '\n' +
          toml({ model_providers: { [id]: provider } }).replace(/^\[model_providers\]\s*/, '') +
          '\n' +
          marker +
          ' end\n'
        if (prior) {
          const idx = before!.indexOf(marker + '\n'),
            end = before!.indexOf(marker + ' end\n', idx)
          if (idx < 0 || end < 0) fail('config_conflict')
          after = before!.slice(0, idx) + section + before!.slice(end + marker.length + 5)
        } else after = (before ?? '') + '\n' + section
        parseToml(after)
      }
    }
  }
  entries.push({ file, before, after })
  return { entries, file, entryHash, launch }
}
async function inspect(u: Lease, s: Snapshot, probe: boolean, operation?: string): Promise<Data> {
  if (!entry(s) || !s.credentialHash) fail('configuration_changed')
  if (s.target === 'project' || s.target === 'env') {
    if (probe) fail('protocol_unverified')
    return {
      state: 'files_verified',
      target: s.target,
      key_id: s.key_id,
      backup_id: s.id,
      file_verified: true,
      entry_verified: true,
      runtime_verified: false,
      billable_call_verified: false,
      writes: false,
    }
  }
  const payload: Data = {
    key_id: s.key_id,
    target: s.target,
    model: s.model,
    credential_digest: s.credentialHash,
    group_id: s.group_id,
  }
  if (probe) payload.binding = s.id
  if (operation) payload.request_id = operation
  const out = await u.call(probe ? 'probe_module' : 'connection_check', payload)
  if (out.key_id !== s.key_id || out.model !== s.model || out.target !== s.target) fail('protocol_error')
  const verified = probe && out.state === 'probe_succeeded' && out.billable_call_verified === true
  return {
    ...out,
    ...(verified && {
      hint: '本地配置条目与单次模型实测均已通过。请在目标客户端新开会话并选择该模型，如未显示请重启客户端。',
    }),
    backup_id: s.id,
    file_verified: matches(s),
    entry_verified: true,
    runtime_verified: false,
    retry: false,
  }
}
export function manualSetup(c: Context, target: string) {
  const protocol = protocols[target]
  const base = protocol === 'messages' ? c.site : c.site + '/v1'
  return {
    site: c.site,
    mode: 'manual',
    state: 'manual_setup_required',
    target,
    writes: false,
    keys_url: c.site + '/zh/workspace?panel=keys',
    base_url: base,
    protocol: protocol ?? 'check_client',
    endpoint:
      protocol === 'chat' ? base + '/chat/completions' : protocol ? c.site + '/v1/' + protocol : undefined,
    next_action: 'configure_host',
    hint: '请本人在本站密钥页选择密钥，在目标客户端填写密钥和模型。勿将密钥发到对话中。',
    runtime_verified: false,
  }
}
export function available(c: Context, target: string, registered?: boolean) {
  const choices = ['manual']
  if (switchClients.includes(target)) choices.unshift('ccswitch')
  if (direct.includes(target)) choices.unshift('direct')
  return {
    target,
    choices,
    site: c.site,
    state: 'choose_method',
    writes: false,
    keys_url: c.site + '/zh/workspace?panel=keys',
    credential_hint: '禁止粘贴凭据。请本人选择密钥编号。',
    ...switchStatus(registered),
  }
}
export function verifyGateway(c: Context, accountID: number, args: Data) {
  if (!direct.includes(args.target) || (args.mode && args.mode !== 'direct')) issue('mode', 'expected_direct')
  if (!args.key_id) issue('key_id', 'required')
  const candidates = list(c).filter(
    (s) => s.account_id === accountID && s.target === args.target && s.state === 'applied',
  )
  const snapshot = candidates.find((s) => s.key_id === args.key_id && (!args.model || s.model === args.model))
  const valid = snapshot && entry(snapshot)
  const state = !candidates.length
    ? 'not_configured'
    : !snapshot
      ? 'different_configuration'
      : valid
        ? 'files_verified'
        : 'configuration_changed'
  return {
    state,
    target: args.target,
    writes: false,
    account_id: accountID,
    backup_id: snapshot?.id,
    model: snapshot?.model,
    files_verified: !!valid,
    runtime_verified: false,
    billable_call_verified: false,
  }
}
export async function gateway(
  c: Context,
  u: Lease,
  name: string,
  a: Data,
  registered?: boolean,
): Promise<Data> {
  const target = a.target ?? 'env',
    rotate = name === 'gateway_rotate'
  if (name === 'gateway_diagnose' || name === 'gateway_probe')
    return inspect(u, existing(c, u, target, a.backup_id), name === 'gateway_probe')
  if (name === 'gateway_check' && a.mode === 'manual') return manualSetup(c, target)
  if (!a.key_id) issue('key_id', 'required')
  const prior = rotate ? existing(c, u, target, a.backup_id) : undefined
  const caps = await choose(u, target, a.key_id, prior?.model || a.model)
  const model = caps.model
  const details: Data = {
    site: c.site,
    target,
    model,
    key_id: a.key_id,
    group_id: caps.group_id,
    supports_tools: caps.supports_tools,
    display_name: model + (safeLabel(caps.key_name) ? ' · ' + safeLabel(caps.key_name) : ''),
    model_check: 'candidate',
    billable_call_verified: false,
    runtime_verified: false,
  }
  if (name === 'gateway_check') {
    const pending = available(c, target, registered)
    if (!pending.choices.includes(a.mode)) issue('mode', 'invalid_choice', pending.choices)
    if (a.mode === 'ccswitch') {
      const q = new URLSearchParams({
        app: target,
        key: String(a.key_id),
        group: String(caps.group_id),
        model,
        until: String(now() + 300),
      })
      return {
        ...pending,
        ...details,
        mode: a.mode,
        activation_state: 'unknown',
        preserve_default: true,
        import_state: 'not_confirmed',
        ...(pending.ccswitch_detected
          ? {
              state: 'import_confirmation_required',
              next_action: 'confirm_import',
              url: c.site + '/profile/devices#tok-import?' + q,
            }
          : { state: 'ccswitch_unavailable' }),
      }
    }
    if (a.mode === 'direct') {
      const previous = list(c).find(
        (s) => s.account_id === u.id && s.target === target && s.model === model && entry(s),
      )
      // Exercise the same host and conflict checks without requesting a credential.
      createFiles(
        c,
        u,
        target,
        a.key_id,
        model,
        details.display_name,
        'preview',
        previous,
        caps.supports_tools,
      )
    }
    return { ...pending, ...details, state: 'checked', mode: a.mode }
  }
  if (!direct.includes(target)) issue('target', 'invalid_choice', direct)
  const input = { key_id: a.key_id, target, model, group_id: caps.group_id }
  const result = await configLock(c, async () => {
    if (prior && !entry(prior)) fail('configuration_changed')
    const previous =
      prior ??
      list(c).find((s) => s.account_id === u.id && s.target === target && s.model === model && entry(s))
    createFiles(c, u, target, a.key_id, model, details.display_name, 'preview', previous, caps.supports_tools)
    const saved = await u.call('configure_module', input)
    if (
      saved.id !== a.key_id ||
      !/^[-\w]+$/.test(saved.key) ||
      !saved.key ||
      !/^[a-f0-9]{32}$/.test(saved.operation_id) ||
      (caps.group_id && saved.group_id !== caps.group_id)
    )
      fail('protocol_error')
    const credentialHash = hash(saved.key)
    if (previous && !entry(previous)) fail('configuration_changed')
    if (!rotate && previous && previous.credentialHash !== credentialHash) fail('config_conflict')
    const keyName = safeLabel(saved.key_name).includes(saved.key) ? '' : safeLabel(saved.key_name)
    const display_name = model + (keyName ? ' · ' + keyName : '')
    const base = {
      ...details,
      state: 'configured',
      display_name,
      credential_changed: previous?.credentialHash !== credentialHash,
    }
    if (previous && previous.credentialHash === credentialHash && !rotate)
      return { out: { ...base, changed: false, backup_id: previous.id, file: previous.file }, saved }
    const draft = createFiles(
      c,
      u,
      target,
      a.key_id,
      model,
      display_name,
      saved.key,
      previous,
      caps.supports_tools,
    )
    const changed = changes(
      c,
      {
        file: draft.file,
        entryHash: draft.entryHash,
        credentialHash,
        account_id: u.id,
        target,
        model,
        key_id: a.key_id,
        group_id: caps.group_id,
      },
      draft.entries,
    )
    return {
      out: {
        ...base,
        file: draft.file,
        launch: draft.launch,
        ...changed,
        backup_id: changed.backup_id ?? previous?.id,
      },
      saved,
    }
  })
  const out: Data = result.out
  if (target === 'codex-desktop') {
    out.provider = 'tok-desktop' + (c.env === 'prod' ? '' : '-' + c.env)
    out.activation_hint = '重新打开 Codex，选择已注册提供商，在新会话核对模型。'
  }
  if (!protocols[target]) return out
  try {
    const bound = existing(c, u, target, out.backup_id)
    out.post_check = await inspect(u, bound, false)
    if (!out.changed || !out.credential_changed) out.test_state = 'unchanged'
    else if (out.post_check.state !== 'gateway_visible') out.test_state = 'check_failed'
    else if (a.skip_probe) out.test_state = 'skipped'
    else {
      out.test = await inspect(u, bound, true, result.saved.operation_id)
      out.test_state = out.test.state
      out.billable_call_verified = out.test.billable_call_verified
      if (out.test_state === 'probe_succeeded' && out.billable_call_verified === true)
        out.hint = out.test.hint
    }
  } catch (e) {
    out.test = asError(e)
    out.test_state = !out.post_check
      ? 'check_failed'
      : [
            'pricing_unavailable',
            'probe_budget_exceeded',
            'sensitive_access_required',
            'configuration_changed',
          ].includes(out.test.error)
        ? 'skipped'
        : 'unconfirmed'
  }
  return out
}

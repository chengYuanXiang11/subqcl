import path from 'node:path'
import { regionFile } from './production'
import { defaultFile, installedSites, hostSkills } from './sites'
import { spawnSync } from 'node:child_process'
import { isDeepStrictEqual } from 'node:util'
import { parse as parseToml, stringify as toml } from 'smol-toml'
import { atomic, Context, Data, Failure, fail, hash, issue, object, pretty, read, version } from './core'
import { changes, Change, configLock, jsonConfig } from './files'

function profiles(c: Context): Record<string, [string, string?]> {
  const home = c.home,
    config = path.join(home, '.config')
  const user =
    process.platform === 'darwin'
      ? path.join(home, 'Library', 'Application Support')
      : process.platform === 'win32'
        ? process.env.APPDATA || path.join(home, 'AppData', 'Roaming')
        : config
  const codexHome = process.env.CODEX_HOME || path.join(home, '.codex')
  const codex = path.join(codexHome, 'config.toml')
  const openCode =
    process.env.OPENCODE_CONFIG_DIR || path.join(process.env.XDG_CONFIG_HOME || config, 'opencode')
  const copilot = process.env.COPILOT_HOME || path.join(home, '.copilot')
  const gemini = path.join(process.env.GEMINI_CLI_HOME || home, '.gemini')
  return {
    workbuddy: ['.workbuddy/mcp.json', '.workbuddy'],
    codex: [codex, '.agents'],
    'codex-desktop': [codex, '.agents'],
    claude: ['.claude.json', '.claude'],
    'claude-desktop': [path.join(user, 'Claude', 'claude_desktop_config.json')],
    opencode: [path.join(openCode, 'opencode.json'), openCode],
    'copilot-cli': [path.join(copilot, 'mcp-config.json'), copilot],
    cursor: ['.cursor/mcp.json', '.cursor'],
    gemini: [path.join(gemini, 'settings.json'), gemini],
    vscode: [path.join(user, 'Code', 'User', 'mcp.json'), '.agents'],
    openclaw: ['.openclaw/openclaw.json', '.openclaw'],
    windsurf: ['.codeium/windsurf/mcp_config.json'],
    'qoder-cli': ['.qoder/settings.json', '.qoder'],
    'codebuddy-cli': ['.codebuddy/.mcp.json', '.codebuddy'],
  }
}
export function clients(c: Context) {
  return Object.keys(profiles(c))
}
// Node's platform path implementation handles drive letters, case and UNC
// shares. A different Windows volume yields an absolute relative() result.
export function underHome(home: string, file: string, paths = path) {
  const relative = paths.relative(home, file)
  return (
    relative !== '' &&
    relative !== '..' &&
    !relative.startsWith('..' + paths.sep) &&
    !paths.isAbsolute(relative)
  )
}
export function hostPaths(c: Context, client: string) {
  if (!Object.hasOwn(profiles(c), client)) issue('client', 'unknown_client', clients(c))
  const [config, dir] = profiles(c)[client]
  if (
    (client === 'openclaw' && process.env.OPENCLAW_CONFIG_PATH) ||
    (client === 'opencode' && process.env.OPENCODE_CONFIG)
  )
    fail('host_managed_mcp')
  const file = path.resolve(c.home, config)
  const root = dir && path.resolve(c.home, dir)
  if (
    (['opencode', 'gemini', 'copilot-cli', 'codex', 'codex-desktop'].includes(client) &&
      !path.isAbsolute(config)) ||
    !underHome(c.home, file) ||
    (root && !underHome(c.home, root))
  )
    fail('unsafe_config')
  if (
    (client === 'opencode' && read(file + 'c') !== undefined) ||
    (client === 'codebuddy-cli' && read(path.join(c.home, '.codebuddy/mcp.json')) !== undefined)
  )
    fail('config_conflict')
  return { file, dir: root && path.join(root, 'skills', 'subqcl') }
}
function mcpEdit(c: Context, client: string, source: string | undefined, script: string, remove: boolean) {
  const cmd = process.execPath,
    args = [script, ...c.args, 'mcp'],
    name = c.server
  const entry: Data =
    client === 'opencode' ? { type: 'local', command: [cmd, ...args], enabled: true } : { command: cmd, args }
  // smol-toml parses tables with null prototypes. Match that representation
  // for both new and previously managed entries without relaxing equality.
  const tomlHost = client === 'codex' || client === 'codex-desktop'
  if (tomlHost) Object.setPrototypeOf(entry, null)
  if (['claude', 'vscode', 'qoder-cli', 'codebuddy-cli'].includes(client)) entry.type = 'stdio'
  if (client === 'copilot-cli') Object.assign(entry, { type: 'local', env: {}, tools: ['*'] })
  const managed = (prev: Data) => {
    if (isDeepStrictEqual(prev, entry)) return true
    if (!object(prev)) return false
    const prevScript = client === 'opencode' ? prev.command?.[1] : prev.args?.[0]
    if (
      !prevScript ||
      typeof prevScript !== 'string' ||
      path.dirname(prevScript) !== path.dirname(script) ||
      !/^subqcl-[a-f0-9]{24}\.cjs$/.test(path.basename(prevScript))
    )
      return false
    const old = Object.assign(Object.create(Object.getPrototypeOf(entry)), entry),
      node = client === 'opencode' ? prev.command?.[0] : prev.command
    if (typeof node !== 'string' || !path.isAbsolute(node)) return false
    if (client === 'opencode') old.command = [node, prevScript, ...c.args, 'mcp']
    else {
      old.command = node
      old.args = [prevScript, ...c.args, 'mcp']
    }
    return isDeepStrictEqual(old, prev)
  }
  if (tomlHost) {
    const raw = source ?? ''
    let doc: Data
    try {
      doc = parseToml(raw)
    } catch {
      fail('unsafe_config')
    }
    const previous = doc.mcp_servers?.[name]
    if ((!previous && remove) || (!remove && isDeepStrictEqual(previous, entry))) return source
    if (previous && !managed(previous)) fail('config_conflict')
    const header = '[mcp_servers.' + name + ']'
    const block = header + '\n' + toml(entry) + '\n'
    const pattern = new RegExp(
      '^\\[mcp_servers\\.' + name + '\\][^\\n]*\\n[\\s\\S]*?(?=^\\[|(?![\\s\\S]))',
      'm',
    )
    const next = previous ? raw.replace(pattern, () => (remove ? '' : block)) : raw.trimEnd() + '\n\n' + block
    doc.mcp_servers ??= Object.create(null)
    if (remove) delete doc.mcp_servers[name]
    else doc.mcp_servers[name] = entry
    if (!Object.keys(doc.mcp_servers).length) delete doc.mcp_servers
    if (!isDeepStrictEqual(parseToml(next), doc)) fail('config_conflict')
    return next
  }
  const doc = jsonConfig(source)
  const owner = client === 'openclaw' ? (doc.mcp ??= {}) : doc
  if (!object(owner)) fail('unsafe_config')
  const field = client === 'vscode' ? 'servers' : client === 'opencode' ? 'mcp' : 'mcpServers'
  const servers = (owner[field] ??= {})
  if (!object(servers)) fail('unsafe_config')
  if (Object.hasOwn(servers, name) && !managed(servers[name])) fail('config_conflict')
  if (remove) {
    if (!Object.hasOwn(servers, name)) return source
    delete servers[name]
  } else {
    if (isDeepStrictEqual(servers[name], entry)) return source
    servers[name] = entry
  }
  return pretty(doc)
}
function verify(c: Context, script: string) {
  const input =
    [
      {
        id: 1,
        method: 'initialize',
        params: {
          protocolVersion: '2025-03-26',
          clientInfo: { name: 'subqcl-setup', version },
          capabilities: {},
        },
      },
      { method: 'notifications/initialized' },
      { id: 2, method: 'tools/list', params: {} },
      { id: 3, method: 'tools/call', params: { name: 'gateway_status', arguments: { site_env: c.env } } },
    ]
      .map((m) => JSON.stringify({ ...m, jsonrpc: '2.0' }))
      .join('\n') + '\n'
  const child = spawnSync(
    process.execPath,
    [script, ...(c.region ? ['--region', c.region] : c.args), 'mcp'],
    {
      input,
      encoding: 'utf8',
      timeout: 15000,
      maxBuffer: 4194304,
    },
  )
  if (child.status !== 0) fail('mcp_start_failed')
  try {
    const responses = child.stdout
      .trim()
      .split('\n')
      .map((x) => JSON.parse(x))
    const result = (id: number) => responses.find((x) => x.id === id)?.result
    const tools = result(2).tools,
      status = JSON.parse(result(3).content[0].text)
    if (
      result(1).serverInfo.version === version &&
      status.version === version &&
      status.site === c.site &&
      tools.some((v: Data) => v.name === 'account_overview')
    )
      return tools.length as number
  } catch {}
  return fail('mcp_discovery_failed')
}
export function install(c: Context, action: string, client: string, options: Data = {}) {
  return configLock(c, async (): Promise<Data> => {
    if (!client || client === 'auto')
      return { state: 'choose_client', clients: clients(c), next_action: 'choose_client' }
    if (!client.includes(',') && !clients(c).includes(client)) {
      if (!/^[a-z][a-z0-9-]{0,32}$/.test(client)) issue('client', 'unknown_client', clients(c))
      return {
        state: 'manual_setup_required',
        site: c.site,
        writes: false,
        client,
        server_name: c.server,
        command: 'npx',
        args: [
          '-y',
          '--ignore-scripts',
          c.env === 'subb' ? c.site + '/downloads/subqcl/subqcl-' + version + '.tgz' : 'subqcl@' + version,
          ...c.args,
          'mcp',
        ],
        remote_url: c.site + '/mcp',
        next_action: 'configure_host',
      }
    }
    const selected = client.split(',')
    const check = ['doctor', 'mcp check'].includes(action),
      remove = action === 'uninstall',
      local = !action.startsWith('skills ')
    if (new Set(selected).size !== selected.length || selected.some((name) => !clients(c).includes(name)))
      issue('client', 'invalid_choice', clients(c))
    const edits = new Map<string, Change>()
    const results: Data[] = []
    const body = local && !remove ? (read(__filename) ?? fail('setup_unavailable')) : ''
    const script = path.join(c.root, 'bin', 'subqcl-' + hash(body).slice(0, 24) + '.cjs')
    const routes = installedSites(c)
    if (local) {
      for (const name of selected) {
        const envs = new Set(routes.registry[name] ?? [])
        if (remove) envs.delete(c.env)
        else envs.add(c.env)
        if (envs.size) routes.registry[name] = [...envs].sort()
        else delete routes.registry[name]
      }
      const lastRemoval = remove && !Object.values(routes.registry).some((row) => row.includes(c.env))
      if (c.env === 'prod' && (lastRemoval || (!remove && c.region))) {
        const file = regionFile(c)
        const before = read(file, true)
        const after = lastRemoval ? undefined : c.region
        if (before !== after) edits.set(file, { file, before, after })
      }
      if (lastRemoval) {
        const file = defaultFile(c)
        const before = read(file, true)
        if (before && JSON.parse(before) === c.env) edits.set(file, { file, before, after: undefined })
      }
      const after = Object.keys(routes.registry).length ? pretty(routes.registry) : undefined
      if (after !== routes.before) edits.set(routes.file, { file: routes.file, before: routes.before, after })
    }
    for (const name of selected) {
      const { file, dir } = hostPaths(c, name)
      if (local && name.startsWith('codex') && (process.env.T3_ACP_MCP_NODE || process.env.T3_ACP_MCP_CALL))
        fail('host_managed_mcp', { hint: '请通过 t3_mcp_server_update 管理宿主 MCP。' })
      const planned: Change[] = []
      const out: Data = {
        client: name,
        site: c.site,
        version,
        state: check ? 'checked' : remove ? 'preview' : 'installed',
        session_tools: 'unknown',
        server_name: c.server,
      }
      if (local) {
        const before = read(file)
        const after = mcpEdit(c, name, before, script, remove)
        if (before !== after) planned.push({ file, before, after })
      }
      if (!dir) out.skill = 'host_managed'
      const envs = [
        ...new Set(
          Object.entries(routes.registry)
            .filter(([host]) => clients(c).includes(host) && profiles(c)[host][1] === profiles(c)[name][1])
            .flatMap(([, envs]) => envs),
        ),
      ].sort()
      const uninstallSkill = remove && options.remove_skill && !envs.length
      if (
        dir &&
        !action.startsWith('mcp ') &&
        (!remove || options.remove_skill || read(path.join(dir, '.subqcl-manifest.json'), true))
      ) {
        const skills = hostSkills(envs)
        const marker = path.join(dir, '.subqcl-manifest.json')
        const manifest = read(marker, true)
        const prior = jsonConfig(manifest)
        const desired = Object.fromEntries(Object.entries(skills).map(([k, v]) => [k, hash(v)]))
        const changeset: Change[] = []
        let custom = false
        for (const [rel, data] of Object.entries(skills)) {
          const file = path.join(dir, rel),
            before = read(file)
          if (before !== undefined && before !== data && hash(before) !== prior[rel]) custom = true
          if (uninstallSkill ? before !== undefined : before !== data)
            changeset.push({ file, before, after: uninstallSkill ? undefined : data })
        }
        if (custom) {
          out.skill = 'custom_preserved'
          if (uninstallSkill) fail('config_conflict')
        } else {
          const after = uninstallSkill ? undefined : pretty(desired)
          if (after !== manifest) changeset.push({ file: marker, before: manifest, after })
          out.skill = changeset.length
            ? uninstallSkill
              ? 'remove'
              : check
                ? 'missing_or_old'
                : 'saved'
            : 'current'
          planned.push(...changeset)
        }
      }
      for (const change of planned) {
        const previous = edits.get(change.file)
        if (previous && !isDeepStrictEqual(change, previous)) fail('config_conflict')
        edits.set(change.file, change)
      }
      results.push(out)
    }
    const out: Data = results.length === 1 ? results[0] : { client, site: c.site, version, hosts: results }
    if (local && !remove) {
      const file = path.join(c.root, 'bin', 'subqcl.cjs')
      const before = read(file, true)
      const marker = '// subqcl launcher v1'
      const after = marker + '\nrequire("./' + path.basename(script) + '")\n'
      if (before !== undefined && !before.startsWith(marker + '\n')) fail('config_conflict')
      if (before !== after) edits.set(file, { file, before, after })
    }
    const files = [...edits.values()]
    if (remove && !options.confirm)
      return {
        ...out,
        state: 'preview',
        files: files.map((x) => x.file),
        changed: false,
        authorization: 'preserved',
      }
    // Only publish a new content-addressed script after all destinations pass preflight.
    // The host entries are switched together after an actual MCP handshake.
    let created = false
    try {
      if (local && !remove) {
        const current = read(script, true)
        if (current === undefined && !check) {
          atomic(script, body, undefined, 0o700)
          created = true
        } else if (current !== body) {
          if (check) return { ...out, state: 'repair_required', changed: false }
          fail('config_conflict')
        }
        const prefix = [process.execPath, script, ...c.args]
        Object.assign(out, {
          tools: verify(c, script),
          mcp: 'handshake_and_read_verified',
          executable: script,
          cli_argv: prefix,
          fallback_argv: [...prefix, 'account', 'overview'],
        })
      }
      if (check) return { ...out, state: files.length ? 'repair_required' : 'checked', changed: false }
      const change = changes(c, { target: 'assistant-' + client }, files)
      if (results.length > 1) for (const r of results) r.state = remove ? 'uninstalled' : 'installed'
      return {
        ...out,
        ...change,
        changed: change.changed || created,
        state: remove ? 'uninstalled' : 'installed',
      }
    } catch (err) {
      if (created && !(err instanceof Failure && err.code === 'recovery_required'))
        atomic(script, undefined, body)
      if (err instanceof Failure) throw err
      fail('install_failed')
    }
  })
}

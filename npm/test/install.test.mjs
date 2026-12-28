import test from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import os from 'node:os'
import { createHash } from 'node:crypto'
import api from '../test-dist/api.cjs'

function isolation(t) {
  const home = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'tok-install-')))
  t.after(() => fs.rmSync(home, { force: true, recursive: true }))
  const ctx = { ...api.context('dev'), home, root: path.join(home, '.config', 'subqcl-js', 'dev') }
  const env = {
    HOME: home,
    USERPROFILE: home,
    PATH: path.dirname(process.execPath),
    SystemRoot: process.env.SystemRoot,
  }
  const cli = (args, code = 0, entry = 'bin/cli.cjs') => {
    const result = spawnSync(process.execPath, [path.resolve(entry), '--env', 'dev', ...args], {
      cwd: home,
      env,
      encoding: 'utf8',
      timeout: 20000,
    })
    assert.equal(result.status, code, (result.stdout + result.stderr).slice(0, 350))
    assert.equal(code === 0 ? result.stderr : result.stdout, '')
    return JSON.parse(code === 0 ? result.stdout : result.stderr)
  }
  return { ctx, home, cli, env }
}
test('install and handshake offline for every supported host in an isolated profile', async (t) => {
  const { home, ctx, cli } = isolation(t)
  const clients = api.clients(ctx)
  assert.equal(clients.length, 14)
  for (const name of clients) {
    const r = cli(['install', '--client', name])
    assert.equal(r.tools, 46, name)
    assert.equal(r.server_name, 'tok-local-dev')
    assert.equal(r.site, ctx.site)
    assert.equal(r.mcp, 'handshake_and_read_verified')
    assert.ok(r.executable.startsWith(home))
    assert.deepEqual(r.fallback_argv, [...r.cli_argv, 'account', 'overview'])
    assert.deepEqual(r.cli_argv, [process.execPath, r.executable, '--env', 'dev'])
    assert.equal(cli(['--help'], 0, r.executable).version, api.version)
  }
  const entries = fs.readdirSync(path.join(ctx.root, 'bin'))
  assert.equal(entries.filter((n) => /^subqcl-[a-f0-9]+\.cjs$/.test(n)).length, 1)
  const doctor = cli(['doctor', '--json'], 0, path.join(ctx.root, 'bin', 'subqcl.cjs'))
  assert.equal(doctor.installed, true)
  assert.equal(doctor.site, ctx.site)
})
test('install, repair and remove preserve other JSON and TOML settings and customized skills', (t) => {
  const { home, cli } = isolation(t)
  for (const [name, filename, initial] of [
    ['workbuddy', '.workbuddy/mcp.json', '{"mcpServers":{"other":{"command":"original"}},"custom":42}'],
    ['codex', '.codex/config.toml', '# keep\nmodel = "original"\n[mcp_servers.other]\ncommand = "other"\n'],
  ]) {
    const file = path.join(home, filename)
    fs.mkdirSync(path.dirname(file), { recursive: true })
    fs.writeFileSync(file, initial)
    const args = ['--client', name]
    const r = cli(['install', ...args])
    assert.ok(r.changed)
    assert.equal(cli(['install', ...args]).changed, false)
    const read = () => fs.readFileSync(file, 'utf8')
    assert.match(read(), /original/)
    assert.match(read(), /tok-local-dev/)
    const preview = cli(['uninstall', ...args])
    assert.equal(preview.changed, false)
    assert.match(read(), /tok-local-dev/)
    assert.equal(cli(['uninstall', ...args, '--confirm']).changed, true)
    assert.doesNotMatch(read(), /tok-local-dev/)
    assert.match(read(), /original/)
    if (name === 'codex') assert.match(read(), /# keep/)
  }
  const custom = path.join(home, '.workbuddy/skills/subqcl/SKILL.md')
  fs.writeFileSync(custom, 'custom')
  assert.equal(cli(['install', '--client', 'workbuddy']).skill, 'custom_preserved')
  assert.equal(
    cli(['uninstall', '--client', 'workbuddy', '--confirm', '--remove-skill'], 3).error,
    'config_conflict',
  )
  assert.equal(fs.readFileSync(custom, 'utf8'), 'custom')
})
test('reject other services, unexpected environments, symlinks and changed backups', async (t) => {
  const { cli, home, ctx } = isolation(t)
  const config = path.join(home, '.workbuddy/mcp.json')
  fs.mkdirSync(path.dirname(config))
  fs.writeFileSync(config, '{"mcpServers":{"tok-local-dev":{"command":"unrelated"}}}')
  assert.equal(cli(['install', '--client', 'workbuddy'], 3).error, 'config_conflict')
  const target = path.join(home, 'private')
  const change = api.changes(ctx, { target: 'test' }, [{ file: target, after: 'initial' }])
  fs.writeFileSync(target, 'changed')
  await assert.rejects(api.rollback(ctx, change.backup_id))
  assert.equal(fs.readFileSync(target, 'utf8'), 'changed')
  fs.symlinkSync(target, path.join(home, 'link'))
  assert.throws(() => api.read(path.join(home, 'link')), { code: 'unsafe_config' })
  assert.equal(cli(['--help']).commands.includes('admin_catalog'), false)
  assert.equal(cli(['admin', 'catalog'], 4).error, 'admin_login_required')
})
test('update via npm requires explicit version and checks digest before local install', async (t) => {
  const { ctx } = isolation(t)
  const calls = []
  const version = '3.5.7'
  const image = Buffer.from('test tarball')
  const info = {
    name: 'subqcl',
    version,
    'repository.url': 'git+https://github.com/chengYuanXiang11/subqcl.git',
    'dist.integrity': 'sha512-' + createHash('sha512').update(image).digest('base64'),
  }
  const run = async (tmp, args) => {
    calls.push(args[0])
    assert.equal(args[args.indexOf('--cache') + 1], path.join(tmp, 'npm-cache'))
    assert.ok(args.includes('--ignore-scripts'))
    assert.ok(!args.includes('-g'))
    if (args[0] === 'view') return JSON.stringify(info)
    if (args[0] === 'pack') fs.writeFileSync(path.join(tmp, 'subqcl-' + version + '.tgz'), image)
    if (args[0] === 'install') assert.ok(args.includes('--offline'))
  }
  const apply = async (tmp, args) => {
    calls.push('apply')
    assert.deepEqual(args, ['--env', 'dev', 'install', '--client', 'workbuddy'])
    return JSON.stringify({
      version,
      site: ctx.site,
      client: 'workbuddy',
      changed: true,
      mcp: 'handshake_and_read_verified',
    })
  }
  const update = (opts) => api.update(ctx, { client: 'workbuddy', ...opts }, run, apply)
  assert.equal((await update({ action: 'check' })).newer, true)
  assert.equal(api.updateNotice(ctx).available, version)
  await update({ action: 'later', version })
  assert.equal(api.updateNotice(ctx), undefined)
  await assert.rejects(update({ action: 'update', confirm: true }), { code: 'invalid_arguments' })
  await assert.rejects(update({ action: 'update', version: '0.0.1', confirm: true }), {
    code: 'invalid_arguments',
  })
  assert.deepEqual(calls, ['view'])
  const result = await update({ action: 'update', confirm: true, version })
  assert.equal(result.state, 'updated')
  assert.deepEqual(calls, ['view', 'view', 'pack', 'install', 'apply'])
  image.fill(1)
  await assert.rejects(update({ action: 'update', confirm: true, version }), { code: 'invalid_release' })
  assert.equal(calls.at(-1), 'pack')
})

test('batch host preflight aborts without publishing a script, then installs and rolls back as one', (t) => {
  const { ctx, home, env, cli } = isolation(t)
  const root = path.join(home, 'custom')
  Object.assign(env, {
    CODEX_HOME: path.join(root, 'codex'),
    OPENCODE_CONFIG_DIR: path.join(root, 'oc'),
    XDG_CONFIG_HOME: path.join(root, 'xdg'),
    GEMINI_CLI_HOME: path.join(root, 'gemini'),
    COPILOT_HOME: path.join(root, 'copilot'),
  })
  const apps = ['workbuddy', 'codex', 'opencode', 'gemini', 'copilot-cli']
  const files = [
    '.workbuddy/mcp.json',
    'custom/codex/config.toml',
    'custom/oc/opencode.json',
    'custom/gemini/.gemini/settings.json',
    'custom/copilot/mcp-config.json',
  ].map((x) => path.join(home, x))
  const args = ['--client', apps.join(',')]
  fs.mkdirSync(env.COPILOT_HOME, { recursive: true })
  const conflict = files.at(-1)
  fs.writeFileSync(conflict, '{"mcpServers":{"tok-local-dev":{"command":"another"}}}')
  assert.equal(cli(['install', ...args], 3).error, 'config_conflict')
  assert.equal(fs.existsSync(path.join(ctx.root, 'bin')), false)
  assert.ok(files.slice(0, -1).every((x) => !fs.existsSync(x)))
  fs.unlinkSync(conflict)
  const installed = cli(['install', ...args])
  assert.equal(installed.hosts.length, 5)
  assert.ok(files.every((x) => fs.readFileSync(x, 'utf8').includes('tok-local-dev')))
  assert.equal(cli(['doctor', ...args]).state, 'checked')
  assert.equal(cli(['install', ...args]).changed, false)
  assert.equal(cli(['rollback', '--id', installed.backup_id]).state, 'restored')
  assert.ok(files.every((x) => !fs.existsSync(x)))
  delete env.OPENCODE_CONFIG_DIR
  cli(['install', '--client', 'opencode'])
  assert.ok(fs.existsSync(path.join(env.XDG_CONFIG_HOME, 'opencode/opencode.json')))
  env.GEMINI_CLI_HOME = path.dirname(home)
  assert.equal(cli(['install', '--client', 'gemini'], 3).error, 'unsafe_config')
  env.T3_ACP_MCP_NODE = 'host'
  assert.equal(cli(['install', '--client', 'codex'], 3).error, 'host_managed_mcp')
})
test('failed verification never leaves a new script or host config behind', (t) => {
  const { ctx, home, cli } = isolation(t)
  const broken = path.join(home, 'broken.cjs')
  fs.writeFileSync(
    broken,
    "if(process.argv.at(-1)==='mcp')process.exit(1);" +
      fs.readFileSync('bin/cli.cjs', 'utf8').replace(/^#!.*\n/, ''),
  )
  assert.equal(cli(['install', '--client', 'workbuddy,opencode'], 8, broken).error, 'mcp_start_failed')
  assert.deepEqual(fs.readdirSync(path.join(ctx.root, 'bin')), [])
  assert.equal(fs.existsSync(path.join(home, '.workbuddy/mcp.json')), false)
})

test('mid-install I/O failure restores an earlier host and removes the unreferenced executable', (t) => {
  const { ctx, home, cli } = isolation(t)
  const profile = path.join(home, '.workbuddy')
  const original = path.join(profile, 'mcp.json')
  const second = path.join(home, '.cursor')
  fs.mkdirSync(profile)
  fs.mkdirSync(second)
  fs.writeFileSync(original, '{"custom":"keep"}')
  fs.chmodSync(second, 0o500)
  try {
    assert.equal(cli(['install', '--client', 'workbuddy,cursor'], 8).error, 'install_failed')
  } finally {
    fs.chmodSync(second, 0o700)
  }
  assert.equal(fs.readFileSync(original, 'utf8'), '{"custom":"keep"}')
  assert.equal(fs.existsSync(path.join(profile, 'skills/subqcl/SKILL.md')), false)
  assert.equal(fs.existsSync(path.join(second, 'mcp.json')), false)
  assert.deepEqual(fs.readdirSync(path.join(ctx.root, 'bin')), [])
  assert.deepEqual(
    api.list(ctx).map((s) => s.state),
    ['restored'],
  )
})

test('four isolated sites bind launchers, prompt before non-production and never silently switch', (t) => {
  const { home, env } = isolation(t)
  const root = path.join(home, '.config', 'subqcl-js')
  const main = path.resolve('bin/cli.cjs')
  const run = (args, code = 0, file = main) => {
    const r = spawnSync(process.execPath, [file, ...args], {
      env,
      cwd: home,
      encoding: 'utf8',
      timeout: 15000,
    })
    assert.equal(r.status, code, r.stderr.slice(0, 180))
    return JSON.parse(code ? r.stderr : r.stdout)
  }
  const launcher = (site) => path.join(root, site, 'bin', 'subqcl.cjs')
  const install = (site) => run(['--env', site, 'install', '--client', 'workbuddy'])
  const skill = () => fs.readFileSync(path.join(home, '.workbuddy', 'skills', 'subqcl', 'SKILL.md'), 'utf8')
  const mcp = (site, input) => {
    const req = [
      {
        id: 1,
        method: 'initialize',
        params: {
          protocolVersion: '2025-03-26',
          clientInfo: { name: 'fixture', version: '1' },
          capabilities: {},
        },
      },
      { method: 'notifications/initialized' },
      { id: 2, method: 'tools/call', params: { name: 'gateway_status', arguments: input } },
      { id: 3, method: 'tools/list', params: {} },
    ]
    const r = spawnSync(process.execPath, [launcher(site), 'mcp'], {
      env,
      cwd: home,
      encoding: 'utf8',
      timeout: 15000,
      input: req.map((x) => JSON.stringify({ ...x, jsonrpc: '2.0' })).join('\n') + '\n',
    })
    assert.equal(r.status, 0, r.stderr)
    const replies = r.stdout
      .trim()
      .split('\n')
      .map((x) => JSON.parse(x))
    const tools = replies.find((x) => x.id === 3).result.tools
    assert.equal(tools.length, 46)
    assert.ok(Buffer.byteLength(JSON.stringify(tools)) < 28000)
    assert.deepEqual(tools[0].inputSchema.properties.site_env.enum, [site])
    assert.match(replies.find((x) => x.id === 1).result.instructions, /site_env/)
    return JSON.parse(replies.find((x) => x.id === 2).result.content[0].text)
  }
  install('dev')
  assert.equal(run(['subscriptions', '--include-plans'], 2).error, 'site_selection_required')
  assert.equal(run(['site', 'list']).selected, null)
  assert.match(skill(), /tok-local-dev/)
  assert.doesNotMatch(skill(), /tok-local-pre/)
  assert.equal(mcp('dev', {}).error, 'site_selection_required')
  assert.equal(mcp('dev', { site_env: 'pre' }).error, 'site_mismatch')
  assert.equal(mcp('dev', { site_env: 'dev' }).site, api.sites.dev)
  assert.equal(run(['subscriptions', '--include-plans'], 4, launcher('dev')).next_action, 'ask_authorization')
  install('subb')
  assert.notEqual(api.sites.subb, api.sites.dev)
  assert.equal(mcp('subb', {}).error, 'site_selection_required')
  assert.equal(mcp('subb', { site_env: 'dev' }).error, 'site_mismatch')
  assert.equal(mcp('dev', { site_env: 'subb' }).error, 'site_mismatch')
  assert.equal(mcp('subb', { site_env: 'subb' }).site, api.sites.subb)
  assert.equal(run(['--env', 'subb', 'docs', '--json']).site, api.sites.subb)
  assert.equal(run(['--region', 'cn', 'status'], 2, launcher('subb')).error, 'site_mismatch')
  assert.equal(run(['site', 'default', 'subb']).selected, 'subb')
  assert.equal(run(['doctor', '--json']).site, api.sites.subb)
  assert.equal(run(['site', 'default', 'clear']).selected, null)
  install('pre')
  install('prod')
  const servers = JSON.parse(fs.readFileSync(path.join(home, '.workbuddy', 'mcp.json'))).mcpServers
  assert.deepEqual(Object.keys(servers).sort(), ['tok-local', 'tok-local-dev', 'tok-local-pre', 'tok-local-subb'])
  for (const site of ['dev', 'pre', 'prod', 'subb']) {
    assert.equal(run(['doctor', '--json'], 0, launcher(site)).site, api.sites[site])
    assert.ok(skill().includes('/' + site + '/bin/subqcl.cjs'))
    assert.equal(
      run(['--env', site === 'dev' ? 'pre' : 'dev', 'status'], 2, launcher(site)).error,
      'site_mismatch',
    )
    assert.equal(run(['doctor', '--env', site], 2, launcher(site)).error, 'invalid_environment')
  }
  assert.equal(run(['status'], 2).next_action, 'choose_site')
  assert.equal(run(['site', 'default', 'pre']).selected, 'pre')
  assert.equal(run(['doctor', '--json']).site, api.sites.pre)
  assert.equal(mcp('pre', {}).site, api.sites.pre)
  assert.equal(mcp('prod', {}).error, 'site_selection_required')
  assert.equal(run(['--env', 'prod', 'doctor', '--json']).site, api.sites.prod)
  assert.equal(run(['site', 'default', 'clear']).selected, null)
  assert.equal(run(['site', 'default', 'dev']).selected, 'dev')
  for (const site of ['pre', 'dev', 'subb'])
    run(['--env', site, 'uninstall', '--client', 'workbuddy', '--confirm', '--remove-skill'])
  assert.doesNotMatch(skill(), /tok-local-(dev|pre|subb)/)
  assert.equal(run(['site', 'list']).selected, 'prod')
  assert.equal(run(['doctor', '--json']).site, api.sites.prod)
  assert.equal(mcp('prod', {}).site, api.sites.prod)
})

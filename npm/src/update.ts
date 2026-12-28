import fs from 'node:fs'
import { createHash } from 'node:crypto'
import path from 'node:path'
import os from 'node:os'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'
import { Context, Data, fail, issue, version, read, atomic, now, locked } from './core'
import { clients } from './install'

const exec = promisify(execFile)
const stable = /^(0|[1-9]\d{0,7})\.(0|[1-9]\d{0,7})\.(0|[1-9]\d{0,7})$/
function compare(a: string, b: string) {
  if (!stable.test(a) || !stable.test(b)) fail('invalid_release')
  const parts = b.split('.')
  return (
    a
      .split('.')
      .map((v, i) => Number(v) - Number(parts[i]))
      .find((x) => x !== 0) ?? 0
  )
}
export type Npm = (cwd: string, args: string[]) => Promise<string>
export const npm: Npm = async (cwd, args) => {
  // Run the npm belonging to this Node, not a project-local binary or a shell.
  const home = path.dirname(process.execPath)
  const npmCli = [
    path.resolve(home, '../lib/node_modules/npm/bin/npm-cli.js'),
    path.resolve(home, 'node_modules/npm/bin/npm-cli.js'),
  ].find((p) => fs.existsSync(p))
  if (!npmCli) fail('npm_unavailable', { hint: '请用安装 Node.js 时提供的 npm / npx 同步当前客户端。' })
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    PATH: home + path.delimiter + process.env.PATH,
    npm_config_ignore_scripts: 'true',
    npm_config_audit: 'false',
    npm_config_fund: 'false',
    npm_config_update_notifier: 'false',
  }
  for (const k of Object.keys(env))
    if (
      /^(?:NODE_OPTIONS|NODE_PATH|npm_(?:lifecycle|package)_.*|npm_config_(?:prefix|workspace|workspaces|script_shell|node_options|global|package))$/i.test(
        k,
      )
    )
      delete env[k]
  try {
    const out = await exec(process.execPath, [npmCli, ...args], {
      cwd,
      env,
      timeout: 120000,
      maxBuffer: 1 << 20,
      windowsHide: true,
    })
    return out.stdout.trim()
  } catch {
    fail('npm_operation_failed', {
      retry: false,
      hint: '检查 npm 配置及当前版本，先核对安装状态，不自动重试。',
    })
  }
}
const installVersion: Npm = async (cwd, args) => {
  // A fixed file under the empty prefix avoids PATH resolution to another Node's global command.
  const entry = path.join(cwd, 'node_modules', 'subqcl', 'bin', 'cli.cjs')
  const env = { ...process.env, SUBQCL_UPDATING: '1' } as NodeJS.ProcessEnv
  delete env.NODE_OPTIONS
  delete env.NODE_PATH
  try {
    return (
      await exec(process.execPath, [entry, ...args], {
        cwd,
        env,
        timeout: 60000,
        maxBuffer: 1 << 20,
        windowsHide: true,
      })
    ).stdout
  } catch {
    fail('update_verification_failed', { retry: false })
  }
}

export function recordPublished(c: Context, latest: unknown) {
  if (typeof latest !== 'string' || !stable.test(latest) || compare(latest, version) <= 0) return
  try {
    const file = path.join(c.root, 'available.json')
    const old = read(file, true)
    if (old) {
      const previous = JSON.parse(old)
      if (
        previous.checked_at + 86400 > now() &&
        (compare(previous.version, latest) > 0 ||
          (previous.version === latest && previous.checked_at + 900 > now()))
      )
        return
    }
    atomic(file, JSON.stringify({ version: latest, checked_at: now() }), old)
  } catch {
    /* Optional notices must not turn a successful query into a failure. */
  }
}
// A local report never claims a notice. The host may have received it without
// displaying it. Missing or expired evidence must not imply "up to date".
function noticeStatus(c: Context): Data {
  const load = (file: string) => JSON.parse(read(path.join(c.root, file), true) ?? 'null')
  try {
    const last = load('available.json')
    if (!last || !Number.isSafeInteger(last.checked_at) || !stable.test(last.version))
      return { notice_state: 'unknown' }
    const at = now()
    if (last.checked_at + 86400 < at) return { notice_state: 'stale', checked_at: last.checked_at }
    const known = { available: last.version, checked_at: last.checked_at }
    if (compare(last.version, version) <= 0) return { ...known, notice_state: 'current' }
    const pref = load('update-notice.json')
    const sent = load('notified.json')
    const offered = sent?.version === last.version && Number.isSafeInteger(sent.until)
    const info = {
      ...known,
      ...(offered && {
        offered_at: sent.until - 86400,
        display_confirmed: null,
      }),
    }
    if (pref?.version === last.version) {
      if (!pref.until) return { ...info, notice_state: 'skipped' }
      if (pref.until > at) return { ...info, notice_state: 'later', until: pref.until }
    }
    if (offered && sent.until > at) return { ...info, notice_state: 'offered', until: sent.until }
    return {
      ...info,
      notice_state: 'available',
      update: {
        current: version,
        available: last.version,
        notify: true,
        action: 'offer_update',
      },
    }
  } catch {
    return { notice_state: 'unknown' }
  }
}
export function updateNotice(c: Context) {
  return noticeStatus(c).update
}
// Claim the notification once across CLI processes and long-lived MCP sessions.
// Failures or contention here must never interrupt a business response.
export async function offerUpdate(c: Context) {
  if (!updateNotice(c)) return
  try {
    return await locked(
      path.join(c.root, 'notices'),
      async () => {
        const notice = updateNotice(c)
        if (!notice) return
        const file = path.join(c.root, 'notified.json')
        const before = read(file, true)
        const last = JSON.parse(before ?? 'null')
        if (last?.version === notice.available && last.until > now()) return
        atomic(file, JSON.stringify({ version: notice.available, until: now() + 86400 }), before)
        return notice
      },
      80,
    )
  } catch {
    return
  }
}
export async function update(c: Context, args: Data, run: Npm = npm, apply: Npm = installVersion) {
  if (process.env.SUBQCL_UPDATING && args.action !== 'current') fail('update_verification_failed')
  if (args.confirm && (args.action !== 'update' || !args.client))
    issue('confirm', 'requires_client_and_version')
  if (args.action === 'check' && args.version) issue('version', 'exclusive')
  const out: Data = { current: version, site: c.site, changed: false }
  const file = path.join(c.root, 'update-notice.json')
  if (args.action === 'current') return { ...out, ...noticeStatus(c) }
  if (
    args.client &&
    (typeof args.client !== 'string' ||
      args.client.split(',').some((v: string) => !clients(c).includes(v)) ||
      new Set(args.client.split(',')).size !== args.client.split(',').length)
  )
    issue('client', 'unknown_client', clients(c))
  if (args.action === 'skip' || args.action === 'later') {
    if (!args.version || compare(args.version, version) <= 0) issue('version', 'expected_newer_release')
    atomic(
      file,
      JSON.stringify({ version: args.version, until: args.action === 'later' ? now() + 7 * 86400 : null }),
      read(file, true),
    )
    return { ...out, state: args.action, version: args.version }
  }
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'subqcl-upgrade-'))
  try {
    if (args.confirm && (!args.version || !stable.test(args.version)))
      issue('version', 'confirm_exact_version')
    const runIsolated = (args: string[]) => run(tmp, [...args, '--cache', path.join(tmp, 'npm-cache')])
    const requested = args.version ?? 'latest'
    if (requested !== 'latest' && (!stable.test(requested) || compare(requested, version) < 0))
      issue('version', 'downgrade_blocked')
    const info = JSON.parse(
      await runIsolated([
        'view',
        '--prefer-online',
        'subqcl@' + requested,
        'name',
        'version',
        'repository.url',
        'dist.integrity',
        '--json',
        '--ignore-scripts',
      ]),
    )
    if (
      info.name !== 'subqcl' ||
      typeof info.version !== 'string' ||
      !stable.test(info.version) ||
      (requested !== 'latest' && requested !== info.version) ||
      info['repository.url'] !== 'git+https://github.com/chengYuanXiang11/subqcl.git' ||
      !/^sha512-[a-zA-Z0-9+/]{86}==$/.test(info['dist.integrity'])
    )
      fail('invalid_release')
    const available = info.version
    if (requested === 'latest') {
      const cache = path.join(c.root, 'available.json')
      atomic(cache, JSON.stringify({ version: available, checked_at: now() }), read(cache, true))
    }
    Object.assign(out, { available, newer: compare(available, version) > 0 })
    if (!out.newer) return out
    const argv = [
      '-y',
      '--ignore-scripts',
      'subqcl@' + available,
      '--env',
      c.env,
      'install',
      '--client',
      args.client ?? 'CLIENT',
    ]
    out.next_argv = ['npx', ...argv]
    if (args.action === 'check' || !args.confirm || !args.client)
      return { ...out, next_action: args.client ? 'confirm_update' : 'choose_client' }
    const name = 'subqcl-' + available + '.tgz'
    await runIsolated([
      'pack',
      'subqcl@' + available,
      '--silent',
      '--ignore-scripts',
      '--pack-destination',
      tmp,
    ])
    const archive = path.join(tmp, name)
    const stat = fs.lstatSync(archive)
    if (
      !stat.isFile() ||
      stat.size > 500000 ||
      'sha512-' + createHash('sha512').update(fs.readFileSync(archive)).digest('base64') !==
        info['dist.integrity']
    )
      fail('invalid_release')
    await runIsolated([
      'install',
      '--offline',
      '--ignore-scripts',
      '--no-audit',
      '--no-fund',
      '--no-bin-links',
      '--prefix',
      tmp,
      archive,
    ])
    const installed = JSON.parse(await apply(tmp, ['--env', c.env, 'install', '--client', args.client]))
    if (
      installed.version !== available ||
      installed.client !== args.client ||
      installed.site !== c.site ||
      installed.mcp !== 'handshake_and_read_verified'
    )
      fail('update_verification_failed', { retry: false })
    return {
      ...out,
      state: 'updated',
      changed: installed.changed,
      backup_id: installed.backup_id,
      rollback: installed.rollback,
      installed: available,
      client: args.client,
      skill: installed.skill,
      cli_argv: installed.cli_argv,
      next_action: 'reconnect',
    }
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true })
  }
}

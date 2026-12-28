import { createHash, randomBytes } from 'node:crypto'
import * as fs from 'node:fs'
import path from 'node:path'
import os from 'node:os'
import { setTimeout as delay } from 'node:timers/promises'

declare const __VERSION__: string, __SKILL__: Record<string, string>
export const version = __VERSION__,
  skills = __SKILL__
export type Data = Record<string, any>
export class Failure extends Error {
  constructor(
    public code: string,
    public detail: Data = {},
  ) {
    super(code)
  }
}
export function fail(code: string, detail: Data = {}): never {
  throw new Failure(code, detail)
}
export function issue(field: string, reason: string, allowed?: string[]): never {
  fail('invalid_arguments', { field, reason, allowed, next_action: 'correct_arguments' })
}
export function asError(e: unknown): Data {
  if (e instanceof Failure) return { ...e.detail, error: e.code }
  return { error: 'local_operation_failed' }
}
export const now = () => Math.floor(Date.now() / 1000)
export const hash = (b: string | Buffer) => createHash('sha256').update(b).digest('hex')
export const uid = () => randomBytes(16).toString('hex')
// The two development slots share a trusted DNS suffix, never credentials.
const devA = 'https://subaihubda.koudingvip.com'
export const sites = {
  prod: 'https://tok.my',
  dev: devA,
  subb: devA.replace('subaihubda.', 'subaihubdb.'),
  pre: 'https://tokenpre.koudingvip.com',
}
export type Environment = keyof typeof sites
export function context(env: Environment) {
  if (!Object.hasOwn(sites, env)) fail('invalid_environment')
  const home = fs.realpathSync(os.homedir()),
    suffix = env === 'prod' ? '' : '-' + env
  const root = path.join(home, '.config', 'subqcl-js', env)
  return {
    env,
    region: undefined as 'cn' | 'global' | undefined,
    home,
    root,
    site: sites[env],
    server: 'tok-local' + suffix,
    args: suffix ? ['--env', env] : [],
    get cli() {
      return ['subqcl', ...this.args].join(' ')
    },
  }
}
export type Context = ReturnType<typeof context>
export function object(x: unknown): x is Data {
  return !!x && typeof x === 'object' && !Array.isArray(x)
}
export function parse(raw: string): Data {
  try {
    const d = JSON.parse(raw)
    if (object(d)) return d
  } catch {}
  return issue('json', 'invalid_object')
}
// Canonicalize only the project root. Managed descendants still undergo lstat.
export const projectRoot = () => fs.realpathSync(process.cwd())
export function stat(file: string) {
  const st = fs.lstatSync(file, { throwIfNoEntry: false })
  if (st?.isSymbolicLink()) fail('unsafe_config')
  return st
}
export function ensureDir(dir: string) {
  const parent = path.dirname(dir)
  if (parent !== dir) ensureDir(parent)
  // On Windows mkdir of an existing drive root can fail with EPERM.
  if (stat(dir)?.isDirectory()) return
  try {
    fs.mkdirSync(dir, { mode: 0o700 })
  } catch (e: any) {
    if (e.code !== 'EEXIST') throw e
  }
  if (!stat(dir)?.isDirectory()) fail('unsafe_config')
}
export function safePath(file: string) {
  const p = path.resolve(file)
  for (let dir = path.dirname(p); dir !== path.dirname(dir); dir = path.dirname(dir)) stat(dir)
  const st = stat(p)
  if (
    st &&
    (!st.isFile() ||
      st.nlink !== 1 ||
      st.size > 8 * 1024 * 1024 ||
      (process.getuid && st.uid !== process.getuid()))
  )
    fail('unsafe_config')
  return st
}
export function read(file: string, privateOnly = false) {
  const st = safePath(file)
  if (!st) return undefined
  if (privateOnly && process.platform !== 'win32' && st.mode & 0o077) fail('unsafe_config')
  const fd = fs.openSync(file, fs.constants.O_RDONLY | (fs.constants.O_NOFOLLOW || 0))
  try {
    const actual = fs.fstatSync(fd)
    if (actual.ino !== st.ino || actual.dev !== st.dev) fail('config_conflict')
    return fs.readFileSync(fd, 'utf8')
  } finally {
    fs.closeSync(fd)
  }
}
export function atomic(file: string, value: string | undefined, before: string | undefined, mode = 0o600) {
  ensureDir(path.dirname(file))
  if (read(file) !== before) fail('config_conflict')
  if (value === undefined) {
    if (before !== undefined) fs.unlinkSync(file)
    return
  }
  const tmp = file + '.' + uid() + '.tmp'
  const fd = fs.openSync(tmp, 'wx', mode)
  try {
    try {
      fs.writeFileSync(fd, value)
      fs.fsyncSync(fd)
    } finally {
      fs.closeSync(fd)
    }
    if (read(file) !== before) fail('config_conflict')
    fs.renameSync(tmp, file)
  } finally {
    fs.rmSync(tmp, { force: true })
  }
}
export const pretty = (v: any) => JSON.stringify(v, null, 2) + '\n'
// Each owner publishes a unique record. Only one waiter may reclaim that
// particular dead owner. A live holder or an unverifiable lock is never removed.
function reclaim(file: string) {
  const current = stat(file)
  if (!current?.isFile() || current.size > 128) return
  const contents = fs.readFileSync(file, 'utf8')
  const record = /^(\d+) ([0-9a-f]{32})$/.exec(contents)
  if (!record || Number(record[1]) < 1) return
  try {
    process.kill(Number(record[1]), 0)
    return
  } catch (e: any) {
    if (e.code !== 'ESRCH') return
  }
  const mine = file + '.' + record[2],
    claim = mine + '.reclaim'
  try {
    fs.writeFileSync(claim, '', { mode: 0o600, flag: 'wx' })
  } catch {
    return
  }
  try {
    const owns = (st: ReturnType<typeof stat>) => st?.dev === current.dev && st.ino === current.ino
    if (owns(stat(file)) && owns(stat(mine)) && fs.readFileSync(file, 'utf8') === contents) {
      fs.unlinkSync(file)
      fs.unlinkSync(mine)
    }
  } finally {
    fs.rmSync(claim, { force: true })
  }
}

export async function locked<T>(dir: string, f: () => Promise<T>, ms = 8000): Promise<T> {
  ensureDir(dir)
  const file = path.join(dir, '.lock'),
    end = Date.now() + ms
  // Hard link a complete owner record atomically. Never steal a live lock.
  const nonce = uid(),
    mine = file + '.' + nonce
  fs.writeFileSync(mine, process.pid + ' ' + nonce, { mode: 0o600, flag: 'wx' })
  try {
    for (;;) {
      try {
        fs.linkSync(mine, file)
        break
      } catch (e: any) {
        if (e.code !== 'EEXIST') throw e
        try {
          reclaim(file)
        } catch (e: any) {
          if (e.code !== 'ENOENT') throw e
        }
        if (Date.now() > end)
          fail('device_busy', { hint: '本站仍有会话或上次进程异常退出，请核对进程后再试。' })
        await delay(45)
      }
    }
    try {
      return await f()
    } finally {
      fs.unlinkSync(file)
    }
  } finally {
    fs.rmSync(mine, { force: true })
  }
}

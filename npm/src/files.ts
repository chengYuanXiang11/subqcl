import path from 'node:path'
import { sites } from './core'
import fs from 'node:fs'
import { projectRoot, hash, read, atomic, stat, pretty, uid, fail, Context, locked, object } from './core'
export interface Change {
  file: string
  before?: string
  after?: string
}
export interface Snapshot {
  id: string
  site: string
  target: string
  model?: string
  entryHash?: string
  credentialHash?: string
  key_id?: number
  group_id?: number
  account_id?: number
  created_at: number
  state: 'prepared' | 'applied' | 'restored'
  file?: string
  files: Array<{ file: string; before?: string; after?: string }>
}
const backups = (c: Context) => path.join(c.root, 'backups')
const fileID = (c: Context, id: string) => path.join(backups(c), id + '.json')
const fingerprint = (body?: string) => (body === undefined ? undefined : hash(body))
// Assistant install snapshots only contain host setup, shared by both production
// origins. Keep all gateway credentials and model backups strictly origin-bound.
function snapshotSite(c: Context, target: unknown) {
  return c.env === 'prod' && typeof target === 'string' && target.startsWith('assistant-')
    ? sites.prod
    : c.site
}
export function loadBackup(c: Context, id: string): Snapshot {
  if (!/^[a-f0-9]{32}$/.test(id)) fail('snapshot_required')
  const s = JSON.parse(read(fileID(c, id), true) ?? 'null')
  if (
    !object(s) ||
    s.site !== snapshotSite(c, s.target) ||
    s.id !== id ||
    !Array.isArray(s.files) ||
    !s.files.length
  )
    fail('snapshot_required')
  return s as Snapshot
}
export function list(c: Context) {
  const dir = backups(c)
  if (!stat(dir)) return []
  return fs
    .readdirSync(dir)
    .filter((f) => /^[a-f0-9]{32}\.json$/.test(f))
    .map((f) => loadBackup(c, f.slice(0, -5)))
    .sort((a, b) => b.created_at - a.created_at)
}
export function matches(s: Snapshot) {
  return s.state === 'applied' && s.files.every((f) => fingerprint(read(f.file)) === f.after)
}
export function changes(
  c: Context,
  meta: Pick<
    Snapshot,
    'target' | 'file' | 'model' | 'key_id' | 'group_id' | 'account_id' | 'entryHash' | 'credentialHash'
  >,
  entries: Change[],
) {
  const write = entries.filter((f) => f.before !== f.after)
  if (!write.length) return { changed: false }
  if (new Set(write.map((f) => path.resolve(f.file))).size !== write.length) fail('config_conflict')
  const id = uid(),
    manifest = fileID(c, id)
  const s: Snapshot = {
    id,
    site: snapshotSite(c, meta.target),
    ...meta,
    state: 'prepared',
    created_at: Date.now(),
    files: write.map((f, i) => {
      if (f.before !== undefined) atomic(path.join(backups(c), id + '-' + i + '.bak'), f.before, undefined)
      return { file: f.file, before: fingerprint(f.before), after: fingerprint(f.after) }
    }),
  }
  const original = pretty(s)
  atomic(manifest, original, undefined)
  const done: Change[] = []
  try {
    for (const f of write) {
      atomic(f.file, f.after, f.before)
      done.push(f)
    }
    s.state = 'applied'
    atomic(manifest, pretty(s), original)
  } catch (e) {
    try {
      for (const f of done.reverse()) atomic(f.file, f.before, f.after)
      atomic(manifest, pretty({ ...s, state: 'restored' }), original)
    } catch {
      fail('recovery_required', { backup_id: id })
    }
    throw e
  }
  return { changed: true, backup_id: id, rollback: c.cli + ' rollback --id ' + id }
}
export function configLock<T>(c: Context, f: () => Promise<T>) {
  // Skills and host configuration can be shared by multiple sites.
  return locked(path.dirname(c.root), f)
}
export function rollback(c: Context, id: string) {
  return configLock(c, async () => {
    const s = loadBackup(c, id)
    if (s.state === 'restored') fail('already_restored')
    if (s.target === 'project' && s.file !== path.join(projectRoot(), '.env.local')) fail('different_project')
    const manifest = fileID(c, id)
    const undo = s.files.map((f, i) => {
      if (!path.isAbsolute(f.file)) fail('unsafe_config')
      const before = read(f.file)
      if (s.state === 'prepared' && fingerprint(before) === f.before) return
      if (fingerprint(before) !== f.after) fail('config_conflict')
      const after =
        f.before === undefined ? undefined : read(path.join(backups(c), id + '-' + i + '.bak'), true)
      if (fingerprint(after) !== f.before) fail('unsafe_config')
      return { file: f.file, before, after }
    })
    const old = read(manifest, true)
    try {
      atomic(manifest, pretty({ ...s, state: 'prepared' }), old)
      for (const f of undo.reverse()) if (f) atomic(f.file, f.after, f.before)
      atomic(manifest, pretty({ ...s, state: 'restored' }), pretty({ ...s, state: 'prepared' }))
    } catch {
      fail('recovery_required', { backup_id: id })
    }
    return { state: 'restored', backup_id: id }
  })
}
export function jsonConfig(raw?: string) {
  if (!raw?.trim()) return {}
  let obj
  try {
    obj = JSON.parse(raw, (key: string, value: any) => {
      if (
        ['__proto__', 'constructor', 'prototype'].includes(key) ||
        (typeof value === 'number' && Number.isInteger(value) && !Number.isSafeInteger(value))
      )
        fail('unsafe_config')
      return value
    })
  } catch {
    fail('unsafe_config')
  }
  if (!object(obj)) fail('unsafe_config')
  return obj
}

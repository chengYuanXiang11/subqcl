import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { Context, Data, asError, fail, issue, uid, ensureDir } from './core'
import type { Lease } from './accounts'

const uuid = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i
const limit = 32 << 20
const exportRoute = '/api/v1/admin/users/:id/billing/exports'
const adminExports = new Set([
  'billing.export',
  'billing.status',
  'billing.download',
  'POST ' + exportRoute,
  'GET ' + exportRoute + '/:export_id',
  'GET ' + exportRoute + '/:export_id/download',
])

// A filename alone cannot establish that a previous export belongs to this job.
// Compare the already-authorized ZIP stream against the existing private file.
function samePrivateFile(st: fs.Stats, expected: fs.Stats = st) {
  return (
    st.isFile() &&
    st.nlink === 1 &&
    st.dev === expected.dev &&
    st.ino === expected.ino &&
    st.size === expected.size &&
    st.ctimeMs === expected.ctimeMs &&
    (!process.getuid || st.uid === process.getuid()) &&
    (process.platform === 'win32' || (st.mode & 0o077) === 0)
  )
}

function destination(ctx: Context, save: string | undefined, id: string) {
  const dir = path.join(ctx.home, 'Downloads')
  const file = save ? path.resolve(dir, save) : path.join(dir, 'billing-' + id + '.zip')
  if (path.dirname(file) !== dir || !/^[-\p{L}\p{N}_. ]{1,120}\.zip$/iu.test(path.basename(file)))
    issue('save', 'expected_zip_in_downloads')
  return file
}
export function validateSave(c: Context, save?: string) {
  if (save !== undefined) destination(c, save, '')
}
async function saveZIP(ctx: Context, lease: Lease, id: string, target?: number, save?: string) {
  if (!uuid.test(id)) fail('protocol_error')
  const file = destination(ctx, save, id)
  ensureDir(path.dirname(file))
  const existing = fs.lstatSync(file, { throwIfNoEntry: false })
  if (existing && (save !== undefined || !samePrivateFile(existing) || existing.size > limit))
    fail('file_exists')
  const tmp = file + '.' + uid() + '.part'
  const fd = existing
    ? fs.openSync(
        file,
        fs.constants.O_RDONLY | (fs.constants.O_NOFOLLOW || 0) | (fs.constants.O_NONBLOCK || 0),
      )
    : fs.openSync(tmp, 'wx', 0o600)
  try {
    if (existing && !samePrivateFile(fs.fstatSync(fd), existing)) fail('file_exists')
    const res = target
      ? await lease.call('admin_billing_file', {
          operation: 'billing.download',
          params: JSON.stringify({ path: { id: target, export_id: id } }),
        })
      : await lease.call('billing_file', { export_id: id })
    if (!Number.isSafeInteger(res.length) || res.length < 22 || res.length > limit) {
      await res.stream?.cancel()
      fail('archive_size_invalid')
    }
    let size = 0,
      first = Buffer.alloc(0),
      tail = Buffer.alloc(0)
    for await (const chunk of res.stream) {
      size += chunk.byteLength
      if (size > res.length) fail('archive_size_invalid')
      if (first.length < 4) first = Buffer.concat([first, chunk]).subarray(0, 4)
      tail = Buffer.concat([tail, chunk]).subarray(-65557)
      if (existing) {
        const local = Buffer.alloc(chunk.byteLength)
        if (fs.readSync(fd, local) !== chunk.byteLength || !local.equals(chunk)) fail('file_exists')
        continue
      }
      let at = 0
      while (at < chunk.byteLength) {
        const n = fs.writeSync(fd, chunk, at, chunk.byteLength - at)
        if (!n) fail('save_failed')
        at += n
      }
    }
    const end = tail.lastIndexOf(Buffer.from('PK\x05\x06'))
    if (
      size !== res.length ||
      !first.equals(Buffer.from('PK\x03\x04')) ||
      end < 0 ||
      end + 22 > tail.length ||
      end + 22 + tail.readUInt16LE(end + 20) !== tail.length
    )
      fail('invalid_archive')
    if (existing) {
      if (size !== existing.size || !samePrivateFile(fs.lstatSync(file), existing)) fail('file_exists')
    } else {
      fs.fsyncSync(fd)
      try {
        fs.linkSync(tmp, file)
      } catch (err) {
        if ((err as NodeJS.ErrnoException).code === 'EEXIST') fail('file_exists')
        throw err
      }
    }
    return {
      file,
      bytes: size,
      download_confirmed: true,
      next_action: 'present_file',
      reused_existing: !!existing,
      hint: existing
        ? '下载目录已有同一份账单，已核对内容并复用原文件。'
        : '已保存到本机，请向本人展示文件，不读取或粘贴明细。',
    }
  } finally {
    fs.closeSync(fd)
    if (!existing) fs.unlinkSync(tmp)
  }
}
export async function exportDelivery(c: Context, u: Lease, out: Data, input: Data, save?: string) {
  const admin = u.slot === 'admin'
  const job = admin ? out.data : out
  if (!job?.local_download || !uuid.test(job.export_id)) return out
  const id = job.export_id
  const target = admin ? JSON.parse(input.params).path.id : undefined
  const deadline = Date.now() + 60000
  try {
    while (job.next_action === 'check_export' && Date.now() < deadline) {
      await delay(Math.min(10, Math.max(1, Number(job.poll_after_seconds) || 5)) * 1000)
      const next = admin
        ? (
            await u.call('admin_execute', {
              operation: 'billing.status',
              params: JSON.stringify({ path: { id: target, export_id: id } }),
            })
          ).data
        : await u.call('billing_export', { export_id: id })
      if (next?.export_id !== id) fail('protocol_error')
      Object.assign(job, next)
    }
    if (job.next_action === 'check_export') {
      job.poll_error = 'poll_timeout'
      job.retry = false
      if (admin) out.poll_error = 'poll_timeout'
      return out
    }
    if (job.status === 'completed' && job.download_available === true) {
      Object.assign(job, await saveZIP(c, u, id, target, save))
    }
  } catch (e) {
    if (job.status !== 'completed') {
      job.poll_error = asError(e).error
      if (admin) out.poll_error = job.poll_error
      job.retry = false
      return out
    }
    job.download_confirmed = false
    job.download_error = asError(e).error
    if (job.download_error === 'file_exists') {
      job.next_action = 'check_existing_file'
      job.hint = admin
        ? '下载目录已有同名文件，未覆盖。请本人核对，必要时移走旧文件后按原任务编号下载。'
        : '下载目录已有同名文件，未覆盖。请本人核对，或按原任务编号用 --save 换名下载。'
      return out
    }
    job.next_action = job.download_page ? 'open_dashboard' : 'check_export'
    job.hint = '本机未保存成功。保留原任务，使用下载页或按原编号续查，不要重新创建。'
  }
  return out
}

// Never return the one-time secret to a CLI renderer, MCP transcript or receipt.
function deliverPassword(result: Data) {
  const secret = result.initial_password
  delete result.initial_password
  if (typeof secret !== 'string' || !secret) return
  try {
    const folder = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'subqcl-initial-'))
    const file = path.join(folder, 'password.txt')
    fs.writeFileSync(file, secret + '\n', { flag: 'wx', mode: 0o600 })
    result.password_file = file
    result.hint =
      '已创建可登录账号。本人请从本机私有文件取得初始密码，首次登录后更改并删除文件。助手不要读取、展示或转发文件。'
  } catch {
    result.password_delivery = 'reset_required'
    result.hint = '账号已创建，密码未能保存。请管理员重置密码，勿重复建号。'
  }
}
export async function runAdmin(ctx: Context, u: Lease, params: Data) {
  const op = String(params.operation)
  const create = op === 'users.create' || op === 'POST /api/v1/admin/users'
  const input = { ...params }
  const write =
    !input.preview &&
    op !== 'status' &&
    !/^(?:GET |dashboard$|.*\.(list|get|summary|breakdown|entries|filters|status|download|usage|keys|subscriptions|balance-history|partner-preview|refund-quote|overview)$)/.test(
      op,
    )
  if (write && !input.request_id) input.request_id = uid()
  try {
    const result = await u.call('admin_execute', input)
    if (create && !input.preview && result.state === 'succeeded' && !result.duplicate) deliverPassword(result)
    else delete result.initial_password
    if (!input.preview && adminExports.has(op)) return exportDelivery(ctx, u, result, input)
    return result
  } catch (e) {
    const failure = asError(e)
    const uncertain =
      failure.state === 'unknown' ||
      failure.state === 'pending' ||
      ['network_error', 'protocol_error', 'response_too_large'].includes(failure.error)
    if (!write || !uncertain) throw e
    const id = failure.request_id ?? input.request_id
    if (!id) throw e
    let state = 'unknown'
    try {
      const receipt = await u.call('admin_execute', { operation: 'status', request_id: id })
      if (
        receipt.request_id === id &&
        ['pending', 'unknown', 'succeeded', 'rejected'].includes(receipt.state)
      )
        state = receipt.state
    } catch {
      /* A failed check is not evidence that the write failed. */
    }
    if (state === 'succeeded')
      return {
        state,
        request_id: id,
        receipt_only: true,
        retry: false,
        hint: create
          ? '回执确认建号成功，未取得初始密码时请管理员重置。不要重新创建。'
          : '回执确认成功，请核对业务结果，不要重复提交。',
      }
    fail(state === 'rejected' ? 'operation_rejected' : 'operation_unconfirmed', {
      request_id: id,
      state,
      retry: false,
      http_status: failure.http_status,
      cause: failure.error,
      upstream_status: failure.upstream_status,
      next_action: 'stop',
      hint: '已核对原请求。未确认成功，禁止更换请求编号或参数重试，勿自行搜索凭据或源码。',
    })
  }
}

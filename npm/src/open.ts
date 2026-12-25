import { isProduction } from './production'
import { execFile } from 'node:child_process'
import path from 'node:path'
import { promisify } from 'node:util'
import { handoff } from './handoff'
import type { Lease } from './accounts'
import { Context, Data, sites } from './core'

const run = promisify(execFile)
// Accept only application destinations with typed identifiers. Never run a shell,
// use an arbitrary return URL, or put an access / refresh token in the browser.
export function destination(c: Context, cmd: string, r: Data) {
  const known: Record<string, [unknown, RegExp]> = {
    login: [r.verification_uri_complete, /^\/devices#code=[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$/],
    status: [r.manage, /^\/profile\/devices#sensitive-[0-9a-f]{32}$/],
    recharge_quote: [r.recharge_page, /^\/zh\/workspace\?panel=recharge$/],
    subscriptions: [r.purchase_page, /^\/zh\/workspace\?panel=subscription$/],
    billing_export: [r.download_page, /^\/billing\?export_id=[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/],
  }
  if (!Object.hasOwn(known, cmd)) return
  const [url, pattern] = known[cmd]
  if (typeof url === 'string' && url.startsWith(c.site + '/') && pattern.test(url.slice(c.site.length)))
    return url
}
async function openSystem(url: string) {
  const opts = { timeout: 5000, windowsHide: true, maxBuffer: 8192 }
  if (process.platform === 'darwin') await run('/usr/bin/open', [url], opts)
  else if (process.platform === 'win32')
    await run(
      path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'rundll32.exe'),
      ['url.dll,FileProtocolHandler', url],
      opts,
    )
  else if (process.platform === 'linux' && (process.env.DISPLAY || process.env.WAYLAND_DISPLAY))
    await run('/usr/bin/xdg-open', [url], opts)
  else throw Error('no_desktop')
}
export async function openPage(c: Context, cmd: string, r: Data, lease?: Lease, input: Data = {}) {
  const url = destination(c, cmd, r)
  if (!url || r.error || r.poll_error) return r
  r.browser = 'manual'
  if (
    !process.stdin.isTTY ||
    (c.env === 'prod' ? !isProduction(c.site) : c.site !== sites[c.env]) ||
    process.env.SSH_CONNECTION ||
    process.env.CI
  )
    return r
  if (lease && cmd !== 'login') {
    const intent: Data = { operation: cmd }
    if (cmd === 'recharge_quote') intent.amount = input.amount
    if (cmd === 'billing_export') {
      if (typeof r.export_id !== 'string' || !url.endsWith('=' + r.export_id)) return r
      intent.export_id = r.export_id
    }
    r.browser = await openPreview(c, lease, intent, url, openSystem)
    return r
  }
  try {
    await openSystem(url)
    r.browser = 'open_requested'
  } catch {
    /* Keep the validated manual URL and resumable pairing available. */
  }
  return r
}

// The caller already validated the site and destination. An unclaimed preview
// can mean either no launch or a timeout after launch. Only the former may
// open the original page, otherwise the user would see two browser tabs.
export async function openPreview(
  c: Context,
  lease: Lease,
  intent: Data,
  url: string,
  launch: (value: string) => Promise<void>,
  timeout?: number,
) {
  let opened = false
  try {
    const sent = await handoff(
      c,
      lease,
      intent,
      async (local) => {
        await launch(local)
        opened = true
      },
      timeout,
    )
    if (sent) return 'preview_sent'
  } catch {
    /* A failed listener or unsupported site still allows ordinary navigation. */
  }
  if (!opened) {
    try {
      await launch(url)
      return 'open_requested'
    } catch {
      /* The original manual link remains in the command result. */
    }
  }
  return 'manual'
}

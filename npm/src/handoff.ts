import { createServer } from 'node:http'
import { timingSafeEqual, randomBytes } from 'node:crypto'
import { once } from 'node:events'
import type { Lease } from './accounts'
import { Context, Data, hash, uid } from './core'

// Only the browser which received the unpredictable local path can obtain
// the proof. No site bearer, view ID or proof goes into a URL or CLI output.
export async function handoff(
  c: Context,
  lease: Lease,
  intent: Data,
  launch: (url: string) => Promise<void>,
  timeout = 15000,
) {
  const state = uid(),
    proof = randomBytes(32).toString('hex')
  const server = createServer({ requestTimeout: 5000, headersTimeout: 5000, maxHeaderSize: 8192 })
  let timer: NodeJS.Timeout | undefined
  try {
    server.listen(0, '127.0.0.1')
    await once(server, 'listening')
    const addr = server.address()
    if (!addr || typeof addr === 'string') return false
    const host = '127.0.0.1:' + addr.port
    const localPath = '/continue/' + state
    const { view_id } = await lease.call('browser_view', { ...intent, challenge: hash(proof) })
    if (typeof view_id !== 'string' || !/^[a-f0-9]{32}$/.test(view_id)) return false
    const nonce = uid()
    const action = c.site + '/api/v1/device/browser/view'
    let claimed = false
    const done = new Promise<boolean>((resolve) => {
      timer = setTimeout(() => resolve(false), timeout)
      server.on('request', (req, res) => {
        const value = Buffer.from(req.url ?? '')
        if (
          claimed ||
          req.method !== 'GET' ||
          req.headers.host !== host ||
          req.headers.origin ||
          value.length !== localPath.length ||
          !timingSafeEqual(value, Buffer.from(localPath))
        ) {
          res.writeHead(403).end()
          return
        }
        claimed = true
        res.writeHead(200, {
          'Content-Type': 'text/html; charset=utf-8',
          'Referrer-Policy': 'no-referrer',
          'Cache-Control': 'no-store',
          'Content-Security-Policy':
            "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; script-src 'nonce-" +
            nonce +
            "'; form-action " +
            action,
        })
        res.end(
          '<!doctype html><meta charset="utf-8"><title>TOK</title><form method="post" action="' +
            action +
            '"><input type="hidden" name="id" value="' +
            view_id +
            '"><input type="hidden" name="proof" value="' +
            proof +
            '"><button>继续查看</button></form><script nonce="' +
            nonce +
            '">document.forms[0].submit()</script>',
          () => resolve(true),
        )
      })
    })
    await launch('http://' + host + localPath)
    return await done
  } finally {
    clearTimeout(timer)
    server.close()
    server.closeAllConnections()
  }
}

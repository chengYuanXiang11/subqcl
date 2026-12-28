import { Readable } from 'node:stream'
import { exactRefundTarget } from './refund-json'

// The SDK parses a line with JSON.parse before invoking validation. At that
// point duplicate keys are gone and a fractional ID can look like an integer.
// Keep the SDK's newline framing and size limit, inspecting only refund calls.
function checkRefundLine(line: Buffer) {
  if (!line.includes('order_refund_') && !line.includes('\\u')) return line
  const text = line.toString('utf8')
  let message
  try {
    message = JSON.parse(text)
  } catch {
    return line // The SDK handles invalid JSON.
  }
  if (
    message?.method !== 'tools/call' ||
    !['order_refund_check', 'order_refund_request'].includes(message.params?.name)
  )
    return line

  const args = message.params?.arguments
  const allowed =
    message.params.name === 'order_refund_request'
      ? ['order_id', 'site_env', 'reason']
      : ['order_id', 'site_env']
  const exact = args && Object.keys(args).every((k) => allowed.includes(k)) && exactRefundTarget(text, true)
  if (exact) return line
  message.params.arguments = { site_env: args?.site_env } // Missing required ID yields a normal tool error.
  return Buffer.from(JSON.stringify(message) + '\n')
}

export function checkedStdin() {
  return Readable.from(
    (async function* () {
      let fragments: Buffer[] = []
      let size = 0
      for await (const chunk of process.stdin) {
        let start = 0
        while (start < chunk.length) {
          const newline = chunk.indexOf(10, start)
          const end = newline === -1 ? chunk.length : newline + 1
          size += end - start
          if (size > 10 * 1024 * 1024) throw new Error('MCP input too large')
          fragments.push(chunk.subarray(start, end))
          if (newline !== -1) {
            yield checkRefundLine(fragments.length === 1 ? fragments[0] : Buffer.concat(fragments, size))
            fragments = []
            size = 0
          }
          start = end
        }
      }
    })(),
  )
}

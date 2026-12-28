// Validate the original numeric token on both sides of the transport. Parsed
// JavaScript numbers alone cannot prove the input was an exact order ID.
export function exactRefundTarget(text: string, envelope: boolean) {
  // Count object members in the original JSON outside quoted strings. Each
  // duplicate, including an escaped spelling, reduces the decoded count.
  let members = 0
  let quoted = false
  for (let i = 0; i < text.length; i++) {
    if (quoted && text[i] === '\\') i++
    else if (text[i] === '"') quoted = !quoted
    else if (!quoted && text[i] === ':') members++
  }
  try {
    // A transport may put its own unrelated order_id under _meta. Check the
    // literal on the exact object passed as tool arguments.
    const targets = new WeakSet<object>()
    const parsed = JSON.parse(
      text,
      function (this: object, key: string, value: unknown, ctx?: { source?: string }) {
        if (value && typeof value === 'object' && !Array.isArray(value)) members -= Object.keys(value).length
        if (key === 'order_id' && ctx?.source && /^[1-9]\d*$/.test(ctx.source) && Number.isSafeInteger(value))
          targets.add(this)
        return value
      },
    )
    return members === 0 && targets.has(envelope ? parsed.params.arguments : parsed)
  } catch {
    return false
  }
}

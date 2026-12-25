import path from 'node:path'
import { atomic, Context, fail, read, sites } from './core'

export const production = { cn: 'https://token.autocoder.site', global: sites.prod }
export type Region = keyof typeof production
export const isProduction = (value: unknown) => value === production.cn || value === production.global
export const unavailableHint =
  '两个生产入口均未通过连接检查。请检查网络和服务状态，并用 subqcl update --check 检查 CLI 更新。不要自动升级、重试或切换到测试环境。'

// Installation is offline. This preference only orders discovery probes and
// cannot change the origin of a pending pairing or an authorized account.
export const regionFile = (c: Context) => path.join(c.root, 'region')
export function installedRegion(c: Context): Region | undefined {
  if (c.env !== 'prod') return
  const region = read(regionFile(c), true)
  if (region !== undefined && region !== 'cn' && region !== 'global') fail('unsafe_config')
  return region
}

const binding = (c: Context) => path.join(c.root, 'origin.json')
export function pinnedOrigin(c: Context, hint = installedRegion(c)) {
  const saved = read(binding(c), true)
  if (saved === undefined) return hint ? production[hint] : sites.prod
  const origin = JSON.parse(saved)
  if (!isProduction(origin)) fail('unsafe_config')
  return origin as string
}

// GET discovery is the only operation allowed to try an alternate origin.
// An edge preference may choose between known hosts, never introduce a URL.
async function probe(region: Region, request: typeof fetch) {
  const origin = production[region]
  try {
    const response = await request(origin + '/.well-known/oauth-protected-resource/mcp', {
      method: 'GET',
      redirect: 'error',
      credentials: 'omit',
      signal: AbortSignal.timeout(2400),
      headers: { accept: 'application/json' },
    })
    if (
      !response.ok ||
      response.headers.get('content-type')?.split(';')[0] !== 'application/json' ||
      !response.body
    ) {
      await response.body?.cancel()
      return
    }
    const chunks: Buffer[] = []
    let total = 0
    for await (const chunk of response.body as any) {
      if ((total += chunk.length) > 16384) return
      chunks.push(chunk)
    }
    const meta = JSON.parse(Buffer.concat(chunks).toString())
    if (
      meta?.resource !== origin + '/mcp' ||
      !Array.isArray(meta.authorization_servers) ||
      !meta.authorization_servers.includes(origin)
    )
      return
    const preference: Region | undefined =
      meta.subqcl_region === 'cn' || meta.subqcl_region === 'global' ? meta.subqcl_region : undefined
    return { region, preference }
  } catch {
    return
  }
}

function localPreference(): Region {
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
  return ['Asia/Shanghai', 'Asia/Urumqi', 'Asia/Chongqing'].includes(zone) ? 'cn' : 'global'
}

export async function selectProduction(hint?: Region, request: typeof fetch = fetch) {
  const first = hint ?? localPreference()
  const other = first === 'cn' ? 'global' : 'cn'
  const primary = await probe(first, request)
  if (primary && (!primary.preference || primary.preference === first)) return production[first]
  const alternate = await probe(other, request)
  if (alternate) return production[other]
  if (primary) return production[first]
  fail('production_unavailable', { retry: false, next_action: 'check_cli_update', hint: unavailableHint })
}

// Called under the account lock only when no credentials or pairing are in use.
export async function selectNewLogin(c: Context, request: typeof fetch = fetch) {
  if (c.env !== 'prod') return
  const file = binding(c)
  const previous = read(file, true)
  const origin = await selectProduction(c.region, request)
  if (previous !== JSON.stringify(origin)) atomic(file, JSON.stringify(origin), previous)
  c.site = origin
}

export async function connectionHint(c: Context, request: typeof fetch = fetch) {
  const current = c.site === production.cn ? 'cn' : 'global'
  const other = current === 'cn' ? 'global' : 'cn'
  const [a, b] = await Promise.all([probe(current, request), probe(other, request)])
  if (!a && !b) return unavailableHint
  if (!a)
    return '原生产入口不可用。另一入口可达，但可能属于不同账号库。请核对站点后重新授权，不要转发原凭据或重放操作。'
  return '生产入口可达，但本次请求未完成。请核对网络或服务状态，不要重复提交。'
}

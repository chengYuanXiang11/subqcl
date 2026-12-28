import path from 'node:path'
import { pinnedOrigin, installedRegion } from './production'
import {
  atomic,
  Context,
  context,
  Environment,
  fail,
  issue,
  object,
  pretty,
  read,
  sites,
  skills,
} from './core'
import { configLock } from './files'

const labels = { prod: '生产站', pre: '预发站', dev: '开发 A 站', subb: '开发 B 站' }
const environments = Object.keys(sites) as Environment[]
const valid = (s: unknown): s is Environment => typeof s === 'string' && Object.hasOwn(sites, s)
export const defaultFile = (c: Context) => path.join(path.dirname(c.root), 'default-site.json')
export function installedSites(c: Context) {
  const file = path.join(path.dirname(c.root), 'sites.json')
  const before = read(file, true)
  const registry: Record<string, Environment[]> = JSON.parse(before ?? '{}')
  if (!object(registry) || Object.values(registry).some((row) => !Array.isArray(row) || !row.every(valid)))
    fail('unsafe_config')
  return { file, before, registry }
}

function selection(c: Context) {
  const { registry } = installedSites(c)
  const installed = environments.filter((env) => Object.values(registry).some((row) => row.includes(env)))
  const chosen = JSON.parse(read(defaultFile(c), true) ?? 'null')
  if (chosen !== null && !valid(chosen)) fail('unsafe_config')
  const selected =
    chosen !== null
      ? installed.includes(chosen)
        ? chosen
        : null
      : installed.length === 1 && installed[0] === 'prod'
        ? 'prod'
        : null
  return { installed, selected }
}

export function siteList(c: Context) {
  const { installed, selected } = selection(c)
  return {
    selected,
    sites: installed.map((env) => ({
      env,
      name: labels[env],
      site: env === 'prod' ? pinnedOrigin(context('prod')) : sites[env],
      mcp: context(env).server,
    })),
    next_action: selected ? 'use_selected_site' : 'choose_site',
    ...(!selected && { hint: '请本人选择站点。停止本轮，不探测其他站点、不登录。' }),
  }
}

export function setDefault(c: Context, env: string) {
  return configLock(c, async () => {
    if (env !== 'clear' && (!valid(env) || !selection(c).installed.includes(env)))
      issue('environment', 'expected_installed_site')
    const file = defaultFile(c)
    atomic(file, env === 'clear' ? undefined : pretty(env), read(file, true))
    return siteList(c)
  })
}

// Both the stable launcher and its content-addressed executable are site-bound.
export function boundSite(file: string) {
  return environments.find(
    (env) => path.relative(path.dirname(file), path.join(context(env).root, 'bin')) === '',
  )
}

export function resolveSite(args: string[], file: string) {
  const bound = boundSite(file)
  const regional = args[0] === '--region'
  const region = regional ? args.splice(0, 2)[1] : undefined
  if (
    (regional && region !== 'cn' && region !== 'global') ||
    args.some((a) => a === '--region' || a.startsWith('--region='))
  )
    issue('region', 'expected_cn_or_global')
  if (regional && ((bound && bound !== 'prod') || args.includes('--env')))
    fail('site_mismatch', { next_action: 'stop' })
  const explicit = args[0] === '--env'
  const env = explicit ? args.splice(0, 2)[1] : bound
  if ((explicit && !valid(env)) || args.some((a) => a === '--env' || a.startsWith('--env=')))
    fail('invalid_environment', {
      next_action: 'stop',
      hint: '仅接受命令前的 --env prod、--env pre、--env dev 或 --env subb。不要猜测站点。',
    })
  if (bound && env !== bound) fail('site_mismatch', { next_action: 'stop', environment: bound })
  const chosen = (e: Environment) => {
    const c = context(e)
    if (e === 'prod') {
      c.region = region === 'cn' || region === 'global' ? region : installedRegion(c)
      c.site = pinnedOrigin(c, c.region)
    }
    return c
  }
  if (regional) return chosen('prod')
  if (valid(env)) return chosen(env)
  const prod = context('prod')
  if (!args.length || ['--version', 'docs', 'help', 'site'].includes(args[0]) || args.includes('--help'))
    return prod
  const { installed, selected } = selection(prod)
  if (selected && (selected === 'prod' || !['install', 'setup', 'mcp', 'skills'].includes(args[0])))
    return chosen(selected)
  if (installed.length)
    fail('site_selection_required', {
      ...siteList(prod),
      next_action: 'choose_site',
      hint: '请本人明确选择站点，再在命令前指定 --env prod、--env pre、--env dev 或 --env subb。不要尝试切站或登录。',
    })
  return chosen('prod')
}

export function requireSite(c: Context, supplied: unknown) {
  if (supplied !== undefined && supplied !== c.env)
    fail('site_mismatch', { next_action: 'stop', environment: c.env })
  if (supplied === undefined && selection(c).selected !== c.env)
    fail('site_selection_required', {
      ...siteList(c),
      next_action: 'choose_site',
      hint: '请核对默认站点或由本人明确选站，勿换站试探。',
    })
}

export function hostSkills(envs: Environment[]) {
  const routes = envs.map((env) => {
    const c = context(env)
    return `- ${labels[env]} (${env}) · ${c.server} · node ~/.config/subqcl-js/${env}/bin/subqcl.cjs`
  })
  const entry = routes.length
    ? ['本宿主入口，未选站时用下列任一启动器加 site list，只查本机，不访问账号：', ...routes].join('\n')
    : '本宿主未登记本地站点。'
  return { ...skills, 'SKILL.md': skills['SKILL.md'].replace('# TOK 个人助手', '# TOK 个人助手\n\n' + entry) }
}

import { context, Environment, sites } from './core'
import { Client } from './client'
import { launch } from './runner'
const args = process.argv.slice(2)
const env = (args[0] === '--env' ? args.splice(0, 2)[1] : 'prod') as Environment
if (!Object.hasOwn(sites, env) || args.some((a) => a === '--env' || a.startsWith('--env='))) {
  console.error(JSON.stringify({ error: 'invalid_environment' }))
  process.exitCode = 2
} else void launch(new Client(context(env)), args)

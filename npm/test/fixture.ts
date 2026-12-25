// Used only by the backend integration suite. Never included in npm pack.
import { context } from '../src/core'
import { Client } from '../src/client'
import { launch } from '../src/runner'
const ctx = context('dev')
const origin = process.env.SUBQCL_TEST_ORIGIN!
if (!/^https:\/\/127\.0\.0\.1:\d+$/.test(origin)) throw Error('expected local TLS fixture')
ctx.site = origin
const args = process.argv.slice(2)
if (args[0] === '--env' && args[1] === 'dev') args.splice(0, 2)
void launch(new Client(ctx), args)

import { asError } from './core'
import { Client } from './client'
import { launch } from './runner'
import { resolveSite } from './sites'

const args = process.argv.slice(2)
try {
  void launch(new Client(resolveSite(args, __filename)), args)
} catch (e) {
  console.error(JSON.stringify(asError(e)))
  process.exitCode = 2
}

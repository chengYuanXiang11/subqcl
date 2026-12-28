// Use structured test events so a skipped, TODO or renamed mandatory case cannot pass CI.
import { run } from 'node:test'
import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import assert from 'node:assert/strict'

process.chdir(fileURLToPath(new URL('.', import.meta.url)))
const mode = process.argv[2] ?? 'suite'
const gates = {
  suite: [
    '0.13.2 safe delivery',
    'three isolated sites',
    'production routing',
    'install-only region',
    'daily notices',
    'personal refunds',
    'stdio preserves refund',
    'personal-only CLI',
    'personal-only mode',
    'table shows an upgrade',
    'missing site API',
    'command contract:',
    'pairing generation:',
    'loopback handoff pins',
    'Windows home paths normalize',
    'transport diagnostics on an untrusted TLS',
    'admin-only status and revoke',
    'manual does not need login',
    'WorkBuddy resaves',
    'git ignored project',
    'dry-run stays',
    'poll errors preserve',
    'one 401 refresh',
    'timeout aborts',
    'real fetch rejects redirects',
    'batch host preflight',
    'mid-install I/O failure',
    'failed verification never leaves',
    'only 46 personal definitions',
    'admin confirmation is outside',
    'Q14',
    'Q16',
    'Q17',
    'Q18',
    'referral',
    'public changes',
    'B41',
    'Q21',
    'Q22',
    'Q23',
    'T081',
    'ops',
    'changes',
    'admin download',
  ],
  packed: ['fresh npm cache, exact upgrade'],
  windows: ['CC Switch discovery follows'],
}
assert.ok(Object.hasOwn(gates, mode), 'unknown gate')
const required = new Set(gates[mode])
const files =
  mode === 'suite'
    ? readdirSync('test')
        .filter((v) => v.endsWith('.test.mjs'))
        .sort()
        .map((v) => 'test/' + v)
    : [mode === 'packed' ? 'test/packed.mjs' : 'test/windows-protocol.mjs']
let passed = 0,
  failures = 0
for await (const { type, data } of run({ files, concurrency: true, timeout: 120000 })) {
  if (type !== 'test:pass' && type !== 'test:fail') continue
  if (type === 'test:fail' || data.skip || data.todo) {
    failures++
    console.error('FAIL / skip / todo', data.name, data.details.error?.message ?? '')
    continue
  }
  passed++
  for (const prefix of required)
    if (data.name === prefix || (prefix.length > 12 && data.name.startsWith(prefix))) required.delete(prefix)
}
console.log('Gate', mode, 'passed', passed, 'failed or skipped', failures, 'missing', required.size)
if (required.size) console.error([...required])
if (!passed || failures || required.size) process.exitCode = 1

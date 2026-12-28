import { build } from 'esbuild'
import { readFileSync, readdirSync, cpSync, rmSync, chmodSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'
process.chdir(fileURLToPath(new URL('.', import.meta.url)))
const { version } = JSON.parse(readFileSync('package.json'))
const skills = {}
for (const name of readdirSync('../skill', { recursive: true }).sort()) {
  if (name.endsWith('.md'))
    skills[name.split(path.sep).join('/')] = readFileSync('../skill/' + name, 'utf8')
}
rmSync('skill', { force: true, recursive: true })
cpSync('../skill', 'skill', { recursive: true })
// Keep tarball checksums stable under private and CI umasks. Only the public
// Markdown copies in the build directory are packaged.
for (const name of Object.keys(skills)) chmodSync(path.join('skill', name), 0o644)
const main = {
  absWorkingDir: process.cwd(),
  platform: 'node',
  format: 'cjs',
  target: 'node22',
  bundle: true,
  minify: true,
  legalComments: 'eof',
  metafile: true,
  banner: { js: '#!/usr/bin/env node' },
  define: { __VERSION__: JSON.stringify(version), __SKILL__: JSON.stringify(skills) },
}
for (const [entry, out] of [
  ['src/index.ts', 'bin/cli.cjs'],
  ...(process.argv.includes('--test')
    ? [
        ['test/fixture.ts', 'test-dist/client.cjs'],
        ['test/api.ts', 'test-dist/api.cjs'],
        ['src/index.ts', 'test-dist/candidate.cjs'],
      ]
    : []),
]) {
  const previous = out === 'test-dist/candidate.cjs'
  await build({
    ...main,
    define: previous ? { ...main.define, __VERSION__: JSON.stringify('0.0.0') } : main.define,
    entryPoints: [entry],
    outfile: out,
  })
  chmodSync(out, 0o755)
  if (
    entry === 'src/index.ts' &&
    (readFileSync(out).length > 900000 || readFileSync(out, 'utf8').includes('SUBQCL_TEST_'))
  )
    throw new Error('invalid production bundle')
}

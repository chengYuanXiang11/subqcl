// No GUI or credentials. Exercise a production account lease and real HTTP callbacks.
import assert from 'node:assert/strict'
import { get } from 'node:http'
import api from '../test-dist/api.cjs'
const c = api.context('dev')
assert.match(process.env.SUBQCL_TEST_ORIGIN, /^https:\/\/127\.0\.0\.1:\d+$/)
c.site = process.env.SUBQCL_TEST_ORIGIN
const lease = await new api.Accounts(c).lease('personal', false)
const intent = { operation: 'recharge_quote', amount: 20 }
const request = (url, headers = {}) =>
  new Promise((resolve, reject) => {
    get(url, { headers }, (res) => {
      let data = ''
      res.on('data', (v) => (data += v))
      res.on('end', () => resolve({ status: res.statusCode, body: data, headers: res.headers }))
    }).on('error', reject)
  })
let issued, localURL
const result = await api.handoff(c, lease, intent, async (url) => {
  assert.match(url, /^http:\/\/127\.0\.0\.1:\d+\/continue\/[0-9a-f]{32}$/)
  assert.equal((await request(url, { Host: 'wrong.example' })).status, 403)
  assert.equal((await request(url, { Origin: 'https://wrong.example' })).status, 403)
  assert.equal((await request(url.replace(/\/[^/]+$/, '/wrong-state'))).status, 403)
  const page = await request(url)
  assert.equal(page.status, 200)
  assert.equal(page.headers['cache-control'], 'no-store')
  assert.match(page.headers['content-security-policy'], /frame-ancestors 'none'/)
  assert.ok(page.body.includes('action="' + c.site + '/api/v1/device/browser/view"'))
  assert.doesNotMatch(page.body, /Bearer|access_token|refresh_token/)
  issued = api.hash(/name="proof" value="([a-f0-9]{64})"/.exec(page.body)[1])
  localURL = url
  assert.equal((await request(url)).status, 403)
})
assert.equal(result, true)
await assert.rejects(request(localURL))
assert.equal(await api.handoff(c, lease, intent, async () => {}, 25), false)
const launches = []
const launch = async (url) => {
  launches.push(url)
}
const direct = c.site + '/purchase?tab=recharge'
assert.equal(
  await api.openPreview(c, lease, { ...intent, amount: 11 }, direct, launch, 50),
  'open_requested',
)
assert.deepEqual(launches, [direct])
assert.equal(await api.openPreview(c, lease, intent, direct, launch, 50), 'manual')
assert.equal(launches.length, 2)
assert.match(launches[1], /^http:\/\/127\.0\.0\.1:/)
console.log(issued)

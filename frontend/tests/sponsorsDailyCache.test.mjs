// 「赞助名单一天一次」缓存单测（node --test frontend/tests/sponsorsDailyCache.test.mjs）
// 口径：每过本地 24 点之后的第一次打开才去网关；当天其余时间用当天缓存，不再请求；
//       当天失败（网关不可达）也记一天，当天不重复狂试。
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  SPONSOR_DAY_KEY,
  SPONSOR_PAYLOAD_KEY,
  localDayString,
  readSponsorsDay,
  saveSponsorsDay,
  clearSponsorsDay,
} from '../src/utils/sponsorsDailyCache.js'

// 最小 localStorage 替身
function fakeStorage(seed = {}) {
  const map = new Map(Object.entries(seed))
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => { map.set(k, String(v)) },
    removeItem: (k) => { map.delete(k) },
    dump: () => Object.fromEntries(map),
  }
}

const DAY1 = '2027-01-01'
const DAY2 = '2027-01-02'
const PAYLOAD = {
  source: 'gateway',
  has_sponsors: true,
  has_thanks: true,
  sponsors: [{ name: '张三', amount: '¥10.00' }],
  thanks: [{ name: 'alice' }],
  updated_at: '2027-01-01T10:00:00+08:00',
}

test('localDayString 用本地时区（本地 24 点翻篇，不是 UTC）', () => {
  assert.equal(localDayString(new Date(2027, 0, 1, 0, 0, 0)), '2027-01-01')
  assert.equal(localDayString(new Date(2027, 0, 1, 23, 59, 59)), '2027-01-01')
  assert.equal(localDayString(new Date(2027, 0, 2, 0, 0, 0)), '2027-01-02')
  assert.equal(localDayString(new Date(2027, 11, 31, 23, 0, 0)), '2027-12-31')
  // 月/日补零
  assert.equal(localDayString(new Date(2027, 8, 5, 12, 0, 0)), '2027-09-05')
  assert.equal(localDayString('not a date'), '')
})

test('当天第一次：没有记录 → attempted=false，应去网关拉一次', () => {
  const storage = fakeStorage()
  const r = readSponsorsDay(storage, DAY1)
  assert.deepEqual(r, { attempted: false, payload: null })
})

test('成功拉取后：当天再次打开不再请求，拿回当天名单', () => {
  const storage = fakeStorage()
  saveSponsorsDay(storage, PAYLOAD, DAY1)
  assert.equal(storage.getItem(SPONSOR_DAY_KEY), DAY1)
  const saved = JSON.parse(storage.getItem(SPONSOR_PAYLOAD_KEY))
  assert.equal(saved.day, DAY1)
  assert.equal(saved.sponsors[0].name, '张三')

  const r = readSponsorsDay(storage, DAY1)
  assert.equal(r.attempted, true)
  assert.equal(r.payload.sponsors[0].name, '张三')
  assert.equal(r.payload.has_sponsors, true)
})

test('当天失败（payload=null）：记了日期 → 当天不再重试，payload 为 null（页面用静态名单）', () => {
  const storage = fakeStorage()
  saveSponsorsDay(storage, null, DAY1)
  assert.equal(storage.getItem(SPONSOR_DAY_KEY), DAY1)
  assert.equal(storage.getItem(SPONSOR_PAYLOAD_KEY), null)

  const r = readSponsorsDay(storage, DAY1)
  assert.equal(r.attempted, true)
  assert.equal(r.payload, null)
})

test('跨天：过了 24 点后的第一次打开 → attempted=false（重新去网关拉一次）', () => {
  const storage = fakeStorage()
  saveSponsorsDay(storage, PAYLOAD, DAY1)
  assert.equal(readSponsorsDay(storage, DAY1).attempted, true)
  // 新的一天：日期串不同 → 视为当天第一次
  const r = readSponsorsDay(storage, DAY2)
  assert.deepEqual(r, { attempted: false, payload: null })
  // 旧的 payload 不会被当成今天的数据
  assert.equal(JSON.parse(storage.getItem(SPONSOR_PAYLOAD_KEY)).day, DAY1)
})

test('失败后同样跨天重试（前一天失败不影响今天）', () => {
  const storage = fakeStorage()
  saveSponsorsDay(storage, null, DAY1)
  assert.equal(readSponsorsDay(storage, DAY1).attempted, true)
  assert.equal(readSponsorsDay(storage, DAY2).attempted, false)
})

test('payload 损坏 / 日期对不上：仍算已尝试（不重复请求），但不返回数据', () => {
  const bad = fakeStorage({ [SPONSOR_DAY_KEY]: DAY1, [SPONSOR_PAYLOAD_KEY]: '{not json' })
  assert.deepEqual(readSponsorsDay(bad, DAY1), { attempted: true, payload: null })

  const wrongDay = fakeStorage({
    [SPONSOR_DAY_KEY]: DAY1,
    [SPONSOR_PAYLOAD_KEY]: JSON.stringify({ ...PAYLOAD, day: '2026-12-31' }),
  })
  assert.deepEqual(readSponsorsDay(wrongDay, DAY1), { attempted: true, payload: null })

  const staleDay = fakeStorage({
    [SPONSOR_DAY_KEY]: DAY1,
    [SPONSOR_PAYLOAD_KEY]: JSON.stringify({ ...PAYLOAD, day: DAY1 }),
  })
  // 记录是昨天的，今天是新的一天 → 重新拉
  assert.deepEqual(readSponsorsDay(staleDay, DAY2), { attempted: false, payload: null })
})

test('localStorage 不可用（getItem/setItem 抛错）时退回内存兜底，同会话不重复请求', () => {
  const broken = {
    getItem: () => { throw new Error('denied') },
    setItem: () => { throw new Error('denied') },
    removeItem: () => { throw new Error('denied') },
  }
  clearSponsorsDay(broken)
  assert.deepEqual(readSponsorsDay(broken, DAY1), { attempted: false, payload: null })
  saveSponsorsDay(broken, PAYLOAD, DAY1)
  const r = readSponsorsDay(broken, DAY1)
  assert.equal(r.attempted, true)
  assert.equal(r.payload.sponsors[0].name, '张三')
  // 换天要重新拉
  assert.equal(readSponsorsDay(broken, DAY2).attempted, false)
  clearSponsorsDay(broken)
})

test('同一天第二次保存（例如换设备重拉）覆盖当天名单', () => {
  const storage = fakeStorage()
  saveSponsorsDay(storage, PAYLOAD, DAY1)
  saveSponsorsDay(storage, { ...PAYLOAD, sponsors: [{ name: '李四' }] }, DAY1)
  const r = readSponsorsDay(storage, DAY1)
  assert.equal(r.payload.sponsors[0].name, '李四')
  assert.equal(r.payload.day, DAY1)
})

// 离线兜底：跨天且当天拉取失败时，仍返回「最近一次成功」的名单（不回退内置静态）
test('跨天拉取失败：回落到最近一次成功名单', () => {
  const storage = fakeStorage()
  saveSponsorsDay(storage, { sponsors: [{ name: 'A' }], has_sponsors: true }, '2026-12-31')
  saveSponsorsDay(storage, null, '2027-01-01')
  const r = readSponsorsDay(storage, '2027-01-01')
  assert.equal(r.attempted, true)
  assert.equal(r.payload?.sponsors?.[0]?.name, 'A')
})

test('未拉过时没有最近名单 → payload 为 null（用内置静态）', () => {
  const storage = fakeStorage()
  saveSponsorsDay(storage, null, '2027-01-01')
  const r = readSponsorsDay(storage, '2027-01-01')
  assert.equal(r.attempted, true)
  assert.equal(r.payload, null)
})

import { isDeceased } from './deceased.js'

// 在世最高辈分（看板本地计算）：成员列表需登录才拿得到，
// 公开 /members/stats 不再返回在世者姓名，避免未登录泄露。
// 入参为当前房支范围内的成员（/members 已按房支过滤），口径与后端 aliveCondSQL 一致。
export function oldestLiving(members) {
  const alive = (members || []).filter(m => m && Number(m.generation) >= 1 && !isDeceased(m))
  if (!alive.length) return { generation: 0, words: [], members: [] }
  const generation = Math.min(...alive.map(m => Number(m.generation)))
  const list = alive
    .filter(m => Number(m.generation) === generation)
    .map(m => ({ ...m, name: m.name || `${m.surname || ''}${m.given_name || ''}` }))
  return {
    generation,
    words: [...new Set(list.map(m => m.generation_word).filter(Boolean))],
    members: list,
  }
}

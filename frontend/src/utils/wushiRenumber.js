// 垂珠世系圖页数变化时原地重排页码（问题2）。
//
// 世系圖（DiejiBookPages）是子组件、自己取数排版后回报名数。旧做法在页数
// 回报/开关切换时 rebuildAfterReorder：先清空 sheets 再重排——子组件随
// sheets 清空被卸载、重挂后重新取数，开关开启要等它反复取数排版，
// 目录里也迟迟没有世系圖，看起来「开启不了」。
// 页数变化其实只影响插入点之后各页的页码与行傳页码对照表，原地改即可，
// 不清空 sheets、不卸载子组件。返回重建的行傳页码对照表 {memberId: pageNo}。
export function renumberSheetsForWushi(sheets, wushiPos, wushiPages) {
  const list = sheets || []
  const pos = Math.max(0, Math.min(Number(wushiPos) || 0, list.length))
  const pages = Math.max(0, Number(wushiPages) || 0)
  const bioPageMap = {}
  list.forEach((sh, i) => {
    sh.pageNo = (i + 1) + (i >= pos ? pages : 0)
    if (sh.kind === 'bio') {
      ;(sh.right || []).concat(sh.left || []).forEach((cell) => {
        if (cell && cell.id) bioPageMap[cell.id] = sh.pageNo
      })
    }
  })
  return bioPageMap
}

<template>
  <!-- 牌記（版權頁）：全書末頁，四行小字（堂號／修次／紀年／藏板）
       实物依据：參考圖集 实体族谱/牌记-01（牌记三行式）、牌记-02（「敦本堂藏板」）
       口径：行数少反而庄重；無堂號時不寫「堂號」「藏板」兩行，只留修次與紀年。
       自定義（1.4.1.1202.3 起）：四行文案都可由「✏️ 自定義」彈窗改寫；空串 = 回落原預設，
       **任何一行只要算出來是空串就不渲染**，絕不顯示空白行（列印也就永遠是原來那幾行）。 -->
  <div class="clp" :style="{ '--clp-u': unit + 'px' }">
    <div class="clp-frame">
      <div class="clp-in">
        <div class="clp-head">牌　記</div>
        <div class="clp-lines" :style="{ fontSize: (unit * fitScale) + 'px' }">
          <div class="clp-line" v-if="lineTanghao">{{ lineTanghao }}</div>
          <div class="clp-line" v-if="lineXiuci">{{ lineXiuci }}</div>
          <div class="clp-line year" v-if="lineYear">{{ lineYear }}</div>
          <div class="clp-line cang" v-if="lineCang">{{ lineCang }}</div>
        </div>
        <div class="clp-foot" v-if="note">{{ note }}</div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  tanghao: { type: String, default: '' },       // 堂號；空 → 不寫堂號與藏板行
  xiuci: { type: String, default: '重修' },      // 修次（創修/初修/二修…）
  yearLabel: { type: String, default: '' },      // 紀年（歲次丙午／公元二〇二六年）
  cang: { type: String, default: '' },           // 藏板行自定義；空 → 堂號＋「藏板」（無堂號則不出行）
  note: { type: String, default: '' },           // 底注（可空）
  unit: { type: Number, default: 16 },           // 基準字號（px）
})

// 所有文案先 trim：只有空白/全角空格 = 沒填 → 回落預設；預設也空 → 整行不渲染。
const t = (v) => String(v == null ? '' : v).trim()
const lineTanghao = computed(() => t(props.tanghao))
const lineXiuci = computed(() => t(props.xiuci))
const lineYear = computed(() => t(props.yearLabel))
// 藏板行：自定義優先；留空 = 原預設「X堂藏板」（堂號為空則不出藏板行，與改前完全一致）
const lineCang = computed(() => {
  const c = t(props.cang)
  if (c) return c
  return lineTanghao.value ? lineTanghao.value + '藏板' : ''
})
// 長文案自適應：A3 橫版內框高 1123px、基準字號 26px 時，單行「藏板」字（1.55em）放到 16 字剛好滿；
// 超過就按字數等比縮小四行的字號與行距（等比 → 高度基本恆定），避免文字壓出牌記框/被打印裁掉。
// 短文案（含全部預設值）fitScale = 1，渲染與改版前逐像素一致。
const FIT_CHARS = 16
const maxChars = computed(() => Math.max(1,
  ...[lineTanghao.value, lineXiuci.value, lineYear.value, lineCang.value].map(s => Array.from(s).length)))
const fitScale = computed(() => Math.min(1, FIT_CHARS / maxChars.value))
</script>

<style scoped>
.clp {
  width: 100%; height: 100%; box-sizing: border-box;
  display: flex; align-items: center; justify-content: center;
  font-size: var(--clp-u, 16px); color: #1a1a1a;
  font-family: "Songti SC", "SimSun", "STSong", "宋体", serif;
}
.clp-frame { border: 3px double #1a1a1a; padding: 0.45em; background: #fffdf6; }
.clp-in { border: 1px solid #1a1a1a; padding: 1.2em 1.6em 1em;
          display: flex; flex-direction: column; align-items: center; gap: 1.1em; }
.clp-head {
  writing-mode: vertical-rl; text-orientation: upright;
  font-size: 1.5em; font-weight: 700; letter-spacing: 0.3em; color: #111;
}
.clp-lines { display: flex; flex-direction: row-reverse; justify-content: center; gap: 1.15em; }
.clp-line {
  writing-mode: vertical-rl; text-orientation: upright;
  font-family: "KaiTi", "STKaiti", "Kaiti SC", "楷体", serif;
  font-size: 1.45em; letter-spacing: 0.26em; line-height: 1.25;
}
.clp-line.year { font-size: 1.25em; color: #3a2a18; }
.clp-line.cang { font-size: 1.55em; color: #3a2a18; }
.clp-foot { font-size: 0.85em; color: #6b5a44; letter-spacing: 0.08em; }
</style>

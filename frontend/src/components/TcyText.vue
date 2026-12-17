<template>
  <span class="tcy-root"><template v-for="(seg, i) in segments" :key="i"><span v-if="seg.tcy" class="tcy">{{ seg.text }}</span><template v-else>{{ seg.text }}</template></template></span>
</template>

<script setup>
// 單一根 span：在 display:flex 的豎排容器（如 .ph-text）裡仍是一個 flex item，
// 不會因為拆成多個片段而改變換列/居中行為。
import { computed } from 'vue'
import { tcySegments } from '../utils/verticalText'

const props = defineProps({
  text: { type: [String, Number], default: '' },
})
const segments = computed(() => tcySegments(props.text))
</script>

<style scoped>
/* 漢字按豎排直立；數字/西文也**逐字直立**（upright）沿豎列往下排 —— 2026-08-02 就是
   10 個直立的字，不再旋轉也不再橫排成一格（屬主 2026-12-17：要「豎起來」）。 */
.tcy-root { text-orientation: mixed; }
.tcy {
  text-orientation: upright;
  letter-spacing: 0;
}
</style>

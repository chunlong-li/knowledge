<template>
  <div class="wd">
    <div class="wd-head">
      <div class="wd-word">{{ entry.w }}</div>
      <div class="wd-head-info">
        <div v-if="entry.py" class="wd-py">{{ entry.py }}</div>
        <div class="wd-tags">
          <el-tag size="small" effect="plain" :type="entry.kind === 'idiom' ? 'warning' : entry.kind === 'term' ? 'success' : ''">
            {{ entry.kind === 'idiom' ? '成语' : entry.kind === 'term' ? '族谱术语' : '词语' }}
          </el-tag>
          <el-tag v-if="entry.ab" size="small" effect="plain">首字母 {{ entry.ab }}</el-tag>
        </div>
      </div>
    </div>

    <p class="wd-exp">{{ entry.exp || '（暂无释义）' }}</p>

    <div v-if="hasExtra" class="wd-extra">
      <div v-if="src" class="wd-row"><span class="wd-label">出处</span><span>{{ src }}</span></div>
      <div v-if="quote" class="wd-row"><span class="wd-label">引用</span><span>{{ quote }}</span></div>
      <div v-if="example" class="wd-row"><span class="wd-label">例句</span><span>{{ example }}</span></div>
      <div v-if="usage" class="wd-row"><span class="wd-label">用法</span><span>{{ usage }}</span></div>
      <div v-if="similar" class="wd-row"><span class="wd-label">近义</span><span>{{ similar }}</span></div>
      <div v-if="opposite" class="wd-row"><span class="wd-label">反义</span><span>{{ opposite }}</span></div>
      <div v-if="structure" class="wd-row"><span class="wd-label">结构</span><span>{{ structure }}</span></div>
      <div v-if="spelling" class="wd-row"><span class="wd-label">易错</span><span>{{ spelling }}</span></div>
      <div v-if="notice" class="wd-row"><span class="wd-label">辨析</span><span>{{ notice }}</span></div>
      <div v-if="story && !compact" class="wd-row"><span class="wd-label">故事</span><span>{{ story }}</span></div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  entry: { type: Object, required: true },
  compact: { type: Boolean, default: false }
})

const x = computed(() => props.entry.extra || {})

// extra 里的字段可能是字符串 / 数组 / {text, book} 对象，统一转成可读文本
function fmt(v) {
  if (!v) return ''
  if (typeof v === 'string') return v
  if (Array.isArray(v)) return v.map(fmt).join('')
  if (typeof v === 'object') return [v.text, v.book].filter(Boolean).join(' —— ')
  return String(v)
}
const example = computed(() => fmt(x.value.example))
const usage = computed(() => fmt(x.value.usage))
const structure = computed(() => fmt(x.value.structure))
const notice = computed(() => fmt(x.value.notice))
const src = computed(() => {
  const s = x.value.source
  if (!s) return ''
  if (typeof s === 'string') return s
  return [s.text, s.book].filter(Boolean).join(' —— ')
})
const quote = computed(() => {
  const q = x.value.quote
  if (!q) return ''
  if (typeof q === 'string') return q
  return [q.text, q.book].filter(Boolean).join(' —— ')
})
const listOf = (v) => {
  if (!v) return ''
  if (Array.isArray(v)) return v.filter(Boolean).join('、')
  return String(v)
}
const similar = computed(() => listOf(x.value.similar))
const opposite = computed(() => listOf(x.value.opposite))
const spelling = computed(() => {
  const s = x.value.spelling
  if (!s) return ''
  return [s.right ? '正确：' + s.right : '', s.wrong ? '误作：' + s.wrong : '', s.text || ''].filter(Boolean).join('；')
})
const story = computed(() => fmt(x.value.story))
const hasExtra = computed(() => src.value || quote.value || similar.value || opposite.value || spelling.value || story.value ||
  example.value || usage.value || structure.value || notice.value)
</script>

<style scoped>
.wd { padding: 2px 0; }
.wd-head { display: flex; align-items: flex-start; gap: 14px; border-bottom: 1px solid #f0e9db; padding-bottom: 10px; }
.wd-word { font-size: 34px; line-height: 1.15; font-family: "Kaiti SC", "STKaiti", "KaiTi", serif; color: #3a3226; word-break: break-all; }
.wd-head-info { padding-top: 4px; min-width: 0; }
.wd-py { font-size: 15px; color: #8a6b3b; margin-bottom: 6px; }
.wd-tags { display: flex; flex-wrap: wrap; gap: 6px; }
.wd-exp { margin: 10px 0 6px; font-size: 15px; line-height: 1.95; color: #2c2a26; }
.wd-extra { margin-top: 6px; }
.wd-row { display: flex; gap: 8px; font-size: 13px; line-height: 1.8; color: #6b6252; margin: 3px 0; }
.wd-label { flex: 0 0 34px; color: #a2967f; }
.wd-row > span:last-child { min-width: 0; word-break: break-word; }
@media (max-width: 768px) {
  .wd-word { font-size: 28px; }
  .wd-exp { font-size: 14.5px; }
}
</style>

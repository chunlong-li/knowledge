<template>
  <div class="dw">
    <!-- 左：检索 + 结果 -->
    <aside class="dw-side">
      <el-input
        v-model="q"
        size="large"
        :placeholder="kind === 'idiom' ? '输入成语，或拼音 / 首字母' : kind === 'term' ? '输入族谱术语，如 字辈、派语、昭穆' : '输入词语，或拼音 / 首字母'"
        clearable
        @input="onInput"
        @clear="search"
        @keyup.enter="search"
      >
        <template #prefix><el-icon><Search /></el-icon></template>
      </el-input>

      <div class="dw-sum">
        <template v-if="booting">正在初始化词典数据（首次约 3 秒）…</template>
        <template v-else-if="loading">查询中…</template>
        <template v-else-if="entry">「{{ entry.w }}」</template>
        <template v-else-if="q.trim()">共 {{ total }} 条</template>
        <template v-else>
          <template v-if="kind === 'term'">收录族谱术语 {{ meta.terms || 76 }} 条（本地补充）</template>
          <template v-else-if="kind === 'idiom'">收录成语 {{ (meta.idioms || 49639).toLocaleString() }} 条 · 支持拼音/首字母</template>
          <template v-else>收录词语 {{ (meta.words || 254157).toLocaleString() }} 条 · 支持拼音/首字母</template>
        </template>
      </div>

      <div class="dw-list" v-loading="loading">
        <button
          v-for="it in items"
          :key="it.w + it.kind"
          type="button"
          class="dw-item"
          :class="{ active: entry && entry.w === it.w }"
          @click="pick(it.w)"
        >
          <span class="dwi-word">{{ it.w }}</span>
          <span class="dwi-meta">
            <span v-if="it.py" class="dwi-py">{{ it.py }}</span>
            <span class="dwi-brief">{{ it.brief }}</span>
          </span>
        </button>
        <el-empty v-if="!items.length && !loading && !booting" :image-size="60" description="没有找到" />
      </div>

      <div v-if="!q.trim()" class="dw-examples">
        <div class="dw-ex-title">试试这些</div>
        <button v-for="e in examples" :key="e" type="button" class="dw-ex" @click="setQ(e)">{{ e }}</button>
      </div>
    </aside>

    <!-- 右：词条详情 -->
    <section class="dw-main" ref="detailEl">
      <div v-if="!entry" class="dw-blank">
        <div class="dwb-word">{{ kindLabel }}</div>
        <p v-if="kind === 'idiom'">输入成语（如「一帆风顺」）或拼音首字母；也可以在知识库正文里选中文字，点「词典」直接查。</p>
        <p v-else-if="kind === 'term'">输入族谱术语（如「字辈」「派语」「昭穆」「出继」）；正文里选中这些词，点「词典」也能直接查。</p>
        <p v-else>输入词语（如「家族」「祠堂」）或拼音；也可以在知识库正文里选中文字，点「词典」直接查。</p>
      </div>
      <article v-else class="dw-entry">
        <DictWordDetail :entry="entry" />
      </article>
    </section>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { ElMessage } from 'element-plus'
import api from '../api'
import DictWordDetail from '../components/DictWordDetail.vue'

const props = defineProps({
  kind: { type: String, default: 'word' }, // word | idiom
  initialQ: { type: String, default: '' }
})

const q = ref(props.initialQ || '')
const items = ref([])
const total = ref(0)
const entry = ref(null)
const loading = ref(false)
const booting = ref(false)
const detailEl = ref(null)
let timer = null
let seq = 0
let detailSeq = 0

const kindLabel = computed(() => props.kind === 'idiom' ? '成语' : props.kind === 'term' ? '族谱术语' : '词语')
const meta = ref({})
const examples = computed(() => props.kind === 'idiom'
  ? ['一帆风顺', '光宗耀祖', '饮水思源', '慎终追远', '诗礼传家']
  : props.kind === 'term'
    ? ['字辈', '字辈派语', '昭穆', '出继', '兼祧', '堂号', '谱序', '房支']
    : ['家族', '祠堂', '族谱', '世系', '字辈'])

function isMobile() {
  try { return window.matchMedia('(max-width: 768px)').matches } catch (e) { return false }
}

function onInput() {
  if (timer) clearTimeout(timer)
  timer = setTimeout(() => search(), 280)
}

function syncUrl() {
  const qv = q.value.trim()
  const hash = '#/dict?tab=' + props.kind + (qv ? '&q=' + encodeURIComponent(qv) : '')
  try {
    if (location.hash !== hash) window.history.replaceState(null, '', location.pathname + location.search + hash)
  } catch (e) { /* ignore */ }
}

async function search() {
  if (timer) { clearTimeout(timer); timer = null }
  const my = ++seq
  loading.value = true
  try {
    const { data } = await api.get('/dict/words', {
      params: { q: q.value.trim(), kind: props.kind, limit: 60 }
    })
    if (my !== seq) return
    items.value = data.items || []
    total.value = data.total || 0
    syncUrl()
    if (data.entry) {
      entry.value = data.entry
      await nextTick()
    } else if (items.value.length) {
      await pick(items.value[0].w, { silent: true, scroll: false })
    } else {
      entry.value = null
    }
  } catch (e) {
    if (my === seq) ElMessage.error(e.message || '查询失败')
  } finally {
    if (my === seq) loading.value = false
  }
}

async function pick(w, opts = {}) {
  const my = opts.gen || ++detailSeq
  try {
    const { data } = await api.get('/dict/words', { params: { q: w, kind: props.kind, limit: 1 } })
    if (my !== detailSeq) return
    if (data.entry) {
      entry.value = data.entry
      if (opts.scroll !== false && isMobile()) {
        await nextTick()
        if (detailEl.value) detailEl.value.scrollIntoView({ behavior: 'smooth', block: 'start' })
      }
    }
  } catch (e) {
    if (!opts.silent) ElMessage.error(e.message || '读取失败')
  }
}

function setQ(t) {
  q.value = t
  search()
}

onMounted(async () => {
  booting.value = true
  try {
    const { data } = await api.get('/dict/words/meta')
    meta.value = data || {}
  } catch (e) { /* 首次初始化失败时由搜索给出错误 */ }
  booting.value = false
  await search()
})

onBeforeUnmount(() => { if (timer) clearTimeout(timer) })
</script>

<style scoped>
.dw { display: flex; gap: 16px; align-items: flex-start; }
.dw-side {
  flex: 0 0 340px;
  width: 340px;
  position: sticky;
  top: 0;
  background: #fff;
  border: 1px solid #e8e0d0;
  border-radius: 12px;
  padding: 12px;
}
.dw-sum { margin: 10px 2px 6px; font-size: 12px; color: #8a7f6c; min-height: 18px; }
.dw-list { max-height: calc(100vh - 340px); min-height: 200px; overflow: auto; margin: 0 -4px; padding: 0 4px; }
.dw-item {
  display: flex; align-items: flex-start; gap: 8px; width: 100%;
  padding: 8px; margin-bottom: 2px;
  border: 0; border-radius: 8px; background: transparent; cursor: pointer; text-align: left;
}
.dw-item:hover { background: #f7f2e7; }
.dw-item.active { background: #f1e7d3; }
.dwi-word { flex: 0 0 auto; font-size: 17px; color: #3a3226; max-width: 132px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dwi-meta { display: flex; flex-direction: column; min-width: 0; }
.dwi-py { font-size: 12px; color: #8a6b3b; }
.dwi-brief { font-size: 11px; color: #b5a98f; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dw-examples { margin-top: 10px; border-top: 1px dashed #efe8da; padding-top: 8px; }
.dw-ex-title { font-size: 11px; color: #b5a98f; margin-bottom: 6px; }
.dw-ex {
  border: 1px solid #ece2cf; background: #fbf7ee; color: #6b5330;
  border-radius: 6px; padding: 2px 8px; font-size: 12.5px; margin: 0 5px 5px 0; cursor: pointer;
}
.dw-ex:hover { background: #f3e6cc; }

.dw-main { flex: 1; min-width: 0; background: #fff; border: 1px solid #e8e0d0; border-radius: 12px; }
.dw-blank { padding: 60px 28px; text-align: center; color: #8a7f6c; }
.dwb-word { font-size: 48px; color: #d8c7a3; font-family: "Kaiti SC", "STKaiti", "KaiTi", serif; margin-bottom: 10px; }
.dw-blank p { margin: 6px auto 0; max-width: 460px; font-size: 14px; line-height: 1.9; }
.dw-entry { padding: 18px 22px 26px; }

@media (max-width: 900px) {
  .dw-side { flex: 0 0 300px; width: 300px; }
}
@media (max-width: 768px) {
  .dw { display: block; }
  .dw-side { width: auto; position: static; padding: 10px; }
  .dw-list { max-height: 38vh; min-height: 120px; }
  .dw-main { margin-top: 12px; }
  .dw-entry { padding: 14px 14px 22px; }
}
</style>

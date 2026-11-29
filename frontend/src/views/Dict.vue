<template>
  <div class="dict-page">
    <div class="dict-inner">
      <div class="dict-top">
        <el-button link class="dict-back" @click="$router.push('/')">← 返回知识库</el-button>
        <div class="dict-title">
          中华字典
          <span class="dict-sub">2.1 万字 · 25 万词语 · 5 万成语 · 族谱术语 · 离线可查</span>
        </div>
        <div class="dict-spacer" />
        <span class="dict-src" :title="source">数据：{{ source }}</span>
      </div>

      <div class="dict-tabs">
        <button type="button" class="dict-tab" :class="{ active: tab === 'char' }" @click="switchTab('char')">汉字</button>
        <button type="button" class="dict-tab" :class="{ active: tab === 'word' }" @click="switchTab('word')">词语</button>
        <button type="button" class="dict-tab" :class="{ active: tab === 'idiom' }" @click="switchTab('idiom')">成语</button>
        <button type="button" class="dict-tab" :class="{ active: tab === 'term' }" @click="switchTab('term')">族谱</button>
        <span class="dict-tab-hint">选中正文里的字/词，也可以直接点「词典」查</span>
      </div>

      <div v-if="tab === 'char'" class="dict-body">
        <!-- 左：检索 + 结果 -->
        <aside class="dict-side">
          <el-input
            v-model="q"
            class="dict-q"
            size="large"
            placeholder="输入汉字、拼音或释义关键词"
            clearable
            @input="onInput"
            @clear="search"
            @keyup.enter="search"
          >
            <template #prefix><el-icon><Search /></el-icon></template>
          </el-input>

          <div class="dict-filters">
            <el-input v-model="radical" placeholder="部首" maxlength="2" clearable class="f-radical" @change="search" @keyup.enter="search" @clear="search" />
            <el-select v-model="strokes" placeholder="笔画" clearable class="f-strokes" @change="search">
              <el-option v-for="n in 40" :key="n" :label="n + ' 画'" :value="n" />
            </el-select>
          </div>

          <div class="dict-sum">
            <template v-if="loading">查询中…</template>
            <template v-else-if="mode === 'char' && entry">「{{ entry.c }}」</template>
            <template v-else-if="mode === 'pinyin'">拼音匹配 {{ total }} 字</template>
            <template v-else-if="mode === 'text'">释义中含「{{ q.trim() }}」的 {{ total }} 字</template>
            <template v-else-if="mode === 'browse'">
              <template v-if="!q.trim() && !radical.trim() && !strokes">常用字（显示前 {{ items.length }} 个）</template>
              <template v-else>共 {{ total }} 字</template>
            </template>
            <template v-else>{{ total }} 个字</template>
            <span v-if="q.trim() && items.length && mode !== 'char'" class="dict-sum-limit">（显示前 {{ items.length }} 个）</span>
          </div>

          <div class="dict-list" v-loading="loading">
            <button
              v-for="it in items"
              :key="it.w"
              type="button"
              class="dict-item"
              :class="{ active: entry && entry.c === it.w }"
              @click="pick(it.w)"
            >
              <span class="di-char">{{ it.w }}</span>
              <span class="di-info">
                <span class="di-py">{{ it.py.join(' / ') }}</span>
                <span class="di-sub">{{ it.rd }}部 · {{ it.st }}画</span>
              </span>
            </button>
            <el-empty v-if="!items.length && !loading" :image-size="60" description="没有找到匹配的字" />
          </div>
        </aside>

        <!-- 右：字详情 -->
        <section class="dict-main" ref="detailEl">
          <div v-if="notFound" class="dict-blank">
            <div class="db-char">?</div>
            <p>字典中暂未收录「{{ q.trim() }}」。</p>
          </div>
          <div v-else-if="!entry" class="dict-blank">
            <div class="db-char">典</div>
            <p>输入汉字查看读音、部首、笔画与详细释义；也可以输入拼音（如 <b>zhong</b>）或释义关键词（如 <b>太阳</b>）。</p>
          </div>
          <article v-else class="dict-entry">
            <header class="de-head">
              <div class="de-char">{{ entry.c }}</div>
              <div class="de-head-info">
                <div class="de-pys">
                  <span v-for="p in entry.py" :key="p" class="de-py">{{ p }}</span>
                </div>
                <div class="de-tags">
                  <el-tag size="small" effect="plain">部首 {{ entry.rd || '—' }}</el-tag>
                  <el-tag size="small" effect="plain">{{ entry.st }} 画</el-tag>
                  <el-tag v-if="structOf(entry.s)" size="small" effect="plain">{{ structOf(entry.s) }}</el-tag>
                  <el-tag size="small" effect="plain" :type="freqType(entry.fq)">{{ freqOf(entry.fq) }}</el-tag>
                  <el-tag v-if="entry.tr" size="small" effect="plain">繁体 {{ entry.tr }}</el-tag>
                  <el-tag v-if="entry.vr" size="small" effect="plain">异体 {{ entry.vr }}</el-tag>
                </div>
              </div>
            </header>

            <el-alert
              v-if="alias"
              class="de-alias"
              type="info"
              :closable="false"
              show-icon
              :title="'「' + q.trim() + '」是繁体/异体，下面显示「' + entry.c + '」的释义'"
            />

            <div v-if="related.length" class="de-related">
              <span class="dr-label">同音字</span>
              <button v-for="r in related" :key="r.w" type="button" class="dr-chip" @click="pick(r.w)">{{ r.w }}</button>
            </div>

            <div class="de-body">
              <div v-for="(pr, i) in entry.d || []" :key="i" class="pron">
                <div class="pron-py">{{ pr.pinyin || (entry.py[i] || '') }}</div>
                <template v-if="pr.explanations && pr.explanations.length">
                  <div v-for="(ex, j) in pr.explanations" :key="j" class="ex">
                    <p class="ex-content">{{ ex.content }}</p>
                    <div v-if="ex.detail && ex.detail.length" class="ex-quotes">
                      <div v-for="(d, k) in ex.detail" :key="k" class="quote">
                        <span class="q-text">{{ d.text }}</span>
                        <span v-if="d.book" class="q-book">—— {{ d.book }}</span>
                      </div>
                    </div>
                    <div v-if="ex.words && ex.words.length" class="ex-words">
                      <el-tooltip
                        v-for="w in ex.words.slice(0, 16)"
                        :key="w.word"
                        :content="w.text || w.word"
                        placement="top"
                        :show-after="200"
                      >
                        <span class="word-chip">{{ w.word }}</span>
                      </el-tooltip>
                      <span v-if="ex.words.length > 16" class="words-more">等 {{ ex.words.length }} 个词</span>
                    </div>
                  </div>
                </template>
                <p v-else class="ex-content muted">（该读音暂无详细释义）</p>
              </div>
              <p v-if="!hasDetail" class="de-no-detail">该字暂无详细释义，仅收录基本读音与笔画信息。</p>
            </div>
          </article>
        </section>
      </div>

      <DictWords v-else :key="tab" :kind="tab" :initial-q="wordQ" />
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import api from '../api'
import DictWords from './DictWords.vue'

const route = useRoute()

const tab = ref('char')
const wordQ = ref('')
const q = ref('')
const radical = ref('')
const strokes = ref(null)
const loading = ref(false)
const items = ref([])
const total = ref(0)
const mode = ref('')
const entry = ref(null)
const related = ref([])
const alias = ref(false)
const notFound = ref(false)
const chars = ref(0)
const source = ref('中华字典')
const detailEl = ref(null)

let timer = null
let listSeq = 0
let detailSeq = 0
const STRUCT = {
  D0: '独体', D1: '镶嵌', A0: '品字形',
  B0: '上下', B1: '上下相等', B2: '上小下大', B3: '上大下小', B4: '田字',
  E0: '上中下', E1: '上中下相等', E2: '上中下不等',
  H0: '左右', H1: '左右相等', H2: '左窄右宽', H3: '左宽右窄',
  M0: '左中右', M1: '左中右相等', M2: '左中右不等',
  Q0: '全包围', R0: '半包围', R1: '左包右', R2: '左上包右下', R3: '右上包左下',
  R4: '左下包右上', R5: '上包下', R6: '下包上'
}
const FREQ = { 0: '最常用', 1: '较常用', 2: '次常用', 3: '二级字', 4: '三级字', 5: '生僻字' }
const structOf = (s) => STRUCT[s] || ''
const freqOf = (f) => FREQ[f] || ''
const freqType = (f) => (f === 0 ? 'success' : f >= 4 ? 'info' : '')

const hasDetail = computed(() => {
  const d = entry.value && entry.value.d
  return Array.isArray(d) && d.some((p) => (p.explanations || []).length)
})

function isMobile() {
  try { return window.matchMedia('(max-width: 768px)').matches } catch (e) { return false }
}

function onInput() {
  if (timer) clearTimeout(timer)
  timer = setTimeout(() => search(), 280)
}

// 地址栏同步用 history.replaceState（不走 vue-router）：
// App.vue 的 router-view 以 $route.fullPath 为 key，走 router 会导致整个页面重挂载、输入框失焦。
function syncUrl() {
  const qv = q.value.trim()
  const hash = '#/dict?tab=char' + (qv ? '&q=' + encodeURIComponent(qv) : '')
  try {
    if (location.hash !== hash) window.history.replaceState(null, '', location.pathname + location.search + hash)
  } catch (e) { /* ignore */ }
}

function switchTab(t) {
  if (tab.value === t) return
  tab.value = t
  wordQ.value = ''
  try {
    window.history.replaceState(null, '', location.pathname + location.search + '#/dict?tab=' + t)
  } catch (e) { /* ignore */ }
  if (t === 'char' && !entry.value) search()
}

async function search() {
  if (timer) { clearTimeout(timer); timer = null }
  const my = ++listSeq          // 列表请求序号：过期响应直接丢弃
  const myDetail = ++detailSeq  // 同时作废还在路上的详情请求
  loading.value = true
  try {
    const { data } = await api.get('/dict/search', {
      params: {
        q: q.value.trim(),
        radical: radical.value.trim(),
        strokes: strokes.value || '',
        limit: 60
      }
    })
    if (my !== listSeq) return
    items.value = data.items || []
    total.value = data.total || 0
    mode.value = data.mode || ''
    syncUrl()
    if (data.entry) {
      if (myDetail !== detailSeq) return
      entry.value = data.entry
      related.value = data.related || []
      alias.value = !!data.alias && data.entry.c !== q.value.trim()
      notFound.value = false
    } else if (mode.value === 'char') {
      entry.value = null
      related.value = []
      alias.value = false
      notFound.value = true
    } else if (items.value.length) {
      await pick(items.value[0].w, { silent: true, scroll: false, gen: myDetail })
    } else {
      entry.value = null
      related.value = []
      alias.value = false
      notFound.value = false
    }
  } catch (e) {
    if (my === listSeq) ElMessage.error(e.message || '查询失败')
  } finally {
    if (my === listSeq) loading.value = false
  }
}

async function pick(w, opts = {}) {
  const my = opts.gen || ++detailSeq
  try {
    const { data } = await api.get('/dict/char', { params: { q: w } })
    if (my !== detailSeq) return
    entry.value = data.entry
    related.value = data.related || []
    alias.value = !!data.alias && data.entry && data.entry.c !== w
    notFound.value = false
    if (opts.scroll !== false && isMobile()) {
      await nextTick()
      if (detailEl.value) detailEl.value.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }
  } catch (e) {
    if (my === detailSeq && !opts.silent) ElMessage.error(e.message || '读取失败')
  }
}

onMounted(async () => {
  const qp = route.query && route.query.q
  const tp = route.query && route.query.tab
  if (tp === 'word' || tp === 'idiom' || tp === 'term') {
    tab.value = tp
    if (qp) wordQ.value = String(qp)
  } else if (qp) {
    q.value = String(qp)
  }
  try {
    const { data } = await api.get('/dict/meta')
    chars.value = data.chars || 0
    if (data.source) source.value = data.source
  } catch (e) { /* ignore */ }
  if (tab.value === 'char') await search()
})

onBeforeUnmount(() => { if (timer) clearTimeout(timer) })
</script>

<style scoped>
.dict-page {
  height: 100%;
  overflow: auto;
  background: #f5f3ee;
  -webkit-overflow-scrolling: touch;
}
.dict-inner { max-width: 1180px; margin: 0 auto; padding: 14px 18px 34px; }
.dict-top { display: flex; align-items: center; gap: 12px; margin-bottom: 12px; }
.dict-back { font-size: 13px; }
.dict-title { font-size: 18px; font-weight: 600; color: #3a3226; }
.dict-sub { margin-left: 8px; font-size: 12px; font-weight: 400; color: #a2967f; }
.dict-spacer { flex: 1; }
.dict-src { font-size: 11px; color: #b5a98f; white-space: nowrap; }
.dict-tabs { display: flex; align-items: center; gap: 6px; margin: 0 0 12px; }
.dict-tab {
  border: 1px solid #e6dbc5; background: #fff; color: #7b6a4d;
  border-radius: 999px; padding: 4px 16px; font-size: 14px; cursor: pointer;
}
.dict-tab:hover { background: #f8f2e6; }
.dict-tab.active { background: #8a6b3b; border-color: #8a6b3b; color: #fff; }
.dict-tab-hint { margin-left: 8px; font-size: 11px; color: #b5a98f; }

.dict-body { display: flex; gap: 16px; align-items: flex-start; }
.dict-side {
  flex: 0 0 320px;
  width: 320px;
  position: sticky;
  top: 0;
  background: #fff;
  border: 1px solid #e8e0d0;
  border-radius: 12px;
  padding: 12px;
}
.dict-filters { display: flex; gap: 8px; margin-top: 8px; }
.f-radical { width: 96px; flex: 0 0 96px; }
.f-strokes { flex: 1; }
.dict-sum { margin: 10px 2px 6px; font-size: 12px; color: #8a7f6c; min-height: 18px; }
.dict-sum-limit { color: #b5a98f; }
.dict-list { max-height: calc(100vh - 300px); min-height: 220px; overflow: auto; margin: 0 -4px; padding: 0 4px; }
.dict-item {
  display: flex; align-items: center; gap: 10px; width: 100%;
  padding: 8px 8px; margin-bottom: 2px;
  border: 0; border-radius: 8px; background: transparent; cursor: pointer; text-align: left;
}
.dict-item:hover { background: #f7f2e7; }
.dict-item.active { background: #f1e7d3; }
.di-char { font-size: 24px; line-height: 1; color: #3a3226; flex: 0 0 34px; text-align: center; }
.di-info { display: flex; flex-direction: column; min-width: 0; }
.di-py { font-size: 13px; color: #6b5d45; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.di-sub { font-size: 11px; color: #b5a98f; }

.dict-main { flex: 1; min-width: 0; background: #fff; border: 1px solid #e8e0d0; border-radius: 12px; }
.dict-blank { padding: 60px 28px; text-align: center; color: #8a7f6c; }
.dict-blank .db-char { font-size: 56px; color: #d8c7a3; line-height: 1; margin-bottom: 12px; font-family: serif; }
.dict-blank p { margin: 6px auto 0; max-width: 460px; font-size: 14px; line-height: 1.9; }
.dict-entry { padding: 18px 22px 26px; }
.de-head { display: flex; gap: 18px; align-items: flex-start; border-bottom: 1px solid #f0e9db; padding-bottom: 14px; }
.de-char { font-size: 64px; line-height: 1; font-family: "Kaiti SC", "STKaiti", "KaiTi", serif; color: #3a3226; }
.de-head-info { padding-top: 4px; min-width: 0; }
.de-pys { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 8px; }
.de-py { font-size: 18px; color: #8a6b3b; background: #faf5e9; border-radius: 6px; padding: 1px 8px; }
.de-tags { display: flex; flex-wrap: wrap; gap: 6px; }
.de-alias { margin: 12px 0 0; }
.de-related { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 14px; }
.dr-label { font-size: 12px; color: #a2967f; margin-right: 2px; }
.dr-chip { border: 1px solid #e4d6b8; background: #fbf7ee; color: #6b5330; border-radius: 6px; padding: 3px 9px; font-size: 15px; cursor: pointer; }
.dr-chip:hover { background: #f3e6cc; }
.de-body { padding-top: 10px; }
.pron { margin-bottom: 14px; }
.pron-py { display: inline-block; font-size: 13px; font-weight: 600; color: #8a6b3b; background: #f7f0e0; border-radius: 5px; padding: 2px 8px; margin: 6px 0; }
.ex { margin: 6px 0 10px; }
.ex-content { margin: 4px 0; font-size: 15px; line-height: 1.95; color: #2c2a26; }
.ex-content.muted { color: #a2967f; }
.ex-quotes { margin: 4px 0 6px 10px; padding-left: 10px; border-left: 2px solid #efe4cf; }
.quote { margin: 3px 0; font-size: 13px; line-height: 1.8; color: #6b6252; }
.q-book { color: #a2967f; margin-left: 4px; }
.ex-words { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
.word-chip { font-size: 12px; color: #7b5d38; background: #f7f2e7; border: 1px solid #ece2cf; border-radius: 5px; padding: 1px 7px; cursor: default; }
.words-more { font-size: 12px; color: #a2967f; align-self: center; }
.de-no-detail { color: #a2967f; font-size: 14px; }

@media print {
  .dict-top, .dict-side, .dict-src, .dict-back { display: none !important; }
  .dict-page { height: auto; overflow: visible; background: #fff; }
  .dict-inner { max-width: none; padding: 0; }
  .dict-body { display: block; }
  .dict-main { border: 0; }
  .de-char { font-size: 48px; }
}
@media (max-width: 900px) {
  .dict-side { flex: 0 0 280px; width: 280px; }
}
@media (max-width: 768px) {
  .dict-inner { padding: 10px 12px 26px; }
  .dict-src { display: none; }
  .dict-tab-hint { display: none; }
  .dict-tab { padding: 4px 13px; font-size: 13px; }
  .dict-body { display: block; }
  .dict-side { width: auto; position: static; padding: 10px; }
  .dict-list { max-height: 38vh; min-height: 120px; }
  .dict-main { margin-top: 12px; }
  .dict-entry { padding: 14px 14px 22px; }
  .de-head { gap: 12px; }
  .de-char { font-size: 52px; }
  .de-py { font-size: 16px; }
  .ex-content { font-size: 14.5px; }
}
</style>

<template>
  <teleport to="body">
    <!-- 选中文字后的浮动菜单：目前只有「词典」，以后加动作往 actions 里加 -->
    <div v-if="menu.visible" class="sel-menu" :style="menu.style" @mousedown.prevent>
      <button v-for="a in actions" :key="a.key" type="button" class="sel-action" @mousedown.prevent="runAction(a.key)">
        <el-icon><component :is="a.icon" /></el-icon>{{ a.label }}
      </button>
    </div>

    <!-- 词典结果面板 -->
    <div v-if="panel.visible" ref="panelEl" class="sel-panel" :style="panel.style" @mousedown.stop @wheel.prevent="onPanelWheel">
      <div class="sp-head">
        <span class="sp-title">{{ panelTitle() }}</span>
        <button type="button" class="sp-close" aria-label="关闭" @click="closeAll">✕</button>
      </div>
      <div class="sp-body">
        <div v-if="loading" class="sp-loading">
          <el-icon class="is-loading" :size="20"><Loading /></el-icon>
          <span>{{ mode === 'search' ? '正在搜索知识库…' : '正在查词典…' }}</span>
          <span v-if="slow && mode === 'dict'" class="sp-slow">首次查询词语/成语需要初始化词典（约 3 秒）</span>
        </div>
        <div v-else-if="error" class="sp-error">{{ error }}</div>
        <template v-else-if="mode === 'dict' && result">
          <!-- 汉字 -->
          <div v-if="result.type === 'char'" class="sp-char">
            <div class="spc-head">
              <span class="spc-char">{{ result.char.w }}</span>
              <span class="spc-py">{{ (result.char.py || []).join(' / ') }}</span>
            </div>
            <div class="spc-meta">
              部首 {{ result.char.rd || '—' }} · {{ result.char.st }} 画
              <el-tag size="small" effect="plain" :type="result.char.fq === 0 ? 'success' : result.char.fq >= 4 ? 'info' : ''">
                {{ freqOf(result.char.fq) }}
              </el-tag>
              <el-tag v-if="result.alias" size="small" effect="plain">繁体/异体</el-tag>
            </div>
            <p class="spc-brief">{{ result.char.brief || '（暂无释义）' }}</p>
            <div v-if="result.related && result.related.length" class="spc-rel">
              <span class="spc-rel-label">同音字</span>
              <button v-for="r in result.related" :key="r.w" type="button" class="spc-chip" @click="lookupText(r.w)">{{ r.w }}</button>
            </div>
          </div>

          <!-- 词语 / 成语 -->
          <DictWordDetail v-else-if="result.entry" :entry="result.entry" compact />

          <!-- 没查到 -->
          <div v-else class="sp-none">
            <p>词典里没有找到「{{ result.query }}」。</p>
            <div v-if="result.matches && result.matches.length" class="sp-matches">
              <div class="spc-rel-label">相近的词</div>
              <button v-for="m in result.matches" :key="m.w + m.kind" type="button" class="spc-chip" @click="lookupText(m.w)">
                {{ m.w }}<span class="spc-kind">{{ m.kind === 'idiom' ? '成语' : '词语' }}</span>
              </button>
            </div>
          </div>
        </template>

        <!-- 知识库搜索结果（按当前账号权限返回） -->
        <template v-else-if="mode === 'search'">
          <div v-if="!results.length" class="sp-none">
            <p>知识库里没有找到与「{{ anchorText() }}」相关的条目。</p>
          </div>
          <div v-else class="sp-results">
            <div class="sp-count">共 {{ searchTotal }} 条（按你的权限）</div>
            <button v-for="r in results" :key="r.id" type="button" class="sp-result" @click="openEntry(r.id)">
              <span class="spr-title">{{ r.title }}</span>
              <span v-if="r.category_name || r.updated_at" class="spr-meta">
                <span v-if="r.category_name">{{ r.category_name }}</span>
                <span v-if="r.updated_at">{{ (r.updated_at || '').slice(0, 10) }}</span>
                <span v-if="r.visibility && r.visibility !== '公开'" class="spr-vis">{{ r.visibility }}</span>
              </span>
              <span v-if="r.highlight" class="spr-hl" v-html="r.highlight"></span>
              <span v-else-if="r.excerpt || r.summary" class="spr-sum">{{ r.excerpt || r.summary }}</span>
            </button>
            <div v-if="searchTotal > results.length" class="spr-more" @click="searchAll">
              共 {{ searchTotal }} 条，查看全部 →
            </div>
          </div>
        </template>
      </div>
      <div class="sp-foot">
        <button v-if="mode === 'search'" type="button" class="sp-link" @click="searchAll">在知识库中搜索全部 →</button>
        <button v-else type="button" class="sp-link" @click="openFull">在字典中查看 →</button>
      </div>
    </div>
  </teleport>
</template>

<script setup>
import { reactive, ref, watch, onMounted, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Reading, Search as SearchIcon } from '@element-plus/icons-vue'
import api from '../api'
import DictWordDetail from './DictWordDetail.vue'

const route = useRoute()
const router = useRouter()

// 以后要加动作（如「复制」「搜索知识库」）直接往这里加
const actions = [
  { key: 'dict', label: '词典', icon: Reading },
  { key: 'search', label: '搜索', icon: SearchIcon }
]

const menu = reactive({ visible: false, style: {}, text: '' })
const panel = reactive({ visible: false, style: {} })
const loading = ref(false)
const slow = ref(false)
const error = ref('')
const result = ref(null)
const mode = ref('dict')       // dict | search
const results = ref([])        // 知识库搜索结果
const searchTotal = ref(0)
const panelEl = ref(null)

let anchor = null // { text, rect }
let lastText = ''
let selTimer = null
let slowTimer = null
const FREQ = { 0: '最常用', 1: '较常用', 2: '次常用', 3: '二级字', 4: '三级字', 5: '生僻字' }
const freqOf = (f) => FREQ[f] || ''

const anchorText = () => (anchor ? anchor.text : '')
const panelTitle = () => {
  if (mode.value === 'search') return '搜索 · ' + anchorText()
  const t = result.value && result.value.type
  const label = t === 'char' ? '汉字' : t === 'idiom' ? '成语' : t === 'term' ? '族谱术语' : t === 'word' ? '词语' : '词典'
  return label + ' · ' + anchorText()
}

function hideMenu() {
  menu.visible = false
}

function closeAll() {
  menu.visible = false
  panel.visible = false
  loading.value = false
  result.value = null
  results.value = []
  searchTotal.value = 0
  mode.value = 'dict'
  error.value = ''
  anchor = null
  lastText = ''
}

function inPopup(el) {
  return !!(el && el.closest && el.closest('.sel-menu, .sel-panel'))
}

function readSelection() {
  const sel = window.getSelection()
  if (!sel || sel.isCollapsed || sel.rangeCount === 0) return null
  const text = sel.toString().replace(/\s+/g, ' ').trim()
  if (!text || text.length > 30) return null
  if (!/[\u3400-\u9fff]/.test(text)) return null
  const range = sel.getRangeAt(0)
  const rect = range.getBoundingClientRect()
  if (!rect || (rect.width === 0 && rect.height === 0)) return null
  const node = range.commonAncestorContainer
  const el = node.nodeType === 1 ? node : node.parentElement
  if (!el) return null
  if (inPopup(el)) return null
  if (el.closest('input, textarea, [contenteditable="true"]')) return null
  if (!el.closest('.md-body, .card-sum, .card-title, .de-body, .doc')) return null
  return { text, rect }
}

function positionMenu(rect) {
  const vw = window.innerWidth
  const vh = window.innerHeight
  const w = 168
  const h = 38
  let left = rect.left + rect.width / 2 - w / 2
  left = Math.max(8, Math.min(left, vw - w - 8))
  let top = rect.top - h - 8
  if (top < 8) top = Math.min(rect.bottom + 8, vh - h - 8)
  menu.style = { top: top + 'px', left: left + 'px' }
}

function positionPanel(rect) {
  const vw = window.innerWidth
  const vh = window.innerHeight
  const w = Math.min(360, vw - 24)
  let left = rect.left + rect.width / 2 - w / 2
  left = Math.max(12, Math.min(left, vw - w - 12))
  const maxH = Math.min(420, Math.round(vh * 0.66))
  let top = rect.bottom + 10
  if (top + maxH > vh - 12) top = Math.max(12, rect.top - maxH - 10)
  panel.style = { top: top + 'px', left: left + 'px', width: w + 'px', maxHeight: maxH + 'px' }
}

function handleSelection() {
  const got = readSelection()
  if (!got) {
    hideMenu()
    return
  }
  // 面板开着时不再抢着弹菜单（避免点面板/选区变化互相打架）
  if (panel.visible) return
  if (got.text === lastText && menu.visible) return
  lastText = got.text
  anchor = got
  positionMenu(got.rect)
  menu.visible = true
}

function onMouseUp(e) {
  if (inPopup(e.target)) return
  setTimeout(handleSelection, 0)
}

function onSelectionChange() {
  if (selTimer) clearTimeout(selTimer)
  selTimer = setTimeout(handleSelection, 320)
}

function pointInPanel(e) {
  if (!panel.visible || !panelEl.value) return false
  const r = panelEl.value.getBoundingClientRect()
  return e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom
}

function onDocMouseDown(e) {
  // 面板内任意位置（含原生滚动条、内边距）都不关闭；只有点空白处才关
  if (inPopup(e.target) || pointInPanel(e)) return
  hideMenu()
  if (panel.visible) closeAll()
}

// 面板上滚轮只滚面板内容，不滚页面、不关闭
function onPanelWheel(e) {
  if (!panelEl.value) return
  const body = panelEl.value.querySelector('.sp-body')
  if (!body) return
  const dy = e.deltaMode === 1 ? e.deltaY * 16 : e.deltaY
  body.scrollTop += dy
}

function onKeyDown(e) {
  if (e.key === 'Escape') closeAll()
}

// 页面/窗口滚动或缩放时收起；但**面板内部滚动**（结果列表、词条详情）不能关，
// 否则滚轮和拖动滚动条都会把面板关掉。
function onScroll(e) {
  if (e && inPopup(e.target)) return
  if (menu.visible) hideMenu()
  if (panel.visible) closeAll()
}

function onResize() {
  if (menu.visible) hideMenu()
  if (panel.visible) closeAll()
}

function runAction(key) {
  if (!anchor) return
  const a = { text: anchor.text, rect: anchor.rect }
  menu.visible = false
  panel.visible = true
  positionPanel(a.rect)
  if (key === 'search') {
    mode.value = 'search'
    doSearch(a.text)
  } else {
    mode.value = 'dict'
    lookup(a.text)
  }
}

// 在知识库内搜索选中词（走 /entries 接口，后端按角色/密级过滤）
async function doSearch(text) {
  loading.value = true
  slow.value = false
  error.value = ''
  results.value = []
  searchTotal.value = 0
  if (slowTimer) { clearTimeout(slowTimer); slowTimer = null }
  try {
    const { data } = await api.get('/entries', { params: { q: text, page: 1, page_size: 8 } })
    results.value = data.items || []
    searchTotal.value = data.total || 0
  } catch (e) {
    error.value = e.message || '搜索失败'
  } finally {
    loading.value = false
  }
}

function openEntry(id) {
  closeAll()
  router.push('/entry/' + id)
}

function searchAll() {
  const q = anchorText()
  closeAll()
  router.push({ path: '/', query: q ? { q } : {} })
}

async function lookupText(text) {
  if (!anchor) return
  anchor = { text, rect: anchor.rect }
  lookup(text)
}

async function lookup(text) {
  loading.value = true
  slow.value = false
  error.value = ''
  result.value = null
  if (slowTimer) clearTimeout(slowTimer)
  slowTimer = setTimeout(() => { slow.value = true }, 1200)
  try {
    const { data } = await api.get('/dict/lookup', { params: { q: text } })
    result.value = data
  } catch (e) {
    error.value = e.message || '查询失败'
  } finally {
    if (slowTimer) { clearTimeout(slowTimer); slowTimer = null }
    loading.value = false
  }
}

function openFull() {
  const q = anchor ? anchor.text : ''
  const type = result.value && result.value.type
  const tab = type === 'char' ? 'char' : type === 'idiom' ? 'idiom' : type === 'term' ? 'term' : 'word'
  closeAll()
  router.push({ path: '/dict', query: { tab, q } })
}

watch(() => route.fullPath, () => closeAll())

onMounted(() => {
  document.addEventListener('mouseup', onMouseUp, true)
  document.addEventListener('selectionchange', onSelectionChange)
  document.addEventListener('mousedown', onDocMouseDown, true)
  document.addEventListener('keydown', onKeyDown, true)
  window.addEventListener('scroll', onScroll, true)
  window.addEventListener('resize', onResize)
})

onBeforeUnmount(() => {
  document.removeEventListener('mouseup', onMouseUp, true)
  document.removeEventListener('selectionchange', onSelectionChange)
  document.removeEventListener('mousedown', onDocMouseDown, true)
  document.removeEventListener('keydown', onKeyDown, true)
  window.removeEventListener('scroll', onScroll, true)
  window.removeEventListener('resize', onResize)
  if (selTimer) clearTimeout(selTimer)
  if (slowTimer) clearTimeout(slowTimer)
})
</script>

<style scoped>
.sel-menu {
  position: fixed;
  z-index: 4000;
  display: flex;
  background: #fff;
  border: 1px solid #e2d7c0;
  border-radius: 9px;
  box-shadow: 0 8px 24px rgba(60, 40, 10, .18);
  overflow: hidden;
}
.sel-action {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 8px 14px;
  border: 0;
  background: #fff;
  color: #5b4a2f;
  font-size: 14px;
  cursor: pointer;
  white-space: nowrap;
}
.sel-action:hover { background: #f7f1e4; }
.sel-panel {
  position: fixed;
  z-index: 4001;
  display: flex;
  flex-direction: column;
  background: #fff;
  border: 1px solid #e2d7c0;
  border-radius: 12px;
  box-shadow: 0 12px 40px rgba(60, 40, 10, .24);
  overflow: hidden;
}
.sp-head {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 9px 12px;
  border-bottom: 1px solid #f0e9db;
  background: #fcfaf5;
}
.sp-title { font-size: 12px; color: #8a7f6c; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin-right: 8px; }
.sp-close { flex: 0 0 auto; border: 0; background: none; color: #a2967f; font-size: 15px; cursor: pointer; line-height: 1; padding: 2px 4px; }
.sp-close:hover { color: #5b4a2f; }
.sp-body { flex: 1 1 auto; min-height: 0; overflow: auto; padding: 12px 14px; }
.sp-loading { display: flex; flex-direction: column; align-items: center; gap: 8px; padding: 22px 6px; color: #8a7f6c; font-size: 13px; }
.sp-slow { font-size: 12px; color: #b09a72; text-align: center; line-height: 1.6; }
.sp-error { color: #c45656; font-size: 13px; padding: 8px 0; }
.sp-foot { flex: 0 0 auto; padding: 7px 12px 9px; border-top: 1px solid #f5efe4; text-align: right; background: #fff; }
.sp-link { border: 0; background: none; color: #8a6b3b; font-size: 13px; cursor: pointer; }
.sp-link:hover { text-decoration: underline; }

.spc-head { display: flex; align-items: baseline; gap: 10px; border-bottom: 1px solid #f0e9db; padding-bottom: 8px; }
.spc-char { font-size: 40px; line-height: 1; font-family: "Kaiti SC", "STKaiti", "KaiTi", serif; color: #3a3226; }
.spc-py { font-size: 15px; color: #8a6b3b; }
.spc-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin: 8px 0 4px; font-size: 12px; color: #8a7f6c; }
.spc-brief { margin: 6px 0 4px; font-size: 13.5px; line-height: 1.85; color: #4a443a; }
.spc-rel { display: flex; flex-wrap: wrap; align-items: center; gap: 5px; margin-top: 8px; }
.spc-rel-label { font-size: 12px; color: #a2967f; margin-right: 2px; }
.spc-chip {
  border: 1px solid #e8dcc4; background: #fbf7ee; color: #6b5330;
  border-radius: 6px; padding: 1px 7px; font-size: 14px; cursor: pointer;
}
.spc-chip:hover { background: #f3e6cc; }
.spc-kind { font-size: 10px; color: #b09a72; margin-left: 3px; }
.sp-none { font-size: 13.5px; color: #6b6252; }
.sp-results { display: flex; flex-direction: column; gap: 2px; }
.sp-count { font-size: 11px; color: #a2967f; margin: 0 0 4px 2px; }
.sp-result {
  display: block; width: 100%; text-align: left; border: 0; background: transparent;
  padding: 7px 8px; border-radius: 8px; cursor: pointer;
}
.sp-result:hover { background: #f8f3e8; }
.spr-title { display: block; font-size: 14px; font-weight: 600; color: #3a3226; line-height: 1.5; word-break: break-word; }
.spr-meta { display: flex; flex-wrap: wrap; gap: 8px; font-size: 11px; color: #b5a98f; margin: 2px 0 3px; }
.spr-vis { color: #c58a3a; }
.spr-hl, .spr-sum { display: block; font-size: 12.5px; color: #6b6252; line-height: 1.7; word-break: break-word; }
.spr-hl :deep(mark) { background: #ffe9a8; padding: 0 1px; }
.spr-more { text-align: center; font-size: 12px; color: #8a6b3b; padding: 6px; cursor: pointer; }
.spr-more:hover { text-decoration: underline; }
.sp-none p { margin: 4px 0 10px; }
.sp-matches { display: flex; flex-wrap: wrap; align-items: center; gap: 5px; }
@media (max-width: 768px) {
  .sel-panel { border-radius: 10px; }
  .sp-body { padding: 10px 12px; }
}
</style>

package handler

import (
	"net/http"
	"strconv"
	"strings"

	"knowledge/internal/dict"

	"github.com/gin-gonic/gin"
)

// 中华字典（汉字字典）：离线内嵌数据，登录后可用。

// DictMeta GET /api/kb/dict/meta 字典概况（收录字数、来源、加载耗时）
func (h *Handler) DictMeta(c *gin.Context) {
	if h.Dict == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "字典未启用"})
		return
	}
	c.JSON(http.StatusOK, h.Dict.Meta())
}

// DictChar GET /api/kb/dict/char?q=中 单字详情（含繁体/异体回查与同音字）
func (h *Handler) DictChar(c *gin.Context) {
	if h.Dict == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "字典未启用"})
		return
	}
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供 q（汉字）"})
		return
	}
	e, alias := h.Dict.Lookup(q)
	if e == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "字典中未收录「" + q + "」", "query": q})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"entry":   e,
		"alias":   alias, // true = 通过繁体/异体命中
		"related": h.Dict.Related(e, 12),
		"source":  dict.DataSource,
	})
}

// DictSearch GET /api/kb/dict/search?q=&radical=&strokes=&limit=
// q 单字 = 精确查（响应里直接带 entry）；字母 = 拼音；多字 = 释义全文；空 = 浏览/筛选
func (h *Handler) DictSearch(c *gin.Context) {
	if h.Dict == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "字典未启用"})
		return
	}
	q := strings.TrimSpace(c.Query("q"))
	radical := c.Query("radical")
	strokes, _ := strconv.Atoi(c.Query("strokes"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	mode, total, items, entry, alias := h.Dict.Search(q, radical, strokes, limit)
	if mode == "error" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "字典数据加载失败"})
		return
	}
	resp := gin.H{
		"mode": mode, "total": total, "items": items,
		"query": q, "alias": alias, "source": dict.DataSource,
	}
	if entry != nil {
		resp["entry"] = entry
		resp["related"] = h.Dict.Related(entry, 12)
	}
	c.JSON(http.StatusOK, resp)
}

// dictCharBrief 汉字简介（选中字弹窗用，不含长篇释义）
type dictCharBrief struct {
	W  string   `json:"w"`
	PY []string `json:"py"`
	ST int      `json:"st"`
	RD string   `json:"rd"`
	FQ int      `json:"fq"`
	B  string   `json:"brief"`
}

func briefOf(e *dict.Entry) dictCharBrief {
	return dictCharBrief{W: e.C, PY: e.PY, ST: e.ST, RD: e.RD, FQ: e.FQ, B: e.B}
}

// DictWords GET /api/kb/dict/words?q=&kind=word|idiom&limit=
// 词语/成语检索：汉字前缀（无结果再子串）、拼音（taiyang/tai yang）、首字母（ty）。
// 命中完整词条时直接带 entry（含出处/用法/例句等 extra）。
func (h *Handler) DictWords(c *gin.Context) {
	if h.Words == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "词典未启用"})
		return
	}
	q := strings.TrimSpace(c.Query("q"))
	kind := strings.TrimSpace(c.Query("kind"))
	if kind != "word" && kind != "idiom" && kind != "term" {
		kind = ""
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	var entry *dict.WordEntry
	if q != "" {
		e, err := h.Words.Lookup(q)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "词典数据初始化失败：" + err.Error()})
			return
		}
		if e != nil && (kind == "" || e.Kind == kind) {
			entry = e
		}
	}
	total, items, err := h.Words.Search(q, kind, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "词典数据初始化失败：" + err.Error()})
		return
	}
	src := dict.DataSource
	if kind == "term" {
		src = dict.TermSource
	}
	c.JSON(http.StatusOK, gin.H{
		"query": q, "kind": kind, "total": total, "items": items,
		"entry": entry, "source": src,
	})
}

// DictWordsMeta GET /api/kb/dict/words/meta 词语/成语概况（首次访问会导入 dict.db）
func (h *Handler) DictWordsMeta(c *gin.Context) {
	if h.Words == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "词典未启用"})
		return
	}
	c.JSON(http.StatusOK, h.Words.Meta())
}

// DictLookup GET /api/kb/dict/lookup?q=太阳
// 选中字/词的统一查询：汉字 → 词语 → 成语；都查不到时给相近词建议。
func (h *Handler) DictLookup(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供 q"})
		return
	}
	// 1) 汉字
	if e, alias := h.Dict.Lookup(q); e != nil {
		c.JSON(http.StatusOK, gin.H{
			"type": "char", "query": q, "char": briefOf(e),
			"related": h.Dict.Related(e, 8), "alias": alias, "source": dict.DataSource,
		})
		return
	}
	// 2) 词语 / 成语
	if h.Words != nil {
		e, err := h.Words.Lookup(q)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "词典数据初始化失败：" + err.Error()})
			return
		}
		if e != nil {
			src := dict.DataSource
			if e.Kind == "term" {
				src = dict.TermSource
			}
			c.JSON(http.StatusOK, gin.H{"type": e.Kind, "query": q, "entry": e, "source": src})
			return
		}
		total, items, err := h.Words.Search(q, "", 8)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "词典数据初始化失败：" + err.Error()})
			return
		}
		if len(items) > 0 {
			c.JSON(http.StatusOK, gin.H{"type": "none", "query": q, "total": total, "matches": items, "source": dict.DataSource})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"type": "none", "query": q, "total": 0, "source": dict.DataSource})
}

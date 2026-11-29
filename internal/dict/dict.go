package dict

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// 中华字典（汉字字典）离线数据：来自 mapull/chinese-dictionary（MIT），
// 每个汉字含拼音、部首、笔画、结构、繁体/异体、详细释义（含古籍引证与例词）。
// 数据在编译时压缩内嵌；首次使用时懒加载进内存（约 15MB），不占启动时间、不落盘。

//go:embed data/char.jsonl.gz
var dataGz []byte

// DataVersion 数据版本（重建数据时同步修改；仅用于展示/排查）
const DataVersion = "2026-11-25"

// DataSource 数据来源（展示用）
const DataSource = "mapull/chinese-dictionary（MIT）"

// Entry 一个汉字
type Entry struct {
	C  string          `json:"c"`            // 汉字
	PY []string        `json:"py"`           // 拼音（多音字多个）
	ST int             `json:"st"`           // 笔画数
	RD string          `json:"rd"`           // 部首
	FQ int             `json:"fq"`           // 使用频率：0 最常用 … 5 生僻
	S  string          `json:"s"`            // 结构代码（D0/B2/H0…）
	TR string          `json:"tr,omitempty"` // 繁体
	VR string          `json:"vr,omitempty"` // 异体
	B  string          `json:"b"`            // 首条释义（列表摘要）
	D  json.RawMessage `json:"d"`            // 全部读音 + 详细释义（原样返回前端）

	pyPlain string
}

// Item 列表项（不含全文释义，减小响应）
type Item struct {
	C     string   `json:"w"`
	PY    []string `json:"py"`
	ST    int      `json:"st"`
	RD    string   `json:"rd"`
	FQ    int      `json:"fq"`
	Brief string   `json:"brief"`
}

func (e *Entry) item() Item {
	return Item{C: e.C, PY: e.PY, ST: e.ST, RD: e.RD, FQ: e.FQ, Brief: e.B}
}

// Store 字典内存索引
type Store struct {
	once    sync.Once
	entries []*Entry
	byChar  map[string]*Entry
	loadMS  int64
	err     error
}

// Open 创建字典（数据在首次查询时加载）
func Open() *Store { return &Store{} }

func (s *Store) ensure() error {
	s.once.Do(func() {
		start := time.Now()
		zr, err := gzip.NewReader(bytes.NewReader(dataGz))
		if err != nil {
			s.err = err
			return
		}
		defer zr.Close()
		sc := bufio.NewScanner(zr)
		sc.Buffer(make([]byte, 0, 64*1024), 2<<20)
		entries := make([]*Entry, 0, 22000)
		byChar := make(map[string]*Entry, 22000)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			var e Entry
			if err := json.Unmarshal(line, &e); err != nil {
				s.err = err
				return
			}
			e.pyPlain = plainPinyin(e.PY)
			entries = append(entries, &e)
			byChar[e.C] = &e
		}
		if err := sc.Err(); err != nil {
			s.err = err
			return
		}
		s.entries = entries
		s.byChar = byChar
		s.loadMS = time.Since(start).Milliseconds()
	})
	return s.err
}

// Plain 把带声调拼音转成无声调小写（供搜索用）
func Plain(s string) string { return plainPinyin([]string{s}) }

func plainPinyin(list []string) string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		var b strings.Builder
		for _, r := range strings.ToLower(p) {
			r = toneMap(r)
			if r >= 'a' && r <= 'z' {
				b.WriteRune(r)
			}
		}
		if b.Len() > 0 {
			out = append(out, b.String())
		}
	}
	return strings.Join(out, " ")
}

var tones = map[rune]rune{
	'ā': 'a', 'á': 'a', 'ǎ': 'a', 'à': 'a',
	'ē': 'e', 'é': 'e', 'ě': 'e', 'è': 'e',
	'ī': 'i', 'í': 'i', 'ǐ': 'i', 'ì': 'i',
	'ō': 'o', 'ó': 'o', 'ǒ': 'o', 'ò': 'o',
	'ū': 'u', 'ú': 'u', 'ǔ': 'u', 'ù': 'u',
	'ǖ': 'v', 'ǘ': 'v', 'ǚ': 'v', 'ǜ': 'v', 'ü': 'v',
	'ń': 'n', 'ň': 'n', 'ǹ': 'n', 'ḿ': 'm', 'ê': 'e',
}

func toneMap(r rune) rune {
	if v, ok := tones[r]; ok {
		return v
	}
	return r
}

// Count 收录字数
func (s *Store) Count() int {
	if s.ensure() != nil {
		return 0
	}
	return len(s.entries)
}

// LoadMS 首次加载耗时（毫秒）
func (s *Store) LoadMS() int64 {
	_ = s.ensure()
	return s.loadMS
}

// Meta 字典概况
func (s *Store) Meta() map[string]any {
	err := s.ensure()
	m := map[string]any{
		"ready":        err == nil,
		"chars":        len(s.entries),
		"source":       DataSource,
		"data_version": DataVersion,
	}
	if err != nil {
		m["error"] = err.Error()
	}
	if err == nil {
		m["load_ms"] = s.loadMS
	}
	return m
}

func (s *Store) sorted(list []*Entry) []*Entry {
	sort.Slice(list, func(i, j int) bool {
		if list[i].FQ != list[j].FQ {
			return list[i].FQ < list[j].FQ
		}
		if list[i].ST != list[j].ST {
			return list[i].ST < list[j].ST
		}
		return list[i].C < list[j].C
	})
	return list
}

// Lookup 精确查字；找不到时按繁体/异体回查。第二个返回值表示是否经繁体/异体命中。
func (s *Store) Lookup(q string) (*Entry, bool) {
	q = strings.TrimSpace(q)
	if q == "" || s.ensure() != nil {
		return nil, false
	}
	if e, ok := s.byChar[q]; ok {
		return e, false
	}
	for _, e := range s.entries {
		if strings.ContainsRune(e.TR, firstRune(q)) || strings.ContainsRune(e.VR, firstRune(q)) {
			return e, true
		}
	}
	return nil, false
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

// Related 同音字（列表展示用，最多 n 个）
func (s *Store) Related(e *Entry, n int) []Item {
	if e == nil || n <= 0 || s.ensure() != nil {
		return nil
	}
	base := e.pyPlain
	if base == "" {
		return nil
	}
	if i := strings.IndexByte(base, ' '); i > 0 {
		base = base[:i]
	}
	out := make([]*Entry, 0, 16)
	for _, x := range s.entries {
		if x == e || x.FQ >= 4 {
			continue
		}
		for _, p := range strings.Fields(x.pyPlain) {
			if p == base {
				out = append(out, x)
				break
			}
		}
	}
	s.sorted(out)
	if len(out) > n {
		out = out[:n]
	}
	items := make([]Item, 0, len(out))
	for _, x := range out {
		items = append(items, x.item())
	}
	return items
}

// Search 检索。mode：char/pinyin/text/browse
//   - q 为单个汉字 → 精确查（含繁体/异体回查）
//   - q 为纯字母 → 无声调拼音前缀（zhong / zhōng 都行）
//   - q 其他 → 在释义、繁体、异体里找包含该串的字
//   - q 为空 → 按部首/笔画浏览（无筛选时给最常用的一批）
func (s *Store) Search(q, radical string, strokes, limit int) (string, int, []Item, *Entry, bool) {
	if s.ensure() != nil {
		return "error", 0, nil, nil, false
	}
	if limit <= 0 || limit > 300 {
		limit = 60
	}
	q = strings.TrimSpace(q)
	radical = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(radical), "部"))

	// 单字：精确查
	if g := []rune(q); len(g) == 1 && unicode.Is(unicode.Han, g[0]) {
		if e, alias := s.Lookup(q); e != nil {
			return "char", 1, []Item{e.item()}, e, alias
		}
		return "char", 0, nil, nil, false
	}

	// 纯字母：拼音
	ascii := q != ""
	for _, r := range q {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == ' ' || r == '\'' || r == '’') {
			ascii = false
			break
		}
	}
	if ascii {
		pq := strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(q), "'", ""), " ", "")
		pq = Plain(pq)
		if pq != "" {
			hit := make([]*Entry, 0, 64)
			for _, e := range s.entries {
				if radical != "" && e.RD != radical {
					continue
				}
				if strokes > 0 && e.ST != strokes {
					continue
				}
				for _, p := range strings.Fields(e.pyPlain) {
					if strings.HasPrefix(p, pq) {
						hit = append(hit, e)
						break
					}
				}
			}
			s.sorted(hit)
			total := len(hit)
			items := itemsOf(hit, limit)
			return "pinyin", total, items, nil, false
		}
	}

	// 浏览（空查询 + 筛选）或全文（多字/混合）
	qb := []byte(q)
	hit := make([]*Entry, 0, 64)
	for _, e := range s.entries {
		if radical != "" && e.RD != radical {
			continue
		}
		if strokes > 0 && e.ST != strokes {
			continue
		}
		if q == "" {
			if radical != "" || strokes > 0 {
				hit = append(hit, e)
			}
			continue
		}
		if strings.Contains(e.B, q) || bytes.Contains(e.D, qb) ||
			strings.Contains(e.TR, q) || strings.Contains(e.VR, q) {
			hit = append(hit, e)
		}
	}
	if q == "" && radical == "" && strokes == 0 {
		// 无任何条件：给最常用的一批，供首屏浏览
		for _, e := range s.entries {
			if e.FQ == 0 {
				hit = append(hit, e)
			}
		}
		s.sorted(hit)
		total := len(hit)
		return "browse", total, itemsOf(hit, limit), nil, false
	}
	s.sorted(hit)
	total := len(hit)
	mode := "text"
	if q == "" {
		mode = "browse"
	}
	return mode, total, itemsOf(hit, limit), nil, false
}

func itemsOf(list []*Entry, limit int) []Item {
	if len(list) > limit {
		list = list[:limit]
	}
	items := make([]Item, 0, len(list))
	for _, e := range list {
		items = append(items, e.item())
	}
	return items
}

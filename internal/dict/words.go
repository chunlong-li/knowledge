package dict

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"database/sql"
	_ "embed"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	_ "github.com/mattn/go-sqlite3"
)

// 词语 / 成语 / 族谱术语数据：
//   - 词语、成语同源（mapull/chinese-dictionary，MIT）
//   - 族谱术语是本地补充的小词表（见 data/terms.jsonl），用来补齐字辈、派语、房支、谱序等
//
// 数据量大（约 30 万条），不入内存：首次使用时从内嵌数据导入 data 目录下的 dict.db
// （SQLite），之后按索引查询；dict.db 可随时删除，会自动重建。
//
//go:embed data/words.jsonl.gz
var wordsGz []byte

//go:embed data/idioms.jsonl.gz
var idiomsGz []byte

//go:embed data/terms.jsonl
var termsJSONL []byte

// WordsDataVersion 词语/成语/术语数据版本（重建数据时同步修改）
const WordsDataVersion = "2026-11-29.2"

// TermSource 族谱术语补充数据的来源说明
const TermSource = "家族谱牒术语补充（本地整理）"

// WordEntry 一条词语/成语/术语（完整）
type WordEntry struct {
	W     string          `json:"w"`
	Kind  string          `json:"kind"` // word | idiom | term
	PY    string          `json:"py"`
	Abbr  string          `json:"ab"`
	Exp   string          `json:"exp"`
	Extra json.RawMessage `json:"extra,omitempty"` // 出处/用法/例句/近反义/故事等
}

// WordItem 词语列表项
type WordItem struct {
	W     string `json:"w"`
	PY    string `json:"py"`
	Kind  string `json:"kind"`
	Brief string `json:"brief"`
}

// WordStore 词语/成语/术语存储（SQLite，懒加载）
type WordStore struct {
	mu     sync.Mutex
	db     *sql.DB
	path   string
	ready  bool
	err    error
	seedMS int64
}

// OpenWords 创建词语存储；dataDir 下会生成 dict.db
func OpenWords(dataDir string) *WordStore {
	return &WordStore{path: filepath.Join(dataDir, "dict.db")}
}

const wordSchema = `
CREATE TABLE IF NOT EXISTS dict_words (
  w TEXT NOT NULL,
  kind TEXT NOT NULL,
  py TEXT NOT NULL DEFAULT '',
  py_plain TEXT NOT NULL DEFAULT '',
  py_join TEXT NOT NULL DEFAULT '',
  abbr TEXT NOT NULL DEFAULT '',
  exp TEXT NOT NULL DEFAULT '',
  extra TEXT NOT NULL DEFAULT '{}',
  len INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (w, kind)
);
CREATE TABLE IF NOT EXISTS dict_meta (key TEXT PRIMARY KEY, value TEXT);
`

func (s *WordStore) ensure() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready {
		return nil
	}
	if s.err != nil {
		return s.err
	}
	start := time.Now()
	dsn := s.path + "?_busy_timeout=5000&_journal_mode=WAL&_synchronous=NORMAL"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		s.err = err
		return err
	}
	db.SetMaxOpenConns(1) // 单连接，避免 SQLITE_BUSY
	if err := db.Ping(); err != nil {
		db.Close()
		s.err = err
		return err
	}
	if _, err := db.Exec(wordSchema); err != nil {
		db.Close()
		s.err = err
		return err
	}
	var ver string
	_ = db.QueryRow(`SELECT value FROM dict_meta WHERE key='words_version'`).Scan(&ver)
	if ver != WordsDataVersion {
		// dict.db 是可重建的缓存：导入期间放宽同步（掉电最坏就是重建），导完再恢复并 checkpoint 收掉大 WAL
		db.Exec(`PRAGMA synchronous=OFF`)
		if err := seedWords(db); err != nil {
			db.Close()
			s.err = err
			return err
		}
		db.Exec(`PRAGMA synchronous=NORMAL`)
		db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	s.db = db
	s.ready = true
	s.seedMS = time.Since(start).Milliseconds()
	return nil
}

// insertJSONL 把 JSONL（每行 {w,py,ab,exp,x}）导入 dict_words
func insertJSONL(tx *sql.Tx, kind string, r io.Reader) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO dict_words(w,kind,py,py_plain,py_join,abbr,exp,extra,len) VALUES(?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var row struct {
			W   string          `json:"w"`
			PY  string          `json:"py"`
			AB  string          `json:"ab"`
			Exp string          `json:"exp"`
			X   json.RawMessage `json:"x"`
		}
		if err := json.Unmarshal(line, &row); err != nil {
			return err
		}
		plain := plainPhrase(row.PY)
		join := strings.ReplaceAll(plain, " ", "")
		ab := strings.ToLower(strings.TrimSpace(row.AB))
		extra := "{}"
		if len(row.X) > 0 {
			extra = string(row.X)
		}
		if _, err := stmt.Exec(row.W, kind, row.PY, plain, join, ab, row.Exp, extra, utf8.RuneCountInString(row.W)); err != nil {
			return err
		}
	}
	return sc.Err()
}

// seedWords 从内嵌数据重建 dict_words（一个事务，失败自动回滚）
func seedWords(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DROP TABLE IF EXISTS dict_words`); err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE TABLE dict_words (
		w TEXT NOT NULL,
		kind TEXT NOT NULL,
		py TEXT NOT NULL DEFAULT '',
		py_plain TEXT NOT NULL DEFAULT '',
		py_join TEXT NOT NULL DEFAULT '',
		abbr TEXT NOT NULL DEFAULT '',
		exp TEXT NOT NULL DEFAULT '',
		extra TEXT NOT NULL DEFAULT '{}',
		len INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (w, kind)
	)`); err != nil {
		return err
	}
	for _, item := range []struct {
		kind string
		gz   bool
		data []byte
	}{
		{"word", true, wordsGz},
		{"idiom", true, idiomsGz},
		{"term", false, termsJSONL},
	} {
		var r io.Reader
		var zr *gzip.Reader
		if item.gz {
			zr, err = gzip.NewReader(bytes.NewReader(item.data))
			if err != nil {
				return err
			}
			r = zr
		} else {
			r = bytes.NewReader(item.data)
		}
		ierr := insertJSONL(tx, item.kind, r)
		if zr != nil {
			zr.Close()
		}
		if ierr != nil {
			return ierr
		}
	}
	for _, idx := range []string{
		`CREATE INDEX IF NOT EXISTS idx_dict_words_kind ON dict_words(kind)`,
		`CREATE INDEX IF NOT EXISTS idx_dict_words_py ON dict_words(py_join)`,
		`CREATE INDEX IF NOT EXISTS idx_dict_words_abbr ON dict_words(abbr)`,
	} {
		if _, err := tx.Exec(idx); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO dict_meta(key,value) VALUES('words_version',?)`, WordsDataVersion); err != nil {
		return err
	}
	return tx.Commit()
}

// plainPhrase 把带声调的拼音串转成无声调小写（tài yáng → tai yang）
func plainPhrase(py string) string {
	py = strings.ReplaceAll(py, "'", "")
	py = strings.ReplaceAll(py, "’", "")
	fields := strings.Fields(py)
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		var b strings.Builder
		for _, r := range strings.ToLower(f) {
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

// Meta 词语/成语/术语概况
func (s *WordStore) Meta() map[string]any {
	err := s.ensure()
	m := map[string]any{
		"ready":        err == nil,
		"db":           s.path,
		"data_version": WordsDataVersion,
	}
	if err != nil {
		m["error"] = err.Error()
		return m
	}
	var words, idioms, terms int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM dict_words WHERE kind='word'`).Scan(&words)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM dict_words WHERE kind='idiom'`).Scan(&idioms)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM dict_words WHERE kind='term'`).Scan(&terms)
	if fi, e := os.Stat(s.path); e == nil {
		m["db_size"] = fi.Size()
	}
	m["words"] = words
	m["idioms"] = idioms
	m["terms"] = terms
	m["seed_ms"] = s.seedMS
	return m
}

// Lookup 精确查词语/成语/术语；术语优先（用于覆盖个别旧义不准的词条）
func (s *WordStore) Lookup(q string) (*WordEntry, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	if err := s.ensure(); err != nil {
		return nil, err
	}
	var e WordEntry
	var extra string
	err := s.db.QueryRow(
		`SELECT w,kind,py,abbr,exp,extra FROM dict_words WHERE w=?
		 ORDER BY CASE kind WHEN 'term' THEN 0 WHEN 'idiom' THEN 1 ELSE 2 END LIMIT 1`, q,
	).Scan(&e.W, &e.Kind, &e.PY, &e.Abbr, &e.Exp, &extra)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if extra != "" && extra != "{}" {
		e.Extra = json.RawMessage(extra)
	}
	return &e, nil
}

// Search 词语/成语/术语检索：汉字前缀（无结果再子串）、拼音/首字母（字母输入）
// kind 为空表示全都查。
func (s *WordStore) Search(q, kind string, limit int) (int, []WordItem, error) {
	if err := s.ensure(); err != nil {
		return 0, nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	q = strings.TrimSpace(q)
	if q == "" {
		return 0, nil, nil
	}
	base := "1=1"
	args := []any{}
	if kind == "word" || kind == "idiom" || kind == "term" {
		base += " AND kind=?"
		args = append(args, kind)
	}

	// 字母：拼音（taiyang / tai yang）或首字母（ty）
	ascii := true
	for _, r := range q {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == ' ' || r == '\'') {
			ascii = false
			break
		}
	}
	var where string
	var wargs []any
	if ascii {
		p := strings.ReplaceAll(plainPhrase(q), " ", "")
		ab := strings.ToLower(strings.ReplaceAll(q, " ", ""))
		where = base + " AND (py_join LIKE ? OR abbr LIKE ?)"
		wargs = append(append([]any{}, args...), p+"%", ab+"%")
	} else {
		where = base + " AND w LIKE ?"
		wargs = append(append([]any{}, args...), q+"%")
	}

	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM dict_words WHERE `+where, wargs...).Scan(&total); err != nil {
		return 0, nil, err
	}
	// 汉字前缀无结果 → 放宽为“包含”
	if total == 0 && !ascii {
		where = base + " AND w LIKE ?"
		wargs = append(append([]any{}, args...), "%"+q+"%")
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM dict_words WHERE `+where, wargs...).Scan(&total); err != nil {
			return 0, nil, err
		}
	}
	if total == 0 {
		return 0, nil, nil
	}
	rows, err := s.db.Query(
		`SELECT w,py,kind,substr(exp,1,120) FROM dict_words WHERE `+where+` ORDER BY len ASC, w ASC LIMIT ?`,
		append(wargs, limit)...,
	)
	if err != nil {
		return total, nil, err
	}
	defer rows.Close()
	items := make([]WordItem, 0, 32)
	for rows.Next() {
		var it WordItem
		if err := rows.Scan(&it.W, &it.PY, &it.Kind, &it.Brief); err != nil {
			return total, items, err
		}
		items = append(items, it)
	}
	return total, items, rows.Err()
}

// Close 关闭数据库（进程退出时可不调用）
func (s *WordStore) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		s.db.Close()
		s.db = nil
		s.ready = false
	}
}

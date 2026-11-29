# 中华字典（汉字 / 词语 / 成语）内嵌数据

数据来源：[mapull/chinese-dictionary](https://github.com/mapull/chinese-dictionary)
（MIT，Copyright (c) 2021 码谱），上游整理自公开汉语辞书资料；二次分发请保留本说明、出处与
`LICENSE-mapull.txt`。

| 文件 | 条目 | gzip | 内容 |
|---|---|---|---|
| `char.jsonl.gz` | 21,056 字 | 3.5 MB | 拼音/笔画/部首/结构/频率/繁体/异体/详细释义（古籍引证、例词） |
| `words.jsonl.gz` | 254,157 条 | 10.2 MB | 2~8 字词语；首字为汉字、有释义，已去掉与成语重复的条目 |
| `idioms.jsonl.gz` | 49,639 条 | 7.5 MB | 成语/惯用语；含出处、引用、例句、用法、近反义、故事、易错写法 |
| `terms.jsonl` | 76 条 | 9 KB | **族谱术语补充**（字辈/派语/房支/谱序/承继/祀产/科举官职等），本地整理，非上游数据 |

字段：

- 汉字（`char.jsonl.gz`）：`c` 汉字、`py` 拼音数组、`st` 笔画、`rd` 部首、`fq` 频率(0 最常用…5 生僻)、
  `s` 结构代码、`tr` 繁体、`vr` 异体、`b` 首条释义摘要、`d` 全部读音与详细释义
- 词语/成语（`words.jsonl.gz` / `idioms.jsonl.gz`）：`w` 词、`py` 拼音、`ab` 首字母、`exp` 释义、
  `x` 其余字段（出处 `source`、引用 `quote`、例句 `example`、用法 `usage`、近义 `similar`、
  反义 `opposite`、故事 `story`、结构 `structure`、辨析 `notice`、易错 `spelling`，按需出现）

运行时行为：

- 汉字数据 `//go:embed` 内嵌，首次查询懒加载进内存（约 25 MB），不写磁盘、不联网。
- 词语/成语/族谱术语数据同样内嵌，但条目多（30 万），首次使用时导入数据目录下的 `dict.db`
  （SQLite，约 74 MB，首次约 3 秒）。`dict.db` 是可重建缓存：删掉后下次查询会自动重建，
  备份数据目录时可以排除它。
- `terms.jsonl` 是本地补充的家族谱牒术语表（不是上游 MIT 数据），用于补齐「字辈」「字辈派语」
  「房支」「谱序」「堂号」等上游词典没有或释义偏离族谱语境的词条；可按家族需要继续增删，
  改完把 `words.go` 的 `WordsDataVersion` 加个小版本即可重建 dict.db。
- 版本日期：2026-11-29.2（与 `internal/dict/dict.go` 的 `DataVersion`、`words.go` 的
  `WordsDataVersion` 对应）。

重新生成：

```bash
python3 tools/build-dict-data.py                 # 自动下载上游 4 个 JSON（默认 ./.dict-src）
python3 tools/build-dict-data.py --src-dir DIR   # 用本地已下好的文件
```

脚本会合并、裁剪、压紧后写入本目录；修改筛选规则（例如词语收得更全/更少）后重新跑脚本即可。

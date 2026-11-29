#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
生成中华字典（汉字字典）内嵌数据：internal/dict/data/char.jsonl.gz

数据来源：https://github.com/mapull/chinese-dictionary （MIT）
  - character/char_base.json    汉字基础信息（拼音/笔画/部首/结构/繁体/异体）
  - character/char_detail.json  汉字详细释义（读音、释义、古籍引证、例词）

用法：
  # 1) 直接下载（默认走 ghfast.top 镜像，可换 --base）
  python3 tools/build-dict-data.py

  # 2) 用本地已下好的两个文件（离线/内网）
  python3 tools/build-dict-data.py --src-dir /path/to/files

产物格式：每行一个 JSON（JSONL），字段：
  c 汉字 / py 拼音数组 / st 笔画 / rd 部首 / fq 使用频率 0..5 / s 结构代码
  tr 繁体（可选）/ vr 异体（可选）/ b 首条释义摘要 / d 全部读音+详细释义
"""
import argparse
import gzip
import json
import os
import sys
import urllib.request

MIRRORS = [
    "https://ghfast.top/https://raw.githubusercontent.com/mapull/chinese-dictionary/main",
    "https://raw.githubusercontent.com/mapull/chinese-dictionary/main",
]
FILES = [
    "character/char_base.json",
    "character/char_detail.json",
    "word/word.json",
    "idiom/idiom.json",
]
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DATA = os.path.join(ROOT, "internal", "dict", "data")
OUT = os.path.join(DATA, "char.jsonl.gz")


def fetch(url, dst):
    print(f"  下载 {url}")
    req = urllib.request.Request(url, headers={"User-Agent": "knowledge-dict-build"})
    with urllib.request.urlopen(req, timeout=120) as r, open(dst, "wb") as f:
        while True:
            buf = r.read(1 << 20)
            if not buf:
                break
            f.write(buf)
    print(f"  -> {dst} {os.path.getsize(dst)} B")


def ensure_files(src_dir, base):
    os.makedirs(src_dir, exist_ok=True)
    paths = {}
    for rel in FILES:
        name = os.path.basename(rel)
        dst = os.path.join(src_dir, name)
        if os.path.exists(dst) and os.path.getsize(dst) > 0:
            paths[name] = dst
            continue
        last = None
        for m in ([base] if base else []) + MIRRORS:
            try:
                fetch(m.rstrip("/") + "/" + rel, dst)
                last = None
                break
            except Exception as e:  # 换镜像重试
                last = e
                print(f"  失败：{e}")
        if last:
            raise SystemExit(f"无法下载 {rel}: {last}")
        paths[name] = dst
    return paths


def read_jsonl(path):
    """上游文件是 JSONL（每行一个对象，行尾可能带逗号）。"""
    with open(path, encoding="utf-8") as f:
        for line in f:
            line = line.strip().rstrip(",")
            if line:
                yield json.loads(line)


def brief(prons):
    for pr in prons:
        for ex in pr.get("explanations") or []:
            text = (ex.get("content") or "").strip().replace("\n", " ")
            if text:
                return text[:160]
    return ""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--src-dir", default=os.path.join(ROOT, ".dict-src"),
                    help="已下载 char_base.json / char_detail.json 的目录（默认 ./.dict-src）")
    ap.add_argument("--base", default="", help="自定义下载前缀（含 character 的上级目录）")
    ap.add_argument("--out", default=OUT)
    args = ap.parse_args()

    paths = ensure_files(args.src_dir, args.base)
    base = {x["char"]: x for x in read_jsonl(paths["char_base.json"])}
    detail = {x["char"]: x["pronunciations"] for x in read_jsonl(paths["char_detail.json"])}
    print(f"字库 {len(base)} 字，释义 {len(detail)} 字")

    rows = []
    for ch, b in base.items():
        prons = detail.get(ch) or []
        if not prons:  # 少数生僻字只有基础信息
            prons = [{"pinyin": p, "explanations": []} for p in (b.get("pinyin") or [])]
        row = {
            "c": ch,
            "py": b.get("pinyin") or [],
            "st": b.get("strokes") or 0,
            "rd": b.get("radicals") or "",
            "fq": b.get("frequency") if b.get("frequency") is not None else 5,
            "s": b.get("structure") or "",
        }
        if b.get("traditional"):
            row["tr"] = b["traditional"]
        if b.get("variant"):
            row["vr"] = b["variant"]
        row["b"] = brief(prons)
        row["d"] = prons
        rows.append(row)

    # 常用字排前面，便于浏览
    rows.sort(key=lambda r: (r["fq"], r["st"], r["c"]))
    raw = ("\n".join(json.dumps(r, ensure_ascii=False, separators=(",", ":")) for r in rows)).encode("utf-8")
    gz = gzip.compress(raw, 9)
    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    with open(args.out, "wb") as f:
        f.write(gz)
    print(f"写入 {args.out}")
    print(f"  {len(rows)} 字；明文 {len(raw)/1048576:.2f} MB；gzip {len(gz)/1048576:.2f} MB")

    # ---- 词语 / 成语 ----
    def is_han(ch):
        o = ord(ch)
        return 0x3400 <= o <= 0x9FFF or 0x20000 <= o <= 0x2FFFF

    words = json.load(open(paths["word.json"], encoding="utf-8"))
    idioms = json.load(open(paths["idiom.json"], encoding="utf-8"))
    idiom_set = {x["word"] for x in idioms}

    def norm(o):
        return {
            "w": o["word"],
            "py": o.get("pinyin") or "",
            "ab": o.get("abbr") or "",
            "exp": (o.get("explanation") or "").strip(),
            "x": {k: v for k, v in o.items() if k not in ("word", "pinyin", "abbr", "explanation")},
        }

    # 词语：2~8 字、首字为汉字、有释义，且不与成语重复（避免同一词两条）
    sel = [
        norm(w) for w in words
        if 2 <= len(w["word"]) <= 8 and is_han(w["word"][0])
        and (w.get("explanation") or "").strip() and w["word"] not in idiom_set
    ]
    idm = [norm(w) for w in idioms if (w.get("explanation") or "").strip() or len(w["word"]) >= 3]
    for name, items in (("words", sel), ("idioms", idm)):
        raw2 = ("\n".join(json.dumps(x, ensure_ascii=False, separators=(",", ":")) for x in items)).encode("utf-8")
        gz2 = gzip.compress(raw2, 9)
        out2 = os.path.join(DATA, name + ".jsonl.gz")
        with open(out2, "wb") as f:
            f.write(gz2)
        print(f"写入 {out2}")
        print(f"  {len(items)} 条；明文 {len(raw2)/1048576:.2f} MB；gzip {len(gz2)/1048576:.2f} MB")


if __name__ == "__main__":
    main()

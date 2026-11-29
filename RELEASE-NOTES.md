# v1.2.1 发布说明（2026-11-29）

## 新增

- **内置「中华字典」（离线）**：21,056 个汉字（拼音/部首/笔画/结构/繁体异体/详细释义与古籍引证）、
  25.4 万词语、4.96 万成语、76 条族谱术语（字辈、派语、房支、谱序、堂号等）；
  字典页分「汉字 / 词语 / 成语 / 族谱」四个页签，支持拼音、首字母、部首、笔画检索。
- **正文选中字/词 → 「词典 / 搜索」**：词典查释义；搜索在当前知识库内按账号权限检索选中词，结果可直接点开。

## 改进

- 赞助作者弹窗改为登录后按账号只弹一次（换浏览器/设备不重复），未登录不显示。
- 选中词结果面板：滚轮、拖动/点击滚动条不再误关闭（只有点空白、Esc 或 ✕ 才关闭）。
- 更新页补齐 1.1.0 / 1.1.1 / 1.2.0 正式版日志。

## 数据说明

- 字典数据编译时内嵌，查询不联网；词语/成语/术语首次使用会在数据目录生成 `dict.db`
  （约 75MB，可删除重建，整目录备份时可排除）；汉字数据走内存（首次约 25MB），不落盘。
- 字典数据来自 [mapull/chinese-dictionary](https://github.com/mapull/chinese-dictionary)（MIT，
  Copyright (c) 2021 码谱），许可与出处见 `internal/dict/data/LICENSE-mapull.txt`、`README.md`；
  族谱术语为本地补充。

## 已知限制

- SQLite/FTS5 需要 CGO；容器构建用 musl 静态链接。
- 业余维护，不保证 SLA。

## 资产

- fnOS：`knowledge-v1.2.1-fnos.fpk`（x86_64）、`knowledge-v1.2.1-arm64-fnos.fpk`（aarch64）
- Linux：`knowledge-v1.2.1-linux-amd64.tar.gz` / `.zip`、`knowledge-v1.2.1-linux-arm64.tar.gz` / `.zip`
- Windows：`knowledge-v1.2.1-Windows.zip`

# 20261207

Repository initialized for 20261207.

## semsearch — 代码语义搜索服务（Go 1.24，仅标准库）

返回可引用的文件片段（仓库、路径、行号、原文），不生成幻觉解释。

### 运行

```sh
go run . -addr :8080 -data data -mock   # -mock 加载本地跨语言样例
go test ./...
```

### API

- `GET /search?q=...&lang=go|python|js` — 按符号、版本、相似度排序的命中；
  每次查询持久化快照到 `data/snapshots/` 并写回执到 `data/receipts/`。
- `POST /files/index` `{repo,path,content}` — 索引/更新文件；内容变化时旧片段
  下线，失效记录写入 `data/stale/`。
- `POST /files/rename` `{repo,oldPath,newPath}` — 重命名保持符号标识
  （`symbolId = lang:name`，与路径无关），片段保持在线。
- `POST /submissions` `{query}` — 打开分步处理入口并执行第 1 步（搜索）。
- `POST /submissions/{id}/advance` — 依次执行第 2 步（跳转定义）、
  第 3 步（调用方）；状态持久化到 `data/submissions/`。
- `GET /submissions/{id}` — 查询处理状态、命中、定义、调用方与运行编号。

### 设计要点

- 片段即引用：`Snippet` 携带 `repo/path/startLine/endLine/content/digest`。
- 排序：符号精确/大小写不敏感命中加权 + 词项余弦相似度 + 版本新鲜度。
- 跨语言：Go/Python/JS 统一符号抽取；命中保留符号、仓库来源、调用方、
  处理状态与运行编号（`runId`）。

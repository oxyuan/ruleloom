# RuleLoom

基于本地规则引擎 [ruleforge](https://github.com/oxyuan/ruleforge) 的规则编排应用。后端提供规则元数据、校验预览、规则增删改查与数据匹配接口，使用 SQLite 持久化；前端通过元数据渲染规则构建器，支持组合条件、符号、右值、逻辑连接符、分组与括号，并展示匹配结果与逐层求值过程。

## 界面展示

### 规则库

主导航包含“规则库”“匹配记录”与“规则配置”，新建规则入口位于规则库页面右上角。列表单列展示已保存规则的名称、作用域、可读表达式、条件数量与更新时间，支持搜索、新建、编辑与删除。

![规则库](docs/screenshots/rules.png)

### 规则编辑与实时预览

按分组结构编辑条件，新建时可选择作用域，编辑时作用域只读；实时展示表达式与引擎描述，并显示校验状态。

![规则编辑](docs/screenshots/editor.png)

### 新建匹配

通过自定义下拉选择规则，按所选规则作用域的数据字段填写枚举、整数与日期。

![新建匹配](docs/screenshots/match-create.png)

### 匹配详情

展示匹配结果、规则作用域、输入数据与结构化求值过程，枚举值在求值步骤中同时展示名称与编码。

![匹配详情](docs/screenshots/match-detail.png)

### 规则配置

通过页面编辑规则集 JSON 并保存到数据库，保存后立即更新元数据、规则校验与匹配字段。

![规则配置](docs/screenshots/config.png)

## 快速开始

环境要求：Go 1.27+、Node.js 20+、pnpm。

```bash
cd web
pnpm install
pnpm build
cd ..
go run ./cmd/server
```

浏览器访问 `http://127.0.0.1:8080`。服务以 `web/dist` 作为静态资源目录，非 `/api` 路径回退到 `index.html`。

前端开发模式：

```bash
go run ./cmd/server
```

```bash
cd web
pnpm dev
```

Vite 开发服务器监听 `http://127.0.0.1:5173`，并将 `/api` 代理到 `http://127.0.0.1:8080`。

本地同时修改 `ruleforge` 源码时，在项目根目录执行 `go work init . ../ruleforge`。生成的 `go.work` 与 `go.work.sum` 仅用于本地开发，已加入 `.gitignore`。

启动参数与环境变量：

| 参数 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `-addr` | `RULELOOM_ADDR` | `127.0.0.1:8080` | HTTP 监听地址 |
| `-db` | `RULELOOM_DB` | `data/ruleloom.db` | SQLite 数据库文件 |
| `-web` | `RULELOOM_WEB` | `web/dist` | 前端构建产物目录 |
| `-config` | `RULELOOM_CONFIG` | 空 | 数据库无规则配置时导入的初始规则集文件；省略时使用内置初始配置 |

## 规则集配置

规则集配置存储于数据库 `settings` 表（`key = 'ruleset'`），运行时元数据、规则校验、预览与匹配全部从数据库解析读取。首次启动且数据库尚无配置时，服务默认导入内置初始配置（包含 `order` 与 `invoice` 两个作用域），也可通过 `-config` 指定初始规则集文件；之后修改初始配置来源不会影响运行中的配置，需通过“规则配置”页面或 `PUT /api/config` 更新。

配置内容为作用域数组，每个元素包含 `scope` 与 `conditions`。默认配置包含 `order` 与 `invoice` 两个作用域：

`order`：

| 条件码 | 名称 | 控件 | 操作符 | 右值 |
| --- | --- | --- | --- | --- |
| 1 | 标签 | select | `=`、`≠`、`in`、`not in` | 常规、加急、夜间、归档 |
| 2 | 优先级 | select | `=`、`≠`、`in`、`not in` | 低、中、高、紧急 |
| 3 | 状态 | select | `=`、`≠`、`in`、`not in` | 待处理、已完成、已取消 |
| 11 | 评分 | input | `=`、`>`、`≥`、`<`、`≤` | 整数，单位“分” |
| 12 | 发生时间 | datepicker | `>`、`≥`、`<`、`≤` | 日期，单位“年月日” |

`invoice`：

| 条件码 | 名称 | 控件 | 操作符 | 右值 |
| --- | --- | --- | --- | --- |
| 1 | 单据类型 | select | `=`、`≠`、`in`、`not in` | 普通、专用 |
| 2 | 金额 | input | `=`、`>`、`≥`、`<`、`≤` | 整数，单位“元” |
| 3 | 开票日期 | datepicker | `>`、`≥`、`<`、`≤` | 日期，单位“年月日” |

`scope` 为作用域名称，数组内不可重复；`conditions` 为条件列表。每个条件包含必填字段 `code`（`[0, 128)` 内唯一）、`label`、`component`（`select`、`input`、`datepicker`）、`operators`，以及可选字段 `options`（`select` 必填）、`unit`（`input`/`datepicker` 可用）、`contextKey`（默认 `condition_<code>`）。条件码在每个作用域内独立编号，不同作用域可复用相同条件码；每个作用域拥有独立的运行时与匹配数据字段。

配置采用严格 JSON 解析，未知字段与非法配置在初始导入、启动加载或保存配置时返回错误，非法配置不会覆盖数据库中的现有配置。

## 页面与交互

- 规则列表页 `/`：展示规则的可读表达式、作用域、条件数量与更新时间，支持按名称、作用域或内容搜索、编辑与删除；新建规则仅通过页面右上角的“新建规则”入口进入，搜索条件跨编辑页保留，加载失败可重试。
- 规则编辑页 `/new`、`/rules/{id}/edit`：新建时可选择作用域，切换作用域会重置规则结构并加载对应条件；编辑时作用域只读。按分组结构编辑条件，分组自动转换为括号 Token；实时预览展示表达式与引擎描述，整数值在本地即时校验，服务端校验失败时高亮出错位置。
- 匹配记录页 `/matches`：按编号倒序展示已执行的匹配记录，包含命中状态、规则名称、作用域、匹配数据摘要与执行时间，支持按规则名称、作用域、描述、数据与过程文本搜索。
- 新建匹配页 `/matches/new`：通过自定义下拉选择已保存规则，按所选规则作用域的数据字段填写枚举多选、整数与日期，提交后执行匹配并跳转到详情。
- 匹配详情页 `/matches/{id}`：展示匹配结果、规则作用域、规则描述、输入数据与结构化求值过程，枚举值在求值步骤中按“名称(编码)”展示，记录命中或未命中及引擎错误。
- 规则配置页 `/config`：从数据库读取当前规则集 JSON，支持编辑、重置与保存；保存成功后立即刷新元数据与规则列表，非法配置显示服务端校验错误。
- 未保存修改在页面导航、浏览器前进后退、刷新与关闭时都会提示。
- 编辑已有规则时携带修订号更新，其他编辑者已修改同一规则时返回 `409` 并提示刷新。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/meta` | 返回各作用域的条件配置链与匹配数据字段 |
| `GET` | `/api/config` | 读取数据库中的规则集配置 JSON 数组 |
| `PUT` | `/api/config` | 校验并保存规则集配置，成功后立即生效 |
| `POST` | `/api/preview` | 按作用域校验规则并返回中文描述 |
| `GET` | `/api/rules` | 按创建编号倒序返回规则列表 |
| `POST` | `/api/rules` | 按作用域校验并保存规则，返回 `201` |
| `GET` | `/api/rules/{id}` | 读取单条规则 |
| `PUT` | `/api/rules/{id}` | 校验并更新规则，作用域不可修改 |
| `DELETE` | `/api/rules/{id}` | 删除规则，返回 `204` |
| `GET` | `/api/matches` | 按编号倒序返回匹配记录列表 |
| `POST` | `/api/matches` | 对指定规则执行数据匹配并保存日志，返回 `201` |
| `GET` | `/api/matches/{id}` | 读取单条匹配记录 |

规则写入请求体：

```json
{
  "name": "加急订单处理",
  "scope": "order",
  "revision": 1,
  "tokens": [
    { "kind": "condition", "value": "1" },
    { "kind": "operator", "value": "13" },
    { "kind": "value", "value": "2,8" },
    { "kind": "operator", "value": "1" },
    { "kind": "operator", "value": "3" },
    { "kind": "condition", "value": "3" },
    { "kind": "operator", "value": "11" },
    { "kind": "value", "value": "2" },
    { "kind": "operator", "value": "4" }
  ]
}
```

规则响应字段：`id`、`name`、`scope`、`version`（文档 schema 版本）、`revision`（修订号，每次更新递增）、`tokens`、`description`、`createdAt`、`updatedAt`。创建规则必须提供已配置的 `scope`；更新规则时携带与原规则不同的 `scope` 返回 `400`。`PUT` 携带 `revision` 时执行乐观并发校验，修订号过期返回 `409`；省略时按无条件更新处理。

预览请求体包含 `scope` 与 `tokens`；缺少或未知作用域返回 `400`。

校验失败返回 `400`：

```json
{
  "error": "条件“标签”不支持 大于",
  "tokenIndex": 1
}
```

`tokenIndex` 仅在错误定位到具体 Token 时出现，从 0 开始；前端据此高亮对应规则项。

`GET /api/meta` 返回 `scopes` 数组，每项对应一个作用域，包含 `value`、`configList`、`connectors` 与 `dataFields`。`connectors` 提供连接符与括号选项，`configList` 为条件列表，每项包含 `value`、`label` 与 `chain`；`chain[0]` 为操作符选项，`chain[1]` 为右值控件类型、枚举选项与单位描述。`dataFields` 为该作用域的匹配数据字段，每项包含 `key`（条件的 `contextKey`）、`label`、`component`、`unit` 与 `options`。

`GET /api/config` 返回数据库中的规则集 JSON 数组。`PUT /api/config` 直接接收规则集 JSON 数组，经严格解析与构建校验后写入数据库并替换运行配置；语法错误或非法配置返回 `400`，请求体超过 1 MiB 返回 `413`。

匹配请求体：

```json
{
  "ruleId": 1,
  "data": {
    "tags": [2],
    "scores": [85],
    "occurredAt": "2026-06-01"
  }
}
```

`data` 的键必须为规则所属作用域中的数据字段，未知字段返回 `400`。`select` 与 `input` 字段接受整数或整数数组，`select` 值必须属于选项范围；`datepicker` 字段接受日期字符串或日期字符串数组。空字段或缺省字段按实际值为空参与匹配。

匹配响应字段：`id`、`ruleId`、`scope`、`ruleName`、`ruleRevision`、`ruleDescription`、`data`、`matched`、`trace`（文本过程）、`traceEntries`（结构化过程节点树）、`error`（规则校验或引擎错误，省略表示无错误）、`createdAt`。`traceEntries` 节点包含 `kind`（`group`、`condition`、`note`）、`message`、`passed` 与 `children`。

## 数据存储

SQLite 表结构：

```sql
CREATE TABLE IF NOT EXISTS rules (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    document TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
```

```sql
CREATE TABLE IF NOT EXISTS match_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    rule_id INTEGER NOT NULL,
    scope TEXT NOT NULL DEFAULT '',
    rule_name TEXT NOT NULL,
    rule_revision INTEGER NOT NULL,
    rule_description TEXT NOT NULL,
    data TEXT NOT NULL,
    matched INTEGER NOT NULL,
    trace TEXT NOT NULL,
    trace_entries TEXT NOT NULL,
    error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
```

```sql
CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
```

`settings` 表以 `ruleset` 为键保存规则集配置 JSON 文本，`updated_at` 记录最近保存时间。`document` 保存 `rule.Document` 的 JSON 文本，包含 `version`、`scope` 与 `tokens`。`match_logs` 保存每次匹配的规则快照（编号、作用域、名称、修订号、描述）、输入数据 JSON、命中标记、文本过程、结构化过程节点树与引擎错误，规则删除后记录仍可查询。旧数据库启动时自动补充规则 `revision` 列、创建 `match_logs` 表并补充其 `scope` 列，同时创建 `settings` 表。时间字段使用 UTC 的 RFC 3339 格式，前端按本地时区展示。数据库驱动为纯 Go 的 `modernc.org/sqlite`，无需 CGO。

## 测试与构建

```bash
go test ./...
cd web && pnpm build
```

后端集成测试使用真实 `ruleforge` Runtime、真实 SQLite 文件与 `httptest` 服务，覆盖配置加载与数据库保存、元数据、预览校验、规则增删改查、数据匹配与日志持久化、并发冲突、错误场景、静态资源回退与持久化。GitHub Actions 在 `main` 推送与 Pull Request 时执行后端测试、前端构建，并使用 `github.com/oxyuan/ruleforge@main` 运行兼容性检查。

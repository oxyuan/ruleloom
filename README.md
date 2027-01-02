# RuleLoom

基于本地规则引擎 [ruleforge](https://github.com/oxyuan/ruleforge) 的规则编排应用。后端提供规则元数据、校验预览、数据匹配与规则增删改查接口，使用 SQLite 持久化并保存规则版本快照；前端通过元数据渲染规则构建器，支持组合条件、符号、右值、逻辑连接符、分组与括号，并展示匹配结果与逐层求值过程。每次规则新增或编辑生成新版本，匹配记录绑定对应版本，规则变更后历史匹配仍可追溯原版本。

## 界面展示

### 规则库

主导航包含“规则库”“匹配记录”与“元数据”，新建规则入口位于规则库页面右上角。列表仅展示每条规则的最新版本，单列展示已保存规则的名称、作用域、版本、可读表达式、条件数量与更新时间，支持搜索、新建、编辑与删除。

![规则库](docs/screenshots/rules.png)

### 规则编辑与实时预览

按分组结构编辑条件，新建时可选择作用域，编辑时作用域只读并显示当前版本；实时展示表达式与引擎描述，并显示校验状态。编辑页可打开版本记录查看历史版本快照。

![规则编辑](docs/screenshots/editor.png)

### 新建匹配

通过自定义下拉选择规则最新版本，按所选规则作用域的数据字段填写枚举、整数与日期。

![新建匹配](docs/screenshots/match-create.png)

### 匹配详情

展示匹配结果、规则作用域、匹配时使用的规则版本、输入数据与结构化求值过程，枚举值在求值步骤中同时展示名称与编码；可打开该版本的规则快照，规则后续编辑不影响历史记录展示。

![匹配详情](docs/screenshots/match-detail.png)

### 规则版本记录

匹配详情与规则编辑页可打开版本记录，按版本查看名称、作用域、可读表达式与创建时间；历史版本标注与当前最新版本一并展示。

![规则版本记录](docs/screenshots/versions.png)

### 规则元数据

规则集配置从数据库读取，页面以字段表单编辑作用域与条件定义。每个作用域与条件可单独添加、删除与排序，条件内逐字段配置条件码、名称、控件、操作符、选项、单位与数据字段；控件决定可选操作符，操作符直接展示中文名称与符号。保存后立即更新元数据、规则校验与匹配字段。数据库尚无配置时展示空白表单，填写保存后启用。

![规则元数据](docs/screenshots/config.png)

![未配置规则集](docs/screenshots/config-empty.png)

## 快速开始

环境要求：Go 1.27+、Node.js 20+、pnpm。

```bash
cd web
pnpm install
pnpm build
cd ..
go run ./cmd/server
```

浏览器访问 `http://127.0.0.1:8080`。服务以 `web/dist` 作为静态资源目录，非 `/api` 路径回退到 `index.html`。数据库中没有规则配置时，服务以未配置状态启动；打开“元数据”页面填写作用域与条件并保存。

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

## 规则集配置

规则集配置存储于数据库 `settings` 表（`key = 'ruleset'`），服务启动与运行时元数据、规则校验、预览与匹配全部从数据库解析读取，代码中不内置初始规则集。数据库尚无配置时服务以未配置状态启动（`/api/meta` 返回空作用域，`/api/config` 返回 `404`），在“元数据”页面逐字段填写作用域与条件并保存后写入数据库并立即启用。后续修改通过“元数据”页面或 `PUT /api/config` 完成。

配置内容为作用域数组，每个元素包含 `scope` 与 `conditions`。示例配置包含 `order` 与 `invoice` 两个作用域：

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

`scope` 为作用域名称，数组内不可重复；`conditions` 为条件列表。每个条件包含必填字段 `code`（`[0, 128)` 内唯一）、`label`、`component`（`select`、`input`、`datepicker`）、`operators`，以及可选字段 `options`（`select` 必填）、`unit`（`input`/`datepicker` 可用）、`contextKey`（默认 `condition_<code>`）、`aggregate`（`min`、`max`、`sum`、`count`，可用范围随控件能力）与 `sources`（数据源名称列表）。条件码在每个作用域内独立编号，不同作用域可复用相同条件码；每个作用域拥有独立的运行时与匹配数据字段。`aggregate` 为 `min` 或 `max` 时，条件匹配前先对归一化后的实际值取最小值或最大值再比较；规则描述与追踪过程会标注聚合名称。

配置采用严格 JSON 解析，未知字段与非法配置在启动加载或保存配置时返回错误，非法配置不会覆盖数据库中的现有配置。字段级校验与控件/操作符能力定义来自 ruleforge 的 `config.Validate` 与 `meta.ConfigSchema`，RuleLoom 仅负责序列化与存储。

## 页面与交互

- 规则列表页 `/`：仅展示每条规则的最新版本，包含可读表达式、作用域、版本号、条件数量与更新时间，支持按名称、作用域或内容搜索、编辑与删除；新建规则仅通过页面右上角的“新建规则”入口进入，搜索条件跨编辑页保留，加载失败可重试。
- 规则编辑页 `/new`、`/rules/{id}/edit`：新建时可选择作用域，切换作用域会重置规则结构并加载对应条件；编辑时作用域只读并展示当前版本号，可打开“版本记录”查看各版本快照。规则结构由服务端返回的 `expression` 渲染，支持聚合条件的名称标注；分组自动转换为括号 Token；实时预览展示表达式与引擎描述，整数值在本地即时校验，服务端校验失败时按 `location` 高亮对应规则项字段。
- 匹配记录页 `/matches`：按编号倒序展示已执行的匹配记录，包含命中状态、规则名称、规则版本、作用域、匹配数据摘要与执行时间，支持按规则名称、作用域、描述、数据与过程文本搜索。
- 新建匹配页 `/matches/new`：通过自定义下拉选择已保存规则的最新版本，按所选规则作用域的数据字段填写枚举多选、整数与日期，提交后执行匹配并跳转到详情。
- 匹配详情页 `/matches/{id}`：展示匹配结果、规则作用域、匹配时的规则版本、规则描述、输入数据与结构化求值过程，枚举值在求值步骤中按“名称(编码)”展示，记录命中或未命中及引擎错误；可打开规则版本记录查看原版本快照。
- 规则元数据页 `/meta`：以表单编辑作用域与条件定义，支持作用域与条件的添加、删除与排序；条件内逐字段配置条件码、名称、控件、聚合方式、操作符、选项、单位、数据字段与数据源。控件能力、可用操作符、默认操作符、聚合方式、数据源支持与条件码上限来自 `/api/meta`，保存前在前端校验必填项与重复项；数据库未配置时展示空白表单；保存成功后立即刷新元数据与规则列表，服务端返回的字段级校验问题在对应字段展示。
- 未保存修改在页面导航、浏览器前进后退、刷新与关闭时都会提示。
- 编辑已有规则时携带当前版本号更新，其他编辑者已修改同一规则时返回 `409` 并提示刷新；每次成功编辑生成新版本，历史版本保持只读。

## 规则版本与匹配追溯

- 新增规则创建版本 1；每次编辑保存生成下一个版本，版本号在同一规则内从 1 递增且不复用。
- 每个版本保存当时的规则名称、作用域、Tokens 文档、可读表达式与创建时间；规则变更不会覆盖历史版本记录。
- 规则列表、`GET /api/rules` 与匹配选择仅返回当前最新版本；历史版本通过版本列表与指定版本接口读取。
- 每次匹配读取规则当前版本快照并记录 `ruleVersion`，命中结果按该版本判定；后续编辑产生新版本不会改变已有匹配记录关联的版本、名称与描述。
- 删除规则采用归档方式，规则从列表与匹配选择中移除，历史版本与匹配记录仍可追溯。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/meta` | 返回各作用域的条件配置链与匹配数据字段 |
| `GET` | `/api/config` | 读取数据库中的规则集配置 JSON 数组 |
| `PUT` | `/api/config` | 校验并保存规则集配置，成功后立即生效 |
| `POST` | `/api/preview` | 按作用域校验规则并返回中文描述 |
| `GET` | `/api/rules` | 按创建编号倒序返回各规则最新版本 |
| `POST` | `/api/rules` | 按作用域校验并保存规则初始版本，返回 `201` |
| `GET` | `/api/rules/{id}` | 读取规则最新版本 |
| `GET` | `/api/rules/{id}/versions` | 按版本倒序返回规则的版本列表 |
| `GET` | `/api/rules/{id}/versions/{version}` | 读取指定版本快照 |
| `PUT` | `/api/rules/{id}` | 校验并保存为新版本，作用域不可修改 |
| `DELETE` | `/api/rules/{id}` | 归档规则，返回 `204` |
| `GET` | `/api/matches` | 按编号倒序返回匹配记录列表 |
| `POST` | `/api/matches` | 对指定规则执行数据匹配并保存日志，返回 `201` |
| `GET` | `/api/matches/{id}` | 读取单条匹配记录 |

规则写入请求体：

```json
{
  "name": "加急订单处理",
  "scope": "order",
  "version": 1,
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

规则响应字段：`id`、`name`、`scope`、`version`（规则版本号，新建为 1，每次编辑递增）、`tokens`、`expression`（保留嵌套分组与连接符的表达式结构）、`description`、`createdAt`、`updatedAt`。创建规则必须提供已配置的 `scope`；更新规则时携带与原规则不同的 `scope` 返回 `400`。`PUT` 携带 `version` 时执行乐观并发校验，版本过期返回 `409`；省略时按无条件更新处理。

版本响应字段：`ruleId`、`version`、`currentVersion`（规则当前最新版本号）、`name`、`scope`、`tokens`、`expression`、`description`、`createdAt`。`GET /api/rules/{id}/versions` 返回版本数组（按版本倒序），`GET /api/rules/{id}/versions/{version}` 返回单个版本快照；规则归档后版本接口仍可读取。版本快照使用保存时的可读表达式，历史配置变更不会改变已保存版本的描述。

预览请求体包含 `scope` 与 `tokens`；缺少或未知作用域返回 `400`。

校验失败返回 `400`：

```json
{
  "error": "条件“标签”不支持 大于",
  "tokenIndex": 1,
  "location": { "path": [0], "field": "operator" }
}
```

`tokenIndex` 仅在错误定位到具体 Token 时出现，从 0 开始；`location` 由引擎表达式结构定位，`path` 为从根到表达式项的索引路径，`field` 为 `condition`、`operator` 或 `value`，前端据此高亮对应规则项字段。

`GET /api/meta` 返回 `scopes`、`components` 与 `codeLimit`。`scopes` 每项对应一个作用域，包含 `value`、`configList`、`connectors` 与 `dataFields`；`connectors` 提供连接符与括号选项，`configList` 为条件列表，每项包含 `value`、`label`、`contextKey`、`aggregate`、`aggregateLabel` 与 `chain`；`chain[0]` 为操作符选项，`chain[1]` 为右值控件类型、枚举选项与单位描述；`dataFields` 为该作用域的匹配数据字段，每项包含 `key`（条件的 `contextKey`）、`label`、`component`、`unit` 与 `options`。`components` 为元数据页面可选的控件定义，每项包含 `value`、`label`、`operators`、`defaultOperators`、`aggregates`、`requiresOptions`、`supportsUnit` 与 `supportsSources`；`operators` 每项包含编码 `value`、配置符号 `symbol`、中文名称 `label` 与多值语义 `multipleValues`；`aggregates` 每项包含 `value` 与中文名称 `label`；`defaultOperators` 为默认选择的操作符符号列表；`codeLimit` 为条件码上限，条件码取值范围为 `[0, codeLimit)`。这些内容在未配置时同样返回。

`GET /api/config` 返回数据库中的规则集 JSON 数组，数据库尚未配置时返回 `404`。`PUT /api/config` 直接接收规则集 JSON 数组，经严格解析与构建校验后写入数据库并替换运行配置；语法错误或非法配置返回 `400`，请求体超过 1 MiB 返回 `413`。配置校验失败时响应体包含 `error` 与 `issues`，`issues` 每项包含 `scopeIndex`、`conditionIndex`（作用域级问题为 `-1`）、`field` 与 `message`。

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

`data` 的键必须为规则所属作用域中的数据字段，未知字段返回 `400`。`select` 与 `input` 字段接受整数或整数数组，`select` 值必须属于选项范围；`datepicker` 字段接受日期字符串或日期字符串数组。空字段或缺省字段按实际值为空参与匹配。匹配始终使用规则当前最新版本，并在 `ruleVersion` 中记录本次匹配使用的版本号。

匹配响应字段：`id`、`ruleId`、`scope`、`ruleName`、`ruleVersion`（匹配时的规则版本号）、`ruleDescription`、`data`、`matched`、`trace`（文本过程）、`traceEntries`（结构化过程节点树）、`error`（规则校验或引擎错误，省略表示无错误）、`createdAt`。`traceEntries` 节点包含 `kind`（`group`、`condition`、`note`）、`message`、`passed` 与 `children`。

## 数据存储

SQLite 表结构：

```sql
CREATE TABLE IF NOT EXISTS rules (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    document TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    archived_at TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
```

```sql
CREATE TABLE IF NOT EXISTS rule_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    rule_id INTEGER NOT NULL,
    version INTEGER NOT NULL,
    name TEXT NOT NULL,
    scope TEXT NOT NULL,
    document TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE(rule_id, version)
);
```

```sql
CREATE TABLE IF NOT EXISTS match_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    rule_id INTEGER NOT NULL,
    scope TEXT NOT NULL DEFAULT '',
    rule_name TEXT NOT NULL,
    rule_version INTEGER NOT NULL,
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

`settings` 表以 `ruleset` 为键保存规则集配置 JSON 文本，`updated_at` 记录最近保存时间。`rules` 保存每条规则的最新内容与版本指针，`archived_at` 非空表示规则已归档；`rule_versions` 以 `(rule_id, version)` 唯一保存不可变版本快照，`document` 为 `rule.Document` 的 JSON 文本，包含文档格式版本、`scope` 与 `tokens`，`description` 为保存时的可读表达式。`match_logs` 记录每次匹配使用的规则版本与规则快照（编号、作用域、名称、版本号、描述）、输入数据 JSON、命中标记、文本过程、结构化过程节点树与引擎错误；规则编辑或归档后记录仍可查询。旧数据库启动时自动将规则 `revision` 列迁移为 `version`、补充 `archived_at` 列，创建 `rule_versions` 表并按现有规则当前版本补齐快照，将 `match_logs.rule_revision` 列迁移为 `rule_version` 并补充 `scope` 列，同时创建 `settings` 表。时间字段使用 UTC 的 RFC 3339 格式，前端按本地时区展示。数据库驱动为纯 Go 的 `modernc.org/sqlite`，无需 CGO。

## 测试与构建

```bash
go test ./...
cd web && pnpm build
```

后端集成测试使用真实 `ruleforge` Runtime、真实 SQLite 文件与 `httptest` 服务，覆盖配置加载与数据库保存、元数据、预览校验、规则增删改查、数据匹配与日志持久化、并发冲突、错误场景、静态资源回退与持久化。GitHub Actions 在 `main` 推送与 Pull Request 时执行后端测试、前端构建，并使用 `github.com/oxyuan/ruleforge@main` 运行兼容性检查。

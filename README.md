# RuleLoom

基于本地规则引擎 `ruleforge` 的前后端示例项目。后端提供规则元数据、规则校验预览与规则增删改查接口，使用 SQLite 持久化；前端通过元数据渲染级联规则构建器，支持组合条件、符号、右值与逻辑连接符/括号，并管理已保存规则。

## 项目结构

```text
ruleloom/
├── cmd/server/main.go              服务入口与启动参数
├── config/ruleset.json             规则集配置：作用域与条件列表
├── internal/
│   ├── rules/rules.go              加载规则集配置并构建 Runtime
│   ├── store/store.go              SQLite 存储与规则记录读写
│   └── httpapi/                    HTTP 接口、静态资源服务与集成测试
├── web/                            Vite + React + TypeScript 前端
│   ├── src/api.ts                  后端接口调用
│   ├── src/ruleModel.ts            规则组合模型、Token 转换与展示标注
│   ├── src/components/             规则构建器与规则列表
│   └── src/App.tsx                 页面状态编排
├── go.mod                          依赖 github.com/oxyuan/ruleforge v0.1.0
├── .github/workflows/ci.yml        后端、前端与 ruleforge 最新提交兼容性检查
└── README.md
```

## 运行

环境要求：Go 1.27+、Node.js 20+、pnpm。`go.mod` 使用已发布版本 `github.com/oxyuan/ruleforge v0.1.0`，不依赖本地相对路径。需要同时修改 `ruleforge` 源码进行本地联调时，在 `ruleloom` 根目录执行 `go work init . ../ruleforge`；生成的 `go.work` 与 `go.work.sum` 仅用于本地开发，已加入 `.gitignore`。

构建前端并启动完整服务：

```bash
cd web
pnpm install
pnpm build
cd ..
go run ./cmd/server
```

浏览器访问 `http://127.0.0.1:8080`。服务会把 `web/dist` 作为静态资源目录，非 `/api` 路径回退到 `index.html`。

开发模式分为两个进程：

```bash
go run ./cmd/server
```

```bash
cd web
pnpm dev
```

Vite 开发服务器监听 `http://127.0.0.1:5173`，并将 `/api` 代理到 `http://127.0.0.1:8080`。

启动参数与环境变量：

| 参数 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `-addr` | `RULELOOM_ADDR` | `127.0.0.1:8080` | HTTP 监听地址 |
| `-db` | `RULELOOM_DB` | `data/ruleloom.db` | SQLite 数据库文件，目录不存在时自动创建 |
| `-web` | `RULELOOM_WEB` | `web/dist` | 前端构建产物目录 |
| `-config` | `RULELOOM_CONFIG` | `config/ruleset.json` | 规则集配置文件路径 |

## 规则集配置

作用域与条件列表由项目中的 `config/ruleset.json` 提供，服务启动时通过 `-config` 或 `RULELOOM_CONFIG` 读取。

`scope` 对应 `ruleforge` 的规则作用域：条件通过 `Condition.Scopes` 声明所属作用域，规则文档通过 `rule.Document.Scope` 声明归属，引擎按作用域校验规则引用的条件。`ruleforge` 核心库不包含默认作用域，`order` 只存在于本项目的配置文件中，可改为任意非空字符串。

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `scope` | 是 | 规则集作用域名称 |
| `conditions` | 是 | 条件定义列表，至少一项 |
| `conditions[].code` | 是 | 条件码，范围 `[0, 128)`，同一配置内唯一 |
| `conditions[].label` | 是 | 条件名称，用于前端展示与规则描述 |
| `conditions[].component` | 是 | 控件类型：`select`、`input`、`datepicker` |
| `conditions[].operators` | 是 | 允许的比较操作符符号，可选 `=`、`≠`、`in`、`not in`、`>`、`≥`、`<`、`≤` |
| `conditions[].options` | `select` 必填 | 枚举选项 `{ "value", "label" }`，非 `select` 条件不允许配置 |
| `conditions[].unit` | 否 | `input`/`datepicker` 的单位描述，`select` 条件不允许配置 |
| `conditions[].contextKey` | 否 | 求值时读取上下文的键，默认 `condition_<code>` |

配置文件采用严格 JSON 解析，未知字段会报错。启动阶段检查作用域非空、条件列表非空、组件合法、操作符合法、枚举与单位匹配，并通过 `ruleforge` 校验条件码范围与唯一性；失败时服务直接退出并输出具体原因。

## 测试与构建检查

```bash
go test ./...
cd web && pnpm build
```

后端集成测试使用真实 `ruleforge` Runtime、真实 SQLite 文件与 `httptest` 服务，覆盖规则集配置加载、元数据、级联字段、预览校验、规则增删改查、错误场景、静态资源回退与重启后数据持久化。GitHub Actions 在 `main` 推送与 Pull Request 时执行后端测试、前端构建，并用 `github.com/oxyuan/ruleforge@main` 运行兼容性检查。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/meta` | 返回 `meta.Page`：连接符列表与条件配置链 |
| `POST` | `/api/preview` | 校验规则并返回中文描述 |
| `GET` | `/api/rules` | 按创建编号倒序返回规则列表 |
| `POST` | `/api/rules` | 校验并保存规则，返回 `201` |
| `GET` | `/api/rules/{id}` | 读取单条规则 |
| `PUT` | `/api/rules/{id}` | 校验并更新规则 |
| `DELETE` | `/api/rules/{id}` | 删除规则，返回 `204` |

规则写入请求体：

```json
{
  "name": "加急订单处理",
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

规则响应体字段：`id`、`name`、`version`、`revision`、`tokens`、`description`、`createdAt`、`updatedAt`。其中 `version` 为规则文档 schema 版本，`revision` 为规则修订号，每次更新递增。`PUT` 请求携带 `revision` 时执行乐观并发校验，修订号过期返回 `409`；省略时按无条件更新处理。`description` 由 `ruleforge` 的 `render.Describe` 生成。规则写入与预览接口不接收 `scope`，后端在校验与持久化时使用配置文件中的 `scope`。

校验失败返回 `400`：

```json
{
  "error": "条件“标签”不支持 大于",
  "tokenIndex": 1
}
```

`tokenIndex` 仅在错误定位到具体 Token 时出现，从 0 开始；前端据此高亮对应规则项并在预览区显示错误。

## 元数据与级联关系

`GET /api/meta` 直接返回 `ruleforge` 的 `meta.Page`：

- `connectors`：`1 且`、`2 或`、`3 （`、`4 ）`，构成左括号、右括号与逻辑连接符选项。
- `configList`：每个条件包含 `value`（条件码）、`label` 与 `chain`。
- `chain[0]`：操作符选项，`enums` 只包含该条件声明的操作符，`value` 为操作符码。
- `chain[1]`：右值配置，`component` 决定控件类型，`enums` 为枚举选项，`desc` 为单位。

前端选择条件后，用对应 `config` 的 `chain[0].enums` 渲染符号下拉，用 `chain[1]` 渲染右值控件：

- `component=select` 且存在枚举：集合比较操作符（`=`、`in`、`not in`）渲染为多选标签，其余操作符渲染为单选下拉。
- `component=input`：文本输入，保留单位展示。
- `component=datepicker`：日期选择器。

前端包含两个页面：

- 规则列表页 `/`：以单列列表展示所有已保存规则的可读表达式、条件数量与更新时间，支持按名称或内容搜索、新建、编辑与删除；搜索条件在进入编辑页后保留，加载失败时提供重试。
- 编辑新增页 `/new` 与 `/rules/{id}/edit`：顶部提供保存与取消操作，页面内依次编辑规则名称、查看实时预览与调整分组规则结构；未保存修改在页面内导航、浏览器前进后退与刷新关闭时均会提示。

规则编辑使用分组结构表达括号：条件之间与分组之间通过“且 / 或”切换连接关系，“添加分组”生成一对括号并可继续嵌套条件或子分组。该结构由前端转换为 `ruleforge` Token（分组对应左右括号），编辑已有规则时由 Token 还原为分组结构，无需手动插入括号或维护连接符 Token。实时预览始终根据当前结构渲染可读表达式：未完成项显示为占位提示，整数值在本地即时校验，后端校验失败时保留完整表达式并高亮出错位置，校验通过后展示校验状态与引擎描述。

## 默认规则集

`config/ruleset.json` 当前包含以下条件：

| 条件码 | 名称 | 控件 | 操作符 | 右值 |
| --- | --- | --- | --- | --- |
| 1 | 标签 | select | `=`、`≠`、`in`、`not in` | 常规、加急、夜间、归档 |
| 2 | 优先级 | select | `=`、`≠`、`in`、`not in` | 低、中、高、紧急 |
| 3 | 状态 | select | `=`、`≠`、`in`、`not in` | 待处理、已完成、已取消 |
| 11 | 评分 | input | `=`、`>`、`≥`、`<`、`≤` | 整数，单位“分” |
| 12 | 发生时间 | datepicker | `>`、`≥`、`<`、`≤` | 日期，单位“年月日” |

Token 协议与校验语法由 `ruleforge` 定义：规则由 `condition`、`operator`、`value` 三类 Token 组成，比较单元为“条件 比较操作符 值”，逻辑操作符与括号负责组合。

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

`document` 列保存 `rule.Document` 的 JSON 文本，包含 `version`、`scope` 与 `tokens`。时间字段使用 UTC 的 RFC 3339 格式，前端按本地时区展示。数据库驱动为纯 Go 的 `modernc.org/sqlite`，无需 CGO。

# RuleLoom

基于本地规则引擎 [ruleforge](https://github.com/oxyuan/ruleforge) 的规则编排应用。后端提供规则元数据、校验预览与规则增删改查接口，使用 SQLite 持久化；前端通过元数据渲染规则构建器，支持组合条件、符号、右值、逻辑连接符、分组与括号。

## 界面展示

### 规则库

单列展示已保存规则的可读表达式、条件数量与更新时间，支持搜索、新建、编辑与删除。

![规则库](docs/screenshots/rules.png)

### 规则编辑与实时预览

按分组结构编辑条件，实时展示表达式与引擎描述，并显示校验状态。

![规则编辑](docs/screenshots/editor.png)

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
| `-config` | `RULELOOM_CONFIG` | `config/ruleset.json` | 规则集配置文件 |

## 规则集配置

默认规则集位于 `config/ruleset.json`，包含作用域 `order` 与以下条件：

| 条件码 | 名称 | 控件 | 操作符 | 右值 |
| --- | --- | --- | --- | --- |
| 1 | 标签 | select | `=`、`≠`、`in`、`not in` | 常规、加急、夜间、归档 |
| 2 | 优先级 | select | `=`、`≠`、`in`、`not in` | 低、中、高、紧急 |
| 3 | 状态 | select | `=`、`≠`、`in`、`not in` | 待处理、已完成、已取消 |
| 11 | 评分 | input | `=`、`>`、`≥`、`<`、`≤` | 整数，单位“分” |
| 12 | 发生时间 | datepicker | `>`、`≥`、`<`、`≤` | 日期，单位“年月日” |

配置字段：`scope` 为规则集作用域；`conditions` 为条件列表。每个条件包含必填字段 `code`（`[0, 128)` 内唯一）、`label`、`component`（`select`、`input`、`datepicker`）、`operators`，以及可选字段 `options`（`select` 必填）、`unit`（`input`/`datepicker` 可用）、`contextKey`（默认 `condition_<code>`）。

配置文件采用严格 JSON 解析，未知字段与非法配置会在启动阶段报错并退出。

## 页面与交互

- 规则列表页 `/`：展示规则的可读表达式、条件数量与更新时间，支持按名称或内容搜索、新建、编辑与删除，搜索条件跨编辑页保留，加载失败可重试。
- 规则编辑页 `/new`、`/rules/{id}/edit`：按分组结构编辑条件，分组自动转换为括号 Token；实时预览展示表达式与引擎描述，整数值在本地即时校验，服务端校验失败时高亮出错位置。
- 未保存修改在页面导航、浏览器前进后退、刷新与关闭时都会提示。
- 编辑已有规则时携带修订号更新，其他编辑者已修改同一规则时返回 `409` 并提示刷新。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/meta` | 返回连接符与条件配置链 |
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

规则响应字段：`id`、`name`、`version`（文档 schema 版本）、`revision`（修订号，每次更新递增）、`tokens`、`description`、`createdAt`、`updatedAt`。`PUT` 携带 `revision` 时执行乐观并发校验，修订号过期返回 `409`；省略时按无条件更新处理。规则写入与预览接口不接收 `scope`，后端使用配置文件中的作用域。

校验失败返回 `400`：

```json
{
  "error": "条件“标签”不支持 大于",
  "tokenIndex": 1
}
```

`tokenIndex` 仅在错误定位到具体 Token 时出现，从 0 开始；前端据此高亮对应规则项。

`GET /api/meta` 返回 `ruleforge` 的 `meta.Page`：`connectors` 提供连接符与括号选项，`configList` 为条件列表，每项包含 `value`、`label` 与 `chain`；`chain[0]` 为操作符选项，`chain[1]` 为右值控件类型、枚举选项与单位描述。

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

`document` 保存 `rule.Document` 的 JSON 文本，包含 `version`、`scope` 与 `tokens`。旧数据库启动时自动补充 `revision` 列。时间字段使用 UTC 的 RFC 3339 格式，前端按本地时区展示。数据库驱动为纯 Go 的 `modernc.org/sqlite`，无需 CGO。

## 测试与构建

```bash
go test ./...
cd web && pnpm build
```

后端集成测试使用真实 `ruleforge` Runtime、真实 SQLite 文件与 `httptest` 服务，覆盖配置加载、元数据、预览校验、规则增删改查、并发冲突、错误场景、静态资源回退与持久化。GitHub Actions 在 `main` 推送与 Pull Request 时执行后端测试、前端构建，并使用 `github.com/oxyuan/ruleforge@main` 运行兼容性检查。

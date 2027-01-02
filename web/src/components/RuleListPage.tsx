import { useMemo } from 'react'
import type { MetaResponse, RuleRecord } from '../types'
import { buildExpression, findScopeMeta, fromExpression, type ExpressionToken } from '../ruleModel'
import { ExpressionFlow } from './ExpressionFlow'
import { AlertCircleIcon, LayersIcon, PencilIcon, PlusIcon, SearchIcon, TrashIcon } from './icons'

interface Props {
  meta: MetaResponse | null
  rules: RuleRecord[]
  loading: boolean
  error: string
  query: string
  onQueryChange: (query: string) => void
  onCreate: () => void
  onEdit: (rule: RuleRecord) => void
  onDelete: (rule: RuleRecord) => void
  onRetry: () => void
}

interface DisplayRule {
  rule: RuleRecord
  conditionCount: number
  expression: ExpressionToken[]
  searchText: string
}

export function RuleListPage({
  meta,
  rules,
  loading,
  error,
  query,
  onQueryChange,
  onCreate,
  onEdit,
  onDelete,
  onRetry,
}: Props) {
  const keyword = query.trim().toLowerCase()
  const displayed = useMemo<DisplayRule[]>(
    () =>
      rules.map((rule) => {
        const items = fromExpression(rule.expression ?? [])
        const expression = buildExpression(findScopeMeta(meta, rule.scope), items)
        const conditionCount = rule.tokens.filter((token) => token.kind === 'condition').length
        const searchText = [rule.name, rule.scope, rule.description, ...expression.map((token) => token.text)]
          .join(' ')
          .toLowerCase()
        return { rule, conditionCount, expression, searchText }
      }),
    [meta, rules],
  )
  const filtered = keyword
    ? displayed.filter((entry) => entry.searchText.includes(keyword))
    : displayed

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h2 className="page-title">规则库</h2>
          <p className="page-desc">共 {rules.length} 条规则</p>
        </div>
        <div className="page-actions">
          {!loading && rules.length > 0 && (
            <label className="search-box">
              <SearchIcon size={15} />
              <input
                aria-label="搜索规则"
                type="search"
                value={query}
                placeholder="搜索规则"
                onChange={(event) => onQueryChange(event.target.value)}
              />
            </label>
          )}
          <button type="button" className="primary-button" onClick={onCreate}>
            <PlusIcon size={15} />
            新建规则
          </button>
        </div>
      </div>

      {error && (
        <p className="error-banner" role="alert">
          <AlertCircleIcon size={16} />
          <span>{error}</span>
          <button type="button" className="text-button banner-action" onClick={onRetry}>
            重试
          </button>
        </p>
      )}

      {loading ? (
        <p className="list-placeholder">正在读取规则…</p>
      ) : rules.length === 0 ? (
        error ? null : (
          <div className="empty-state">
            <span className="empty-state-icon">
              <LayersIcon size={24} />
            </span>
            <h3>还没有规则</h3>
            <p>组合条件、符号与右值，创建第一条规则。</p>
            <button type="button" className="primary-button" onClick={onCreate}>
              <PlusIcon size={15} />
              新建规则
            </button>
          </div>
        )
      ) : filtered.length === 0 ? (
        <div className="empty-state">
          <span className="empty-state-icon">
            <SearchIcon size={22} />
          </span>
          <h3>没有匹配的规则</h3>
          <p>未找到包含「{query.trim()}」的规则。</p>
          <button type="button" className="text-button" onClick={() => onQueryChange('')}>
            清除搜索
          </button>
        </div>
      ) : (
        <ul className="rule-list">
          {filtered.map(({ rule, conditionCount, expression }) => (
            <li key={rule.id} className="rule-row">
              <div className="rule-main">
                <div className="rule-head">
                  <h3>{rule.name}</h3>
                  <span className="scope-badge">{rule.scope}</span>
                  <span className="rule-id">
                    #{rule.id} · v{rule.version}
                  </span>
                </div>
                <ExpressionFlow tokens={expression} emptyText={rule.description} className="rule-expression" />
              </div>
              <div className="rule-aside">
                <span className="rule-meta">
                  {conditionCount} 个条件 · {formatTime(rule.updatedAt)}
                </span>
                <div className="rule-actions">
                  <button type="button" className="text-action" onClick={() => onEdit(rule)}>
                    <PencilIcon size={13} />
                    编辑
                  </button>
                  <button type="button" className="text-action danger" onClick={() => onDelete(rule)}>
                    <TrashIcon size={13} />
                    删除
                  </button>
                </div>
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function formatTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return date.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  })
}

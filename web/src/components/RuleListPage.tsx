import { useState } from 'react'
import type { RuleRecord } from '../types'
import { AlertCircleIcon, LayersIcon, PencilIcon, PlusIcon, SearchIcon, TrashIcon } from './icons'

interface Props {
  rules: RuleRecord[]
  loading: boolean
  error: string
  onCreate: () => void
  onEdit: (rule: RuleRecord) => void
  onDelete: (rule: RuleRecord) => void
}

export function RuleListPage({ rules, loading, error, onCreate, onEdit, onDelete }: Props) {
  const [query, setQuery] = useState('')
  const keyword = query.trim().toLowerCase()
  const filtered = keyword
    ? rules.filter(
        (rule) =>
          rule.name.toLowerCase().includes(keyword) || rule.description.toLowerCase().includes(keyword),
      )
    : rules

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h2 className="page-title">规则库</h2>
          <p className="page-desc">管理保存在本地 SQLite 的规则，共 {rules.length} 条</p>
        </div>
        <div className="page-actions">
          {!loading && rules.length > 0 && (
            <label className="search-box">
              <SearchIcon size={15} />
              <input
                aria-label="搜索规则"
                type="search"
                value={query}
                placeholder="搜索名称或内容"
                onChange={(event) => setQuery(event.target.value)}
              />
            </label>
          )}
          <button type="button" className="primary-button" onClick={onCreate}>
            <PlusIcon size={16} />
            新建规则
          </button>
        </div>
      </div>

      {error && (
        <p className="error-banner" role="alert">
          <AlertCircleIcon size={16} />
          {error}
        </p>
      )}

      {loading ? (
        <div className="card">
          <p className="empty-hint">正在读取规则…</p>
        </div>
      ) : rules.length === 0 ? (
        <div className="card empty-state">
          <span className="empty-state-icon">
            <LayersIcon size={22} />
          </span>
          <h3>还没有规则</h3>
          <p>新建第一条规则，组合条件、符号与右值并保存到本地规则库。</p>
          <div className="empty-sample" aria-hidden="true">
            <span className="sample-token">标签</span>
            <span className="sample-connector">包含</span>
            <span className="sample-token">加急</span>
            <span className="sample-connector">且</span>
            <span className="sample-token">状态</span>
            <span className="sample-connector">等于</span>
            <span className="sample-token">已完成</span>
          </div>
          <button type="button" className="primary-button" onClick={onCreate}>
            <PlusIcon size={16} />
            新建规则
          </button>
        </div>
      ) : filtered.length === 0 ? (
        <div className="card search-empty">
          <p>没有匹配「{query.trim()}」的规则</p>
          <button type="button" className="secondary-button" onClick={() => setQuery('')}>
            清除搜索
          </button>
        </div>
      ) : (
        <ul className="rule-grid">
          {filtered.map((rule) => {
            const conditionCount = rule.tokens.filter((token) => token.kind === 'condition').length
            return (
              <li key={rule.id} className="rule-card">
                <div className="rule-main">
                  <div className="rule-card-head">
                    <div className="rule-title">
                      <span className="rule-mark" aria-hidden="true">
                        <LayersIcon size={15} />
                      </span>
                      <h3>{rule.name}</h3>
                      <span className="rule-id">#{rule.id}</span>
                    </div>
                  </div>
                  <p className="rule-description">{rule.description}</p>
                </div>
                <div className="rule-side">
                  <span className="rule-meta">
                    {conditionCount} 个条件 · 更新于 {formatTime(rule.updatedAt)}
                  </span>
                  <div className="rule-actions">
                    <button type="button" className="action-button" onClick={() => onEdit(rule)}>
                      <PencilIcon size={13} />
                      编辑
                    </button>
                    <button type="button" className="action-button danger" onClick={() => onDelete(rule)}>
                      <TrashIcon size={13} />
                      删除
                    </button>
                  </div>
                </div>
              </li>
            )
          })}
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
  return date.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

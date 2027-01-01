import { useMemo } from 'react'
import { findScopeMeta } from '../ruleModel'
import type { MatchRecord, MetaResponse } from '../types'
import { dataSummary, formatMatchTime, matchStatus } from '../matchFormat'
import { AlertCircleIcon, HistoryIcon, PlusIcon, SearchIcon } from './icons'

interface Props {
  meta: MetaResponse | null
  matches: MatchRecord[]
  loading: boolean
  error: string
  query: string
  onQueryChange: (query: string) => void
  onCreate: () => void
  onOpen: (record: MatchRecord) => void
  onRetry: () => void
}

export function MatchListPage({
  meta,
  matches,
  loading,
  error,
  query,
  onQueryChange,
  onCreate,
  onOpen,
  onRetry,
}: Props) {
  const keyword = query.trim().toLowerCase()
  const displayed = useMemo(
    () =>
      matches.map((record) => {
        const fields = findScopeMeta(meta, record.scope)?.dataFields ?? []
        const summary = dataSummary(record.data ?? {}, fields)
        const status = matchStatus(record)
        const searchText = [
          record.ruleName,
          record.scope,
          record.ruleDescription,
          record.trace,
          summary,
          status.label,
          `#${record.ruleId}`,
        ]
          .join(' ')
          .toLowerCase()
        return { record, summary, status, searchText }
      }),
    [meta, matches],
  )
  const filtered = keyword ? displayed.filter((entry) => entry.searchText.includes(keyword)) : displayed

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h2 className="page-title">匹配记录</h2>
          <p className="page-desc">共 {matches.length} 条匹配记录</p>
        </div>
        <div className="page-actions">
          {!loading && matches.length > 0 && (
            <label className="search-box">
              <SearchIcon size={15} />
              <input
                aria-label="搜索匹配记录"
                type="search"
                value={query}
                placeholder="搜索匹配记录"
                onChange={(event) => onQueryChange(event.target.value)}
              />
            </label>
          )}
          <button type="button" className="primary-button" onClick={onCreate}>
            <PlusIcon size={15} />
            新建匹配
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
        <p className="list-placeholder">正在读取匹配记录…</p>
      ) : matches.length === 0 ? (
        error ? null : (
          <div className="empty-state">
            <span className="empty-state-icon">
              <HistoryIcon size={24} />
            </span>
            <h3>还没有匹配记录</h3>
            <p>选择规则并提交数据，执行第一次匹配。</p>
            <button type="button" className="primary-button" onClick={onCreate}>
              <PlusIcon size={15} />
              新建匹配
            </button>
          </div>
        )
      ) : filtered.length === 0 ? (
        <div className="empty-state">
          <span className="empty-state-icon">
            <SearchIcon size={22} />
          </span>
          <h3>没有匹配的记录</h3>
          <p>未找到包含「{query.trim()}」的记录。</p>
          <button type="button" className="text-button" onClick={() => onQueryChange('')}>
            清除搜索
          </button>
        </div>
      ) : (
        <ul className="rule-list">
          {filtered.map(({ record, summary, status }) => (
            <li key={record.id} className="rule-row">
              <div className="rule-main">
                <div className="rule-head">
                  <span className={`match-badge ${status.tone}`}>{status.label}</span>
                  <h3>{record.ruleName}</h3>
                  {record.scope && <span className="scope-badge">{record.scope}</span>}
                  <span className="rule-id">#{record.ruleId}</span>
                </div>
                <span className="match-summary">{summary || '未提供数据'}</span>
                <span className="match-description">{record.ruleDescription}</span>
              </div>
              <div className="rule-aside">
                <span className="rule-meta">
                  记录 #{record.id} · 版本 v{record.ruleVersion} · {formatMatchTime(record.createdAt)}
                </span>
                <div className="rule-actions">
                  <button type="button" className="text-action" onClick={() => onOpen(record)}>
                    查看详情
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

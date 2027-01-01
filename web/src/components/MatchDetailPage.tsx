import { useEffect, useState } from 'react'
import { errorMessage, fetchMatch } from '../api'
import { findScopeMeta } from '../ruleModel'
import type { MatchRecord, MetaResponse, TraceEntry } from '../types'
import { dataRows, formatMatchTime, matchStatus } from '../matchFormat'
import { RuleVersionsDialog } from './RuleVersionsDialog'
import { AlertCircleIcon } from './icons'

interface Props {
  id: number
  meta: MetaResponse | null
  onBack: () => void
}

export function MatchDetailPage({ id, meta, onBack }: Props) {
  const [record, setRecord] = useState<MatchRecord | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [showVersions, setShowVersions] = useState(false)

  useEffect(() => {
    let active = true
    setLoading(true)
    setLoadError('')
    fetchMatch(id)
      .then((data) => {
        if (!active) return
        setRecord(data)
        setLoading(false)
      })
      .catch((error: unknown) => {
        if (!active) return
        setLoadError(errorMessage(error))
        setLoading(false)
      })
    return () => {
      active = false
    }
  }, [id])

  if (loading) {
    return (
      <div className="editor-page">
        <div className="editor-toolbar">
          <span className="editor-context">匹配记录 #{id}</span>
        </div>
        <p className="editor-loading">正在读取匹配记录…</p>
      </div>
    )
  }

  if (loadError || !record) {
    return (
      <div className="editor-page">
        <div className="editor-toolbar">
          <span className="editor-context">匹配记录 #{id}</span>
          <button type="button" className="text-button" onClick={onBack}>
            返回匹配记录
          </button>
        </div>
        <p className="form-error" role="alert">
          <AlertCircleIcon size={15} />
          {loadError || '匹配记录不存在'}
        </p>
      </div>
    )
  }

  const status = matchStatus(record)
  const fields = findScopeMeta(meta, record.scope)?.dataFields ?? []
  const inputRows = dataRows(record.data ?? {}, fields)

  return (
    <div className="editor-page">
      <div className="editor-toolbar">
        <span className="editor-context">匹配记录 #{record.id}</span>
        <div className="editor-actions">
          <button type="button" className="text-button" onClick={() => setShowVersions(true)}>
            查看规则版本
          </button>
          <button type="button" className="text-button" onClick={onBack}>
            返回匹配记录
          </button>
        </div>
      </div>

      <section className="preview-surface" aria-label="匹配结果">
        <div className="preview-head">
          <span className="preview-label">匹配结果</span>
          <span className={`match-status ${status.tone}`}>{status.label}</span>
        </div>
        <div className="match-result-rule">
          <span className="match-result-name">{record.ruleName}</span>
          {record.scope && <span className="scope-badge">{record.scope}</span>}
          <span className="rule-id">
            #{record.ruleId} · 版本 v{record.ruleVersion}
          </span>
        </div>
        <p className="preview-summary">{record.ruleDescription}</p>
        {record.error && (
          <span className="error-line">
            <AlertCircleIcon size={14} />
            {record.error}
          </span>
        )}
        <p className="match-time">执行时间 {formatMatchTime(record.createdAt)}</p>
      </section>

      {showVersions && (
        <RuleVersionsDialog
          meta={meta}
          ruleId={record.ruleId}
          initialVersion={record.ruleVersion}
          onClose={() => setShowVersions(false)}
        />
      )}

      <section className="structure-section">
        <div className="section-head">
          <h3>匹配数据</h3>
          <span>{inputRows.length} 个字段</span>
        </div>
        {inputRows.length === 0 ? (
          <p className="expr-empty">未提供数据</p>
        ) : (
          <dl className="match-data-list">
            {inputRows.map((row) => (
              <div key={row.key} className="match-data-row">
                <dt>{row.label}</dt>
                <dd>{row.value}</dd>
              </div>
            ))}
          </dl>
        )}
      </section>

      <section className="structure-section">
        <div className="section-head">
          <h3>匹配过程</h3>
          <span>记录规则逐层求值结果</span>
        </div>
        {record.traceEntries && record.traceEntries.length > 0 ? (
          <TraceTree entries={record.traceEntries} />
        ) : record.trace ? (
          <pre className="match-trace-raw">{record.trace}</pre>
        ) : (
          <p className="expr-empty">没有匹配过程记录</p>
        )}
      </section>
    </div>
  )
}

function TraceTree({ entries }: { entries: TraceEntry[] }) {
  return (
    <ul className="trace-tree">
      {entries.map((entry, index) => {
        const hasPassed = entry.passed !== undefined
        const tone = !hasPassed ? 'note' : entry.passed ? 'passed' : 'failed'
        return (
          <li key={`${entry.kind}-${index}`} className={`trace-node kind-${entry.kind} ${tone}`}>
            <div className="trace-line">
              <span className="trace-marker" aria-hidden="true">
                {entry.kind === 'note' ? '·' : hasPassed ? (entry.passed ? '✓' : '✗') : '•'}
              </span>
              <span className="trace-message">{entry.message}</span>
            </div>
            {entry.children && entry.children.length > 0 && <TraceTree entries={entry.children} />}
          </li>
        )
      })}
    </ul>
  )
}

import { useEffect, useRef, useState } from 'react'
import { errorMessage, fetchRuleVersions } from '../api'
import { buildExpression, findScopeMeta, fromExpression } from '../ruleModel'
import type { MetaResponse, RuleVersionRecord } from '../types'
import { ExpressionFlow } from './ExpressionFlow'
import { AlertCircleIcon } from './icons'

interface Props {
  meta: MetaResponse | null
  ruleId: number
  initialVersion?: number
  onClose: () => void
}

export function RuleVersionsDialog({ meta, ruleId, initialVersion, onClose }: Props) {
  const [versions, setVersions] = useState<RuleVersionRecord[]>([])
  const [selectedVersion, setSelectedVersion] = useState<number | null>(initialVersion ?? null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const closeRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    let active = true
    setLoading(true)
    setError('')
    fetchRuleVersions(ruleId)
      .then((list) => {
        if (!active) return
        setVersions(list)
        setSelectedVersion((current) => {
          if (current !== null) return current
          return list[0]?.version ?? null
        })
        setLoading(false)
      })
      .catch((err: unknown) => {
        if (!active) return
        setError(errorMessage(err))
        setLoading(false)
      })
    return () => {
      active = false
    }
  }, [ruleId])

  useEffect(() => {
    closeRef.current?.focus()
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.preventDefault()
        onClose()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [onClose])

  const selected = versions.find((item) => item.version === selectedVersion) ?? null
  const parsed = selected ? fromExpression(selected.expression ?? []) : null
  const expression = selected && parsed ? buildExpression(findScopeMeta(meta, selected.scope), parsed) : []

  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div className="version-dialog" role="dialog" aria-modal="true" aria-labelledby="rule-versions-title">
        <div className="version-dialog-head">
          <div>
            <h3 id="rule-versions-title">规则版本</h3>
            <p>规则 #{ruleId}{versions.length > 0 ? ` · 共 ${versions.length} 个版本` : ''}</p>
          </div>
          <button ref={closeRef} type="button" className="text-button" onClick={onClose}>
            关闭
          </button>
        </div>

        {loading ? (
          <p className="list-placeholder">正在读取版本记录…</p>
        ) : error ? (
          <p className="form-error" role="alert">
            <AlertCircleIcon size={15} />
            {error}
          </p>
        ) : versions.length === 0 ? (
          <p className="expr-empty">没有版本记录</p>
        ) : (
          <div className="version-dialog-body">
            <ul className="version-list">
              {versions.map((item) => (
                <li key={item.version}>
                  <button
                    type="button"
                    className={`version-item${item.version === selectedVersion ? ' active' : ''}`}
                    onClick={() => setSelectedVersion(item.version)}
                  >
                    <span>v{item.version}</span>
                    {item.version === item.currentVersion && <span className="scope-badge">最新</span>}
                    <span className="version-time">{formatTime(item.createdAt)}</span>
                  </button>
                </li>
              ))}
            </ul>
            <div className="version-detail">
              {selected ? (
                <>
                  <div className="rule-head">
                    <h4>{selected.name}</h4>
                    <span className="scope-badge">{selected.scope}</span>
                    <span className="rule-id">v{selected.version}</span>
                    {selected.version < selected.currentVersion && <span className="scope-badge">历史版本</span>}
                  </div>
                  <p className="version-meta">
                    创建于 {formatDateTime(selected.createdAt)}
                    {selected.version < selected.currentVersion ? ` · 当前最新版本 v${selected.currentVersion}` : ' · 当前最新版本'}
                  </p>
                  {expression.length > 0 ? (
                    <ExpressionFlow tokens={expression} emptyText={selected.description} />
                  ) : (
                    <p className="version-description">{selected.description || '该版本没有可展示的表达式'}</p>
                  )}
                  {expression.length > 0 && selected.description && (
                    <p className="version-description">{selected.description}</p>
                  )}
                </>
              ) : (
                <p className="version-description">
                  该版本快照不可用。早期匹配记录仅保留了规则名称、描述与匹配过程。
                </p>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

function formatTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' })
}

function formatDateTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

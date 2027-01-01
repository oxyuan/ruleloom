import type { MetaPage, RuleRecord } from '../types'
import { annotateTokens } from '../ruleModel'
import { AlertCircleIcon, LayersIcon, PencilIcon, TrashIcon } from './icons'

interface Props {
  rules: RuleRecord[]
  loading: boolean
  error: string
  meta: MetaPage | null
  editingId: number | null
  onEdit: (rule: RuleRecord) => void
  onDelete: (rule: RuleRecord) => void
}

export function RuleList({ rules, loading, error, meta, editingId, onEdit, onDelete }: Props) {
  return (
    <section className="card rules-panel">
      <div className="card-head">
        <div className="card-title">
          <span className="section-icon">
            <LayersIcon size={18} />
          </span>
          <div>
            <h2>已保存规则</h2>
            <p className="muted">持久化在本地 SQLite，可随时编辑或删除</p>
          </div>
        </div>
        <span className="count-badge">{rules.length} 条</span>
      </div>

      {error && (
        <p className="error-banner" role="alert">
          <AlertCircleIcon size={16} />
          {error}
        </p>
      )}

      {loading ? (
        <p className="empty-hint">正在读取规则…</p>
      ) : rules.length === 0 ? (
        <div className="empty-state">
          <span className="empty-state-icon">
            <LayersIcon size={20} />
          </span>
          <p>还没有保存的规则</p>
          <span>在左侧组合条件并保存，规则会出现在这里</span>
        </div>
      ) : (
        <ul className="rule-list">
          {rules.map((rule) => {
            const labels = annotateTokens(meta, rule.tokens)
            const editing = editingId === rule.id
            return (
              <li key={rule.id} className={`rule-item${editing ? ' editing' : ''}`}>
                <div className="rule-header">
                  <h3>{rule.name}</h3>
                  <span className="rule-id">#{rule.id}</span>
                </div>
                <p className="rule-description">{rule.description}</p>
                <div className="token-chips" aria-label="规则结构">
                  {labels.map((label, index) => (
                    <span key={`${label.kind}-${index}`} className={`token-chip kind-${label.kind}`}>
                      {label.text}
                    </span>
                  ))}
                </div>
                <div className="rule-footer">
                  <span className="rule-time">更新于 {formatTime(rule.updatedAt)}</span>
                  <div className="rule-actions">
                    <button
                      type="button"
                      className="action-button"
                      disabled={editing}
                      onClick={() => onEdit(rule)}
                    >
                      <PencilIcon size={13} />
                      {editing ? '编辑中' : '编辑'}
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
    </section>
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

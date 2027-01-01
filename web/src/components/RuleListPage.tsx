import type { MetaPage, RuleRecord } from '../types'
import { annotateTokens } from '../ruleModel'
import { AlertCircleIcon, LayersIcon, PencilIcon, PlusIcon, TrashIcon } from './icons'

interface Props {
  meta: MetaPage | null
  rules: RuleRecord[]
  loading: boolean
  error: string
  onCreate: () => void
  onEdit: (rule: RuleRecord) => void
  onDelete: (rule: RuleRecord) => void
}

export function RuleListPage({ meta, rules, loading, error, onCreate, onEdit, onDelete }: Props) {
  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h2 className="page-title">规则列表</h2>
          <p className="page-desc">共 {rules.length} 条规则，保存在本地 SQLite</p>
        </div>
        <button type="button" className="primary-button" onClick={onCreate}>
          <PlusIcon size={16} />
          新建规则
        </button>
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
        <div className="empty-state list-empty">
          <span className="empty-state-icon">
            <LayersIcon size={22} />
          </span>
          <p>还没有规则</p>
          <span>新建第一条规则，组合条件、符号与右值并保存到本地规则库</span>
          <button type="button" className="primary-button" onClick={onCreate}>
            <PlusIcon size={16} />
            新建规则
          </button>
        </div>
      ) : (
        <ul className="rule-grid">
          {rules.map((rule) => {
            const labels = annotateTokens(meta, rule.tokens)
            return (
              <li key={rule.id} className="rule-card">
                <div className="rule-card-head">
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
                <div className="rule-card-foot">
                  <span className="rule-time">更新于 {formatTime(rule.updatedAt)}</span>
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

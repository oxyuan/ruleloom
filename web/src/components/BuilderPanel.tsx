import type { FormEvent } from 'react'
import type { MetaItem, MetaPage } from '../types'
import {
  buildExpression,
  connectorActionLabel,
  connectorText,
  emptyComparison,
  emptyConnector,
  findConfig,
  formatTokenError,
  isComplete,
  isSetComparison,
  operatorOptions,
  tokenOffset,
  valueItem,
  type BuilderPart,
  type ComparisonPart,
} from '../ruleModel'
import { AlertCircleIcon, ArrowDownIcon, ArrowUpIcon, PlusIcon, SlidersIcon, TrashIcon } from './icons'

interface PreviewError {
  message: string
  tokenIndex?: number
}

interface Props {
  meta: MetaPage
  name: string
  nameError: string
  onNameChange: (value: string) => void
  parts: BuilderPart[]
  onPartsChange: (parts: BuilderPart[]) => void
  editingId: number | null
  saving: boolean
  previewing: boolean
  formError: string
  preview: string
  previewError: PreviewError | null
  onSave: () => void
  onCancelEdit: () => void
  onReset: () => void
}

export function BuilderPanel({
  meta,
  name,
  nameError,
  onNameChange,
  parts,
  onPartsChange,
  editingId,
  saving,
  previewing,
  formError,
  preview,
  previewError,
  onSave,
  onCancelEdit,
  onReset,
}: Props) {
  const complete = isComplete(parts)
  const expression = buildExpression(meta, parts, previewError?.tokenIndex)
  const status = previewError ? 'error' : preview ? 'ok' : previewing || complete ? 'checking' : 'wait'
  const statusLabel = previewError ? '需修正' : preview ? '校验通过' : previewing || complete ? '校验中' : '待补全'

  function replacePart(id: string, next: BuilderPart) {
    onPartsChange(parts.map((part) => (part.id === id ? next : part)))
  }

  function changeCondition(part: ComparisonPart, code: string) {
    const config = findConfig(meta, code)
    replacePart(part.id, {
      ...part,
      condition: code,
      operator: operatorOptions(config)[0]?.value ?? '',
      value: '',
    })
  }

  function changeOperator(part: ComparisonPart, operator: string) {
    const value =
      !isSetComparison(operator) && part.value.includes(',') ? part.value.split(',')[0] : part.value
    replacePart(part.id, { ...part, operator, value })
  }

  function changeValue(part: ComparisonPart, value: string) {
    replacePart(part.id, { ...part, value })
  }

  function removePart(id: string) {
    onPartsChange(parts.filter((part) => part.id !== id))
  }

  function movePart(index: number, delta: number) {
    const target = index + delta
    if (target < 0 || target >= parts.length) return
    const next = [...parts]
    const [moved] = next.splice(index, 1)
    next.splice(target, 0, moved)
    onPartsChange(next)
  }

  function addComparison() {
    onPartsChange([...parts, emptyComparison()])
  }

  function addConnector(operator: string) {
    onPartsChange([...parts, emptyConnector(operator)])
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    onSave()
  }

  return (
    <section className="card builder">
      <div className="card-head">
        <div className="card-title">
          <span className="section-icon">
            <SlidersIcon size={18} />
          </span>
          <div>
            <h2>规则构建</h2>
            <p className="muted">选择条件后，符号与右值按元数据自动联动</p>
          </div>
        </div>
        {editingId !== null && <span className="editing-badge">编辑规则 #{editingId}</span>}
      </div>

      <form onSubmit={submit} noValidate>
        <label className={`field name-field${nameError ? ' has-error' : ''}`}>
          <span className="field-label">规则名称</span>
          <input
            aria-label="规则名称"
            aria-invalid={nameError ? true : undefined}
            type="text"
            value={name}
            autoComplete="off"
            placeholder="例如：加急订单处理"
            onChange={(event) => onNameChange(event.target.value)}
          />
          {nameError && <span className="field-error">{nameError}</span>}
        </label>

        <div className="parts-head">
          <span className="parts-title">规则组合</span>
          <span className="parts-hint">{parts.length} 个组合项</span>
        </div>

        {parts.length === 0 && <p className="empty-hint">暂无组合项，点击下方按钮添加第一个条件。</p>}

        <ol className="part-list">
          {parts.map((part, index) => {
            const start = tokenOffset(parts, index)
            const length = part.kind === 'comparison' ? 3 : 1
            const invalid =
              previewError?.tokenIndex !== undefined &&
              previewError.tokenIndex >= start &&
              previewError.tokenIndex < start + length

            if (part.kind === 'connector') {
              return (
                <li key={part.id} className={`part-row connector${invalid ? ' invalid' : ''}`}>
                  <span className="part-index">{index + 1}</span>
                  <div className="part-fields">
                    <label className="connector-field">
                      <span className="field-label">连接符</span>
                      <select
                        aria-label={`连接符 ${index + 1}`}
                        value={part.operator}
                        onChange={(event) => replacePart(part.id, { ...part, operator: event.target.value })}
                      >
                        {meta.connectors.map((connector) => (
                          <option key={connector.value} value={connector.value}>
                            {connectorText(connector)}
                          </option>
                        ))}
                      </select>
                    </label>
                    <span className="connector-hint">逻辑连接或括号分组</span>
                  </div>
                  <PartActions
                    index={index}
                    total={parts.length}
                    onMove={(delta) => movePart(index, delta)}
                    onRemove={() => removePart(part.id)}
                    removeLabel={`删除第 ${index + 1} 项`}
                  />
                </li>
              )
            }

            const config = findConfig(meta, part.condition)
            const value = valueItem(config)
            return (
              <li key={part.id} className={`part-row comparison${invalid ? ' invalid' : ''}`}>
                <span className="part-index">{index + 1}</span>
                <div className="part-fields">
                  <label className="field">
                    <span className="field-label">条件</span>
                    <select
                      aria-label={`条件 ${index + 1}`}
                      value={part.condition}
                      onChange={(event) => changeCondition(part, event.target.value)}
                    >
                      <option value="">请选择条件</option>
                      {meta.configList.map((item) => (
                        <option key={item.value} value={item.value}>
                          {item.label}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label className="field">
                    <span className="field-label">符号</span>
                    <select
                      aria-label={`符号 ${index + 1}`}
                      value={part.operator}
                      disabled={!config}
                      onChange={(event) => changeOperator(part, event.target.value)}
                    >
                      {!config && <option value="">先选择条件</option>}
                      {config &&
                        operatorOptions(config).map((option) => (
                          <option key={option.value} value={option.value}>
                            {option.label}
                          </option>
                        ))}
                    </select>
                  </label>
                  <div className="field">
                    <span className="field-label">右值</span>
                    <ValueControl
                      item={value}
                      operator={part.operator}
                      value={part.value}
                      index={index}
                      onChange={(next) => changeValue(part, next)}
                    />
                  </div>
                </div>
                <PartActions
                  index={index}
                  total={parts.length}
                  onMove={(delta) => movePart(index, delta)}
                  onRemove={() => removePart(part.id)}
                  removeLabel={`删除第 ${index + 1} 项`}
                />
              </li>
            )
          })}
        </ol>

        <div className="builder-tools">
          <button type="button" className="add-button" onClick={addComparison}>
            <PlusIcon size={15} />
            添加条件
          </button>
          <div className="connector-tools">
            <span className="tools-label">插入连接符</span>
            {meta.connectors.map((connector) => (
              <button
                key={connector.value}
                type="button"
                className="chip-button"
                title={connectorText(connector)}
                onClick={() => addConnector(connector.value)}
              >
                {connectorActionLabel(connector)}
              </button>
            ))}
          </div>
        </div>

        <div className="expression-canvas" aria-live="polite">
          <div className="canvas-head">
            <span className="canvas-title">实时表达式</span>
            <span className={`status-pill ${status}`}>
              <span className="status-dot" />
              {statusLabel}
            </span>
          </div>
          <div className="expression-flow">
            {expression.length === 0 ? (
              <span className="expr-empty">添加条件后在此展示完整表达式</span>
            ) : (
              expression.map((token) => (
                <span key={token.key} className={`expr-token kind-${token.kind} ${token.state}`}>
                  {token.text}
                </span>
              ))
            )}
          </div>
          <div className="canvas-foot">
            {previewError ? (
              <span className="error-line">
                <AlertCircleIcon size={15} />
                {formatTokenError(previewError.message, previewError.tokenIndex)}
              </span>
            ) : preview ? (
              <span className="rule-text">规则文本：{preview}</span>
            ) : previewing || complete ? (
              <span>正在校验规则…</span>
            ) : (
              <span>补全虚线占位项后自动生成规则文本</span>
            )}
          </div>
        </div>

        {formError && (
          <p className="form-error" role="alert">
            <AlertCircleIcon size={15} />
            {formError}
          </p>
        )}

        <div className="form-actions">
          <button type="submit" className="primary-button" disabled={saving}>
            {saving ? '保存中…' : editingId === null ? '保存规则' : '更新规则'}
          </button>
          {editingId !== null ? (
            <button type="button" className="secondary-button" onClick={onCancelEdit}>
              取消编辑
            </button>
          ) : (
            <button type="button" className="ghost-button" onClick={onReset}>
              清空
            </button>
          )}
        </div>
      </form>
    </section>
  )
}

interface PartActionsProps {
  index: number
  total: number
  onMove: (delta: number) => void
  onRemove: () => void
  removeLabel: string
}

function PartActions({ index, total, onMove, onRemove, removeLabel }: PartActionsProps) {
  return (
    <div className="part-actions">
      <button
        type="button"
        className="icon-button"
        aria-label={`上移第 ${index + 1} 项`}
        title="上移"
        disabled={index === 0}
        onClick={() => onMove(-1)}
      >
        <ArrowUpIcon size={15} />
      </button>
      <button
        type="button"
        className="icon-button"
        aria-label={`下移第 ${index + 1} 项`}
        title="下移"
        disabled={index === total - 1}
        onClick={() => onMove(1)}
      >
        <ArrowDownIcon size={15} />
      </button>
      <button
        type="button"
        className="icon-button danger"
        aria-label={removeLabel}
        title="删除"
        onClick={onRemove}
      >
        <TrashIcon size={15} />
      </button>
    </div>
  )
}

interface ValueControlProps {
  item: MetaItem | undefined
  operator: string
  value: string
  index: number
  onChange: (value: string) => void
}

function ValueControl({ item, operator, value, index, onChange }: ValueControlProps) {
  if (!item) {
    return (
      <select aria-label={`右值 ${index + 1}`} value="" disabled>
        <option value="">先选择条件</option>
      </select>
    )
  }

  if (item.component === 'select' && item.enums.length > 0) {
    if (isSetComparison(operator)) {
      const selected = value ? value.split(',') : []
      return (
        <div className="enum-checks" role="group" aria-label={`右值 ${index + 1}`}>
          {item.enums.map((option) => {
            const checked = selected.includes(option.value)
            return (
              <label key={option.value} className={`enum-chip${checked ? ' active' : ''}`}>
                <input
                  type="checkbox"
                  checked={checked}
                  onChange={(event) => {
                    const next = event.target.checked
                      ? [...selected, option.value]
                      : selected.filter((entry) => entry !== option.value)
                    onChange(
                      item.enums
                        .filter((entry) => next.includes(entry.value))
                        .map((entry) => entry.value)
                        .join(','),
                    )
                  }}
                />
                {option.label}
              </label>
            )
          })}
        </div>
      )
    }
    return (
      <select aria-label={`右值 ${index + 1}`} value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="">请选择值</option>
        {item.enums.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    )
  }

  if (item.component === 'datepicker') {
    return (
      <input
        aria-label={`右值 ${index + 1}`}
        type="date"
        value={value}
        onChange={(event) => onChange(event.target.value)}
      />
    )
  }

  return (
    <span className="input-with-unit">
      <input
        aria-label={`右值 ${index + 1}`}
        type="text"
        value={value}
        placeholder={isSetComparison(operator) ? '逗号分隔多个值' : '请输入值'}
        onChange={(event) => onChange(event.target.value)}
      />
      {item.desc && <span className="unit">{item.desc}</span>}
    </span>
  )
}

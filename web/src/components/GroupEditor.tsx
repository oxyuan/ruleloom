import { Fragment } from 'react'
import type { MetaItem, MetaPage } from '../types'
import {
  emptyComparison,
  emptyGroup,
  findConfig,
  isSetComparison,
  logicalConnectors,
  operatorOptions,
  valueItem,
  type ComparisonItem,
  type ErrorLocation,
  type RuleItem,
} from '../ruleModel'
import {
  ArrowDownIcon,
  ArrowUpIcon,
  BracketsIcon,
  CheckIcon,
  FolderPlusIcon,
  PlusIcon,
  TrashIcon,
} from './icons'

interface Props {
  meta: MetaPage
  items: RuleItem[]
  onChange: (items: RuleItem[]) => void
  errorLocation: ErrorLocation | null
  depth?: number
  onRemove?: () => void
}

export function GroupEditor({ meta, items, onChange, errorLocation, depth = 0, onRemove }: Props) {
  const connectors = logicalConnectors(meta)

  function replaceItem(id: string, next: RuleItem) {
    onChange(items.map((item) => (item.id === id ? next : item)))
  }

  function removeItem(index: number) {
    const next = items.filter((_, current) => current !== index)
    if (depth > 0 && next.length === 0) {
      onRemove?.()
      return
    }
    onChange(
      next.map((item, current) => (current === 0 && item.connector !== '1' ? { ...item, connector: '1' } : item)),
    )
  }

  function moveItem(index: number, delta: number) {
    const target = index + delta
    if (target < 0 || target >= items.length) return
    const boundaryConnectors = items.slice(1).map((item) => item.connector)
    const reordered = [...items]
    const [moved] = reordered.splice(index, 1)
    reordered.splice(target, 0, moved)
    onChange(
      reordered.map((item, current) =>
        current === 0
          ? { ...item, connector: '1' }
          : { ...item, connector: boundaryConnectors[current - 1] ?? '1' },
      ),
    )
  }

  function changeConnector(item: RuleItem, connector: string) {
    replaceItem(item.id, { ...item, connector })
  }

  function changeCondition(item: ComparisonItem, code: string) {
    const config = findConfig(meta, code)
    replaceItem(item.id, {
      ...item,
      condition: code,
      operator: operatorOptions(config)[0]?.value ?? '',
      value: '',
    })
  }

  function changeOperator(item: ComparisonItem, operator: string) {
    const value =
      !isSetComparison(operator) && item.value.includes(',') ? item.value.split(',')[0] : item.value
    replaceItem(item.id, { ...item, operator, value })
  }

  function changeValue(item: ComparisonItem, value: string) {
    replaceItem(item.id, { ...item, value })
  }

  function addComparison() {
    onChange([...items, emptyComparison('1')])
  }

  function addGroup() {
    onChange([...items, emptyGroup('1')])
  }

  return (
    <div className={`group-editor${depth > 0 ? ' nested' : ''}`}>
      {items.length === 0 && <p className="group-empty">该分组暂无条件，请添加条件或分组。</p>}
      {items.map((item, index) => {
        const itemError = errorLocation?.itemId === item.id
        return (
          <Fragment key={item.id}>
            {index > 0 && (
              <div className="connector-bar">
                <span className="connector-line" aria-hidden="true" />
                <div
                  className="connector-switch"
                  role="group"
                  aria-label={`第 ${index + 1} 项与上一项的关系`}
                >
                  {connectors.map((connector) => {
                    const active = item.connector === connector.value
                    return (
                      <button
                        key={connector.value}
                        type="button"
                        className={`connector-option${active ? ' active' : ''}`}
                        aria-pressed={active}
                        onClick={() => changeConnector(item, connector.value)}
                      >
                        {connector.label}
                      </button>
                    )
                  })}
                </div>
                <span className="connector-line" aria-hidden="true" />
              </div>
            )}
            {item.kind === 'group' ? (
              <section className={`group-block${itemError ? ' invalid' : ''}`} aria-label={`条件分组 ${index + 1}`}>
                <div className="group-head">
                  <div className="group-title">
                    <span className="group-icon">
                      <BracketsIcon size={14} />
                    </span>
                    <span>条件分组</span>
                    <span className="group-hint">括号内条件优先组合</span>
                  </div>
                  <RowActions
                    index={index}
                    total={items.length}
                    onMove={(delta) => moveItem(index, delta)}
                    onRemove={() => removeItem(index)}
                    removeLabel={`删除第 ${index + 1} 项分组`}
                  />
                </div>
                <GroupEditor
                  meta={meta}
                  items={item.items}
                  onChange={(children) => replaceItem(item.id, { ...item, items: children })}
                  errorLocation={errorLocation}
                  depth={depth + 1}
                  onRemove={() => removeItem(index)}
                />
              </section>
            ) : (
              <div className={`condition-row${itemError ? ' invalid' : ''}`}>
                <span className="row-index">{index + 1}</span>
                <div className="condition-fields">
                  <label
                    className={`field${itemError && errorLocation?.field === 'condition' ? ' has-error' : ''}`}
                  >
                    <span className="field-label">条件</span>
                    <select
                      aria-label={`条件 ${index + 1}`}
                      value={item.condition}
                      onChange={(event) => changeCondition(item, event.target.value)}
                    >
                      <option value="">请选择条件</option>
                      {meta.configList.map((config) => (
                        <option key={config.value} value={config.value}>
                          {config.label}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label
                    className={`field${itemError && errorLocation?.field === 'operator' ? ' has-error' : ''}`}
                  >
                    <span className="field-label">符号</span>
                    <select
                      aria-label={`符号 ${index + 1}`}
                      value={item.operator}
                      disabled={!item.condition}
                      onChange={(event) => changeOperator(item, event.target.value)}
                    >
                      {!item.condition && <option value="">先选择条件</option>}
                      {item.condition &&
                        operatorOptions(findConfig(meta, item.condition)).map((option) => (
                          <option key={option.value} value={option.value}>
                            {option.label}
                          </option>
                        ))}
                    </select>
                  </label>
                  <div
                    className={`field${itemError && errorLocation?.field === 'value' ? ' has-error' : ''}`}
                  >
                    <span className="field-label">右值</span>
                    <ValueControl
                      item={valueItem(findConfig(meta, item.condition))}
                      operator={item.operator}
                      value={item.value}
                      index={index}
                      onChange={(next) => changeValue(item, next)}
                    />
                  </div>
                </div>
                <RowActions
                  index={index}
                  total={items.length}
                  onMove={(delta) => moveItem(index, delta)}
                  onRemove={() => removeItem(index)}
                  removeLabel={`删除第 ${index + 1} 项`}
                />
              </div>
            )}
          </Fragment>
        )
      })}
      <div className="group-tools">
        <button type="button" className="add-button" onClick={addComparison}>
          <PlusIcon size={14} />
          添加条件
        </button>
        <button type="button" className="add-button" onClick={addGroup}>
          <FolderPlusIcon size={14} />
          添加分组
        </button>
      </div>
    </div>
  )
}

interface RowActionsProps {
  index: number
  total: number
  onMove: (delta: number) => void
  onRemove: () => void
  removeLabel: string
}

function RowActions({ index, total, onMove, onRemove, removeLabel }: RowActionsProps) {
  return (
    <div className="row-actions">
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
        <div className="value-options" role="group" aria-label={`右值 ${index + 1}`}>
          {item.enums.map((option) => {
            const active = selected.includes(option.value)
            return (
              <button
                key={option.value}
                type="button"
                className={`value-option${active ? ' active' : ''}`}
                aria-pressed={active}
                onClick={() => {
                  const next = active
                    ? selected.filter((entry) => entry !== option.value)
                    : [...selected, option.value]
                  onChange(
                    item.enums
                      .filter((entry) => next.includes(entry.value))
                      .map((entry) => entry.value)
                      .join(','),
                  )
                }}
              >
                {active && <CheckIcon size={12} />}
                {option.label}
              </button>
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

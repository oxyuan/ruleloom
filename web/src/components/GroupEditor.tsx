import { Fragment } from 'react'
import type { MetaItem, MetaPage } from '../types'
import {
  displayConfigLabel,
  emptyComparison,
  emptyGroup,
  findConfig,
  isSetComparison,
  logicalConnectors,
  operatorOptions,
  valueFormatError,
  valueItem,
  type ComparisonItem,
  type ErrorLocation,
  type RuleItem,
} from '../ruleModel'
import {
  ArrowDownIcon,
  ArrowUpIcon,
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
  pathPrefix?: string
  onRemove?: () => void
}

export function GroupEditor({
  meta,
  items,
  onChange,
  errorLocation,
  depth = 0,
  pathPrefix = '',
  onRemove,
}: Props) {
  const connectors = logicalConnectors(meta)
  const labelPrefix = pathPrefix ? `${pathPrefix} ` : ''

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
      !isSetComparison(meta, item.condition, operator) && item.value.includes(',')
        ? item.value.split(',')[0]
        : item.value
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
      {items.length === 0 && <p className="group-empty">暂无内容</p>}
      {items.map((item, index) => {
        const itemError = errorLocation?.itemId === item.id
        const valueError = item.kind === 'comparison' ? valueFormatError(meta, item) : null
        const childPrefix = labelPrefix ? `${labelPrefix}分组 ${index + 1}` : `分组 ${index + 1}`
        return (
          <Fragment key={item.id}>
            {index > 0 && (
              <div className="connector-bar">
                <div
                  className="connector-switch"
                  role="group"
                  aria-label={`${labelPrefix}第 ${index + 1} 项与上一项的关系`}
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
              </div>
            )}
            {item.kind === 'group' ? (
              <section
                className={`group-block${itemError ? ' invalid' : ''}`}
                aria-label={`${labelPrefix}条件分组 ${index + 1}`}
              >
                <div className="group-head">
                  <span className="group-label">分组</span>
                  <RowActions
                    index={index}
                    total={items.length}
                    labelPrefix={labelPrefix}
                    onMove={(delta) => moveItem(index, delta)}
                    onRemove={() => removeItem(index)}
                    removeLabel={`删除${labelPrefix}第 ${index + 1} 项分组`}
                  />
                </div>
                <GroupEditor
                  meta={meta}
                  items={item.items}
                  onChange={(children) => replaceItem(item.id, { ...item, items: children })}
                  errorLocation={errorLocation}
                  depth={depth + 1}
                  pathPrefix={childPrefix}
                  onRemove={() => removeItem(index)}
                />
              </section>
            ) : (
              <div className={`condition-row${itemError || valueError ? ' invalid' : ''}`}>
                <div className="condition-fields">
                  <div className={`field${itemError && errorLocation?.field === 'condition' ? ' has-error' : ''}`}>
                    <select
                      aria-label={`${labelPrefix}条件 ${index + 1}`}
                      value={item.condition}
                      onChange={(event) => changeCondition(item, event.target.value)}
                    >
                      <option value="">请选择条件</option>
                      {meta.configList.map((config) => (
                        <option key={config.value} value={config.value}>
                          {displayConfigLabel(config)}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className={`field${itemError && errorLocation?.field === 'operator' ? ' has-error' : ''}`}>
                    <select
                      aria-label={`${labelPrefix}符号 ${index + 1}`}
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
                  </div>
                  <div
                    className={`field${
                      (itemError && errorLocation?.field === 'value') || valueError ? ' has-error' : ''
                    }`}
                  >
                    <ValueControl
                      item={valueItem(findConfig(meta, item.condition))}
                      multiple={isSetComparison(meta, item.condition, item.operator)}
                      value={item.value}
                      index={index}
                      labelPrefix={labelPrefix}
                      onChange={(next) => changeValue(item, next)}
                    />
                    {valueError && <span className="field-error">{valueError}</span>}
                  </div>
                </div>
                <RowActions
                  index={index}
                  total={items.length}
                  labelPrefix={labelPrefix}
                  onMove={(delta) => moveItem(index, delta)}
                  onRemove={() => removeItem(index)}
                  removeLabel={`删除${labelPrefix}第 ${index + 1} 项`}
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
  labelPrefix: string
  onMove: (delta: number) => void
  onRemove: () => void
  removeLabel: string
}

function RowActions({ index, total, labelPrefix, onMove, onRemove, removeLabel }: RowActionsProps) {
  return (
    <div className="row-actions">
      <button
        type="button"
        className="icon-button"
        aria-label={`${labelPrefix}上移第 ${index + 1} 项`}
        title="上移"
        disabled={index === 0}
        onClick={() => onMove(-1)}
      >
        <ArrowUpIcon size={14} />
      </button>
      <button
        type="button"
        className="icon-button"
        aria-label={`${labelPrefix}下移第 ${index + 1} 项`}
        title="下移"
        disabled={index === total - 1}
        onClick={() => onMove(1)}
      >
        <ArrowDownIcon size={14} />
      </button>
      <button
        type="button"
        className="icon-button danger"
        aria-label={removeLabel}
        title="删除"
        onClick={onRemove}
      >
        <TrashIcon size={14} />
      </button>
    </div>
  )
}

interface ValueControlProps {
  item: MetaItem | undefined
  multiple: boolean
  value: string
  index: number
  labelPrefix: string
  onChange: (value: string) => void
}

function ValueControl({ item, multiple, value, index, labelPrefix, onChange }: ValueControlProps) {
  const valueLabel = `${labelPrefix}右值 ${index + 1}`
  if (!item) {
    return (
      <select aria-label={valueLabel} value="" disabled>
        <option value="">先选择条件</option>
      </select>
    )
  }

  if (item.component === 'select' && item.enums.length > 0) {
    if (multiple) {
      const selected = value ? value.split(',') : []
      return (
        <div className="value-options" role="group" aria-label={valueLabel}>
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
                {option.label}
              </button>
            )
          })}
        </div>
      )
    }
    return (
      <select aria-label={valueLabel} value={value} onChange={(event) => onChange(event.target.value)}>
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
        aria-label={valueLabel}
        type="date"
        value={value}
        onChange={(event) => onChange(event.target.value)}
      />
    )
  }

  return (
    <span className="input-with-unit">
      <input
        aria-label={valueLabel}
        type="text"
        inputMode="numeric"
        value={value}
        placeholder={multiple ? '逗号分隔多个值' : '请输入值'}
        onChange={(event) => onChange(event.target.value)}
      />
      {item.desc && <span className="unit">{item.desc}</span>}
    </span>
  )
}

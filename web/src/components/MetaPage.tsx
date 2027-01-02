import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { ApiError, errorMessage, fetchConfig, saveConfig } from '../api'
import {
  componentOptions,
  conditionFieldKey,
  defaultOperators,
  emptyConditionDraft,
  emptyOptionDraft,
  emptyScopeDraft,
  nextConditionCode,
  scopeConditionsKey,
  scopeNameKey,
  serverIssueErrors,
  snapshotOf,
  toConfigPayload,
  toScopeDrafts,
  validateConfig,
  type ConditionDraft,
  type ConfigErrors,
  type ScopeDraft,
} from '../ruleConfigModel'
import type {
  ComponentKind,
  ConfigIssue,
  MetaComponent,
  MetaResponse,
  RuleScopeConfig,
} from '../types'
import { AlertCircleIcon, ArrowDownIcon, ArrowUpIcon, PlusIcon, TrashIcon } from './icons'

interface Props {
  meta: MetaResponse
  onSaved: () => void
  onDirtyChange: (dirty: boolean) => void
}

function moveAt<T>(items: T[], index: number, delta: number): T[] {
  const target = index + delta
  if (target < 0 || target >= items.length) return items
  const next = [...items]
  const [moved] = next.splice(index, 1)
  next.splice(target, 0, moved)
  return next
}

export function MetaPage({ meta, onSaved, onDirtyChange }: Props) {
  const components = meta.components
  const codeLimit = meta.codeLimit
  const componentsRef = useRef(components)
  componentsRef.current = components
  const [configured, setConfigured] = useState(true)
  const [scopes, setScopes] = useState<ScopeDraft[]>([])
  const [baseline, setBaseline] = useState('')
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [saving, setSaving] = useState(false)
  const [submitted, setSubmitted] = useState(false)
  const [formError, setFormError] = useState('')
  const [serverIssues, setServerIssues] = useState<ConfigIssue[]>([])

  const load = useCallback(() => {
    setLoading(true)
    setLoadError('')
    fetchConfig()
      .then((config) => {
        const drafts = toScopeDrafts(config)
        const initial = drafts.length > 0 ? drafts : [emptyScopeDraft(componentsRef.current)]
        setScopes(initial)
        setBaseline(snapshotOf(initial))
        setConfigured(true)
        setSubmitted(false)
        setFormError('')
        setServerIssues([])
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 404) {
          const initial = [emptyScopeDraft(componentsRef.current)]
          setScopes(initial)
          setBaseline(snapshotOf(initial))
          setConfigured(false)
          setSubmitted(false)
          setFormError('')
          setServerIssues([])
          return
        }
        setLoadError(errorMessage(error))
      })
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const errors = useMemo<ConfigErrors>(
    () => ({ ...validateConfig(scopes, components, codeLimit), ...serverIssueErrors(scopes, serverIssues) }),
    [scopes, components, codeLimit, serverIssues],
  )
  const dirty = !loading && !loadError && snapshotOf(scopes) !== baseline

  useEffect(() => {
    onDirtyChange(dirty)
  }, [dirty, onDirtyChange])

  useEffect(() => () => onDirtyChange(false), [onDirtyChange])

  function change(next: ScopeDraft[]) {
    setScopes(next)
    setServerIssues([])
    setFormError('')
  }

  function handleReset() {
    const restored = toScopeDrafts(JSON.parse(baseline) as RuleScopeConfig[])
    change(restored)
    setSubmitted(false)
  }

  function addScope() {
    change([...scopes, emptyScopeDraft(components)])
  }

  function removeScope(scopeId: string) {
    if (scopes.length <= 1) return
    change(scopes.filter((scope) => scope.id !== scopeId))
  }

  function moveScope(index: number, delta: number) {
    change(moveAt(scopes, index, delta))
  }

  function updateScope(scopeId: string, updater: (scope: ScopeDraft) => ScopeDraft) {
    change(scopes.map((scope) => (scope.id === scopeId ? updater(scope) : scope)))
  }

  function addCondition(scopeId: string) {
    updateScope(scopeId, (scope) => ({
      ...scope,
      conditions: [...scope.conditions, emptyConditionDraft(components, nextConditionCode(scope.conditions, codeLimit))],
    }))
  }

  function updateCondition(scopeId: string, conditionId: string, next: ConditionDraft) {
    updateScope(scopeId, (scope) => ({
      ...scope,
      conditions: scope.conditions.map((condition) => (condition.id === conditionId ? next : condition)),
    }))
  }

  function moveCondition(scopeId: string, index: number, delta: number) {
    updateScope(scopeId, (scope) => ({ ...scope, conditions: moveAt(scope.conditions, index, delta) }))
  }

  function removeCondition(scopeId: string, conditionId: string) {
    updateScope(scopeId, (scope) => ({
      ...scope,
      conditions: scope.conditions.filter((condition) => condition.id !== conditionId),
    }))
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (saving || !dirty) return
    setSubmitted(true)
    setServerIssues([])
    setFormError('')
    if (Object.keys(validateConfig(scopes, components, codeLimit)).length > 0) {
      setFormError('请先修正配置中的错误')
      return
    }
    setSaving(true)
    try {
      const saved = await saveConfig(toConfigPayload(scopes))
      const normalized = toScopeDrafts(saved)
      setScopes(normalized)
      setBaseline(snapshotOf(normalized))
      setConfigured(true)
      setSubmitted(false)
      setServerIssues([])
      onSaved()
    } catch (error: unknown) {
      if (error instanceof ApiError && error.issues && error.issues.length > 0) {
        setServerIssues(error.issues)
        setSubmitted(true)
        setFormError(error.message)
      } else {
        setFormError(errorMessage(error))
      }
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="editor-page config-page">
      <div className="editor-toolbar">
        <span className="editor-context">规则元数据</span>
        <div className="editor-actions">
          {!loading && !loadError && (
            <>
              <button type="button" className="text-button" disabled={!dirty || saving} onClick={handleReset}>
                重置
              </button>
              <button
                type="submit"
                form="meta-form"
                className="primary-button"
                disabled={saving || !dirty}
                title={!dirty ? '当前没有未保存的修改' : undefined}
              >
                {saving ? '保存中…' : '保存配置'}
              </button>
            </>
          )}
        </div>
      </div>

      {loading ? (
        <p className="editor-loading">正在读取规则元数据…</p>
      ) : loadError ? (
        <div className="form-error" role="alert">
          <AlertCircleIcon size={15} />
          <span>{loadError}</span>
          <button type="button" className="text-button banner-action" onClick={load}>
            重试
          </button>
        </div>
      ) : (
        <form id="meta-form" className="editor-form" onSubmit={handleSubmit} noValidate>
          <div className="title-block">
            <h2 className="page-title">规则元数据</h2>
            <p className="page-desc">维护作用域与条件定义，保存后写入数据库并立即对所有规则与匹配流程生效。</p>
          </div>

          {formError && (
            <p className="form-error" role="alert">
              <AlertCircleIcon size={15} />
              {formError}
            </p>
          )}

          <div className="section-head">
            <h3>作用域与条件</h3>
            <span>{dirty ? '有未保存修改' : configured ? '已同步数据库' : '尚未配置'}</span>
          </div>

          {scopes.map((scope, scopeIndex) => {
            const nameError = submitted ? errors[scopeNameKey(scope.id)] : undefined
            const conditionsError = submitted ? errors[scopeConditionsKey(scope.id)] : undefined
            return (
              <section className="meta-scope" key={scope.id} aria-label={`作用域 ${scopeIndex + 1}`}>
                <div className="meta-scope-head">
                  <label className={`meta-scope-name${nameError ? ' has-error' : ''}`}>
                    <span className="field-label">作用域</span>
                    <input
                      type="text"
                      aria-label={`作用域 ${scopeIndex + 1} 名称`}
                      aria-invalid={nameError ? true : undefined}
                      value={scope.scope}
                      placeholder="如 order"
                      autoComplete="off"
                      onChange={(event) =>
                        updateScope(scope.id, (current) => ({ ...current, scope: event.target.value }))
                      }
                    />
                  </label>
                  <div className="meta-actions">
                    <button
                      type="button"
                      className="icon-button"
                      aria-label={`上移作用域 ${scopeIndex + 1}`}
                      title="上移"
                      disabled={scopeIndex === 0}
                      onClick={() => moveScope(scopeIndex, -1)}
                    >
                      <ArrowUpIcon size={14} />
                    </button>
                    <button
                      type="button"
                      className="icon-button"
                      aria-label={`下移作用域 ${scopeIndex + 1}`}
                      title="下移"
                      disabled={scopeIndex === scopes.length - 1}
                      onClick={() => moveScope(scopeIndex, 1)}
                    >
                      <ArrowDownIcon size={14} />
                    </button>
                    <button
                      type="button"
                      className="icon-button danger"
                      aria-label={`删除作用域 ${scopeIndex + 1}`}
                      title={scopes.length === 1 ? '至少保留一个作用域' : '删除'}
                      disabled={scopes.length === 1}
                      onClick={() => removeScope(scope.id)}
                    >
                      <TrashIcon size={14} />
                    </button>
                  </div>
                </div>
                {nameError && <span className="field-error">{nameError}</span>}

                <div className="meta-conditions">
                  {scope.conditions.length === 0 && <p className="meta-empty">暂无条件</p>}
                  {scope.conditions.map((condition, conditionIndex) => (
                    <ConditionEditor
                      key={condition.id}
                      condition={condition}
                      index={conditionIndex}
                      total={scope.conditions.length}
                      components={components}
                      codeLimit={codeLimit}
                      errors={errors}
                      showErrors={submitted}
                      onChange={(next) => updateCondition(scope.id, condition.id, next)}
                      onMove={(delta) => moveCondition(scope.id, conditionIndex, delta)}
                      onRemove={() => removeCondition(scope.id, condition.id)}
                    />
                  ))}
                </div>
                {conditionsError && <span className="field-error">{conditionsError}</span>}

                <div className="meta-tools">
                  <button type="button" className="add-button" onClick={() => addCondition(scope.id)}>
                    <PlusIcon size={14} />
                    添加条件
                  </button>
                </div>
              </section>
            )
          })}

          <div className="meta-tools">
            <button type="button" className="add-button" onClick={addScope}>
              <PlusIcon size={14} />
              添加作用域
            </button>
          </div>
        </form>
      )}
    </div>
  )
}

interface ConditionEditorProps {
  condition: ConditionDraft
  index: number
  total: number
  components: MetaComponent[]
  codeLimit: number
  errors: ConfigErrors
  showErrors: boolean
  onChange: (next: ConditionDraft) => void
  onMove: (delta: number) => void
  onRemove: () => void
}

function ConditionEditor({
  condition,
  index,
  total,
  components,
  codeLimit,
  errors,
  showErrors,
  onChange,
  onMove,
  onRemove,
}: ConditionEditorProps) {
  const position = index + 1
  const labelPrefix = `条件 ${position}`
  const codeError = showErrors ? errors[conditionFieldKey(condition.id, 'code')] : undefined
  const labelError = showErrors ? errors[conditionFieldKey(condition.id, 'label')] : undefined
  const componentError = showErrors ? errors[conditionFieldKey(condition.id, 'component')] : undefined
  const contextKeyError = showErrors ? errors[conditionFieldKey(condition.id, 'contextKey')] : undefined
  const aggregateError = showErrors ? errors[conditionFieldKey(condition.id, 'aggregate')] : undefined
  const operatorsError = showErrors ? errors[conditionFieldKey(condition.id, 'operators')] : undefined
  const optionsError = showErrors ? errors[conditionFieldKey(condition.id, 'options')] : undefined
  const unitError = showErrors ? errors[conditionFieldKey(condition.id, 'unit')] : undefined
  const sourcesError = showErrors ? errors[conditionFieldKey(condition.id, 'sources')] : undefined
  const operatorOptions = componentOptions(components, condition.component)
  const allowedOperatorValues = operatorOptions.map((operator) => operator.symbol)
  const activeComponent = components.find((item) => item.value === condition.component)
  const showsOptions = activeComponent?.requiresOptions ?? condition.component === 'select'
  const showsUnit = activeComponent?.supportsUnit ?? condition.component !== 'select'
  const showsSources = activeComponent?.supportsSources ?? true
  const aggregateOptions = activeComponent?.aggregates ?? []

  function changeComponent(next: ComponentKind) {
    const nextComponent = components.find((item) => item.value === next)
    const allowed = componentOptions(components, next).map((operator) => operator.symbol)
    const kept = condition.operators.filter((operator) => allowed.includes(operator))
    const nextAggregates = (nextComponent?.aggregates ?? []).map((item) => item.value)
    onChange({
      ...condition,
      component: next,
      operators: kept.length > 0 ? kept : defaultOperators(components, next),
      options:
        (nextComponent?.requiresOptions ?? next === 'select')
          ? condition.options.length > 0
            ? condition.options
            : [emptyOptionDraft()]
          : [],
      unit: (nextComponent?.supportsUnit ?? next !== 'select') ? condition.unit : '',
      aggregate: nextAggregates.includes(condition.aggregate) ? condition.aggregate : '',
      sources: (nextComponent?.supportsSources ?? true) ? condition.sources : '',
    })
  }

  function toggleOperator(value: string) {
    const selected = new Set(condition.operators)
    if (selected.has(value)) {
      selected.delete(value)
    } else {
      selected.add(value)
    }
    onChange({
      ...condition,
      operators: allowedOperatorValues.filter((operator) => selected.has(operator)),
    })
  }

  function updateOption(optionId: string, patch: { value?: string; label?: string }) {
    onChange({
      ...condition,
      options: condition.options.map((option) => (option.id === optionId ? { ...option, ...patch } : option)),
    })
  }

  function addOption() {
    onChange({ ...condition, options: [...condition.options, emptyOptionDraft()] })
  }

  function removeOption(optionId: string) {
    onChange({ ...condition, options: condition.options.filter((option) => option.id !== optionId) })
  }

  return (
    <article className="meta-condition" aria-label={labelPrefix}>
      <div className="meta-condition-head">
        <span className="meta-condition-title">{labelPrefix}</span>
        <div className="meta-actions">
          <button
            type="button"
            className="icon-button"
            aria-label={`上移${labelPrefix}`}
            title="上移"
            disabled={index === 0}
            onClick={() => onMove(-1)}
          >
            <ArrowUpIcon size={14} />
          </button>
          <button
            type="button"
            className="icon-button"
            aria-label={`下移${labelPrefix}`}
            title="下移"
            disabled={index === total - 1}
            onClick={() => onMove(1)}
          >
            <ArrowDownIcon size={14} />
          </button>
          <button
            type="button"
            className="icon-button danger"
            aria-label={`删除${labelPrefix}`}
            title="删除"
            onClick={onRemove}
          >
            <TrashIcon size={14} />
          </button>
        </div>
      </div>

      <div className="meta-grid">
        <label className={`meta-field${codeError ? ' has-error' : ''}`}>
          <span className="field-label">条件码</span>
          <input
            type="text"
            inputMode="numeric"
            aria-label={`${labelPrefix} 条件码`}
            aria-invalid={codeError ? true : undefined}
            value={condition.code}
            placeholder={`0-${codeLimit - 1}`}
            autoComplete="off"
            onChange={(event) => onChange({ ...condition, code: event.target.value })}
          />
          {codeError && <span className="field-error">{codeError}</span>}
        </label>

        <label className={`meta-field${labelError ? ' has-error' : ''}`}>
          <span className="field-label">名称</span>
          <input
            type="text"
            aria-label={`${labelPrefix} 名称`}
            aria-invalid={labelError ? true : undefined}
            value={condition.label}
            placeholder="如 标签"
            autoComplete="off"
            onChange={(event) => onChange({ ...condition, label: event.target.value })}
          />
          {labelError && <span className="field-error">{labelError}</span>}
        </label>

        <label className={`meta-field${componentError ? ' has-error' : ''}`}>
          <span className="field-label">控件</span>
          <select
            aria-label={`${labelPrefix} 控件`}
            aria-invalid={componentError ? true : undefined}
            value={condition.component}
            onChange={(event) => changeComponent(event.target.value as ComponentKind)}
          >
            {components.map((component) => (
              <option key={component.value} value={component.value}>
                {component.label}
              </option>
            ))}
          </select>
          {componentError && <span className="field-error">{componentError}</span>}
        </label>

        <label className={`meta-field${aggregateError ? ' has-error' : ''}`}>
          <span className="field-label">聚合</span>
          <select
            aria-label={`${labelPrefix} 聚合`}
            aria-invalid={aggregateError ? true : undefined}
            disabled={aggregateOptions.length === 0}
            value={condition.aggregate}
            onChange={(event) => onChange({ ...condition, aggregate: event.target.value })}
          >
            <option value="">原始值</option>
            {aggregateOptions.map((aggregate) => (
              <option key={aggregate.value} value={aggregate.value}>
                {aggregate.label}
              </option>
            ))}
          </select>
          {aggregateOptions.length === 0 && <span className="field-hint">当前控件不支持聚合</span>}
          {aggregateError && <span className="field-error">{aggregateError}</span>}
        </label>

        <label className={`meta-field${contextKeyError ? ' has-error' : ''}`}>
          <span className="field-label">数据字段</span>
          <input
            type="text"
            aria-label={`${labelPrefix} 数据字段`}
            aria-invalid={contextKeyError ? true : undefined}
            value={condition.contextKey}
            placeholder={condition.code.trim() ? `condition_${condition.code.trim()}` : '默认 condition_条件码'}
            autoComplete="off"
            onChange={(event) => onChange({ ...condition, contextKey: event.target.value })}
          />
          {contextKeyError && <span className="field-error">{contextKeyError}</span>}
        </label>
      </div>

      <div className={`meta-field${operatorsError ? ' has-error' : ''}`}>
        <span className="field-label">操作符</span>
        <div className="value-options" role="group" aria-label={`${labelPrefix} 操作符`}>
          {operatorOptions.map((operator) => {
            const active = condition.operators.includes(operator.symbol)
            return (
              <button
                key={operator.symbol}
                type="button"
                className={`value-option operator-option${active ? ' active' : ''}`}
                aria-pressed={active}
                onClick={() => toggleOperator(operator.symbol)}
              >
                {operator.label}
                <span className="operator-symbol">{operator.symbol}</span>
              </button>
            )
          })}
        </div>
        {operatorsError && <span className="field-error">{operatorsError}</span>}
      </div>

      {showsOptions ? (
        <div className={`meta-field${optionsError ? ' has-error' : ''}`}>
          <div className="option-head">
            <span className="field-label">选项</span>
            <button type="button" className="add-button" onClick={addOption}>
              <PlusIcon size={14} />
              添加选项
            </button>
          </div>
          {condition.options.length === 0 ? (
            <p className="meta-empty">暂无选项</p>
          ) : (
            <div className="option-list">
              {condition.options.map((option, optionIndex) => (
                <div className="option-row" key={option.id}>
                  <input
                    type="text"
                    aria-label={`${labelPrefix} 选项 ${optionIndex + 1} 编码`}
                    value={option.value}
                    placeholder="编码"
                    autoComplete="off"
                    onChange={(event) => updateOption(option.id, { value: event.target.value })}
                  />
                  <input
                    type="text"
                    aria-label={`${labelPrefix} 选项 ${optionIndex + 1} 名称`}
                    value={option.label}
                    placeholder="显示名称"
                    autoComplete="off"
                    onChange={(event) => updateOption(option.id, { label: event.target.value })}
                  />
                  <button
                    type="button"
                    className="icon-button danger"
                    aria-label={`删除${labelPrefix} 选项 ${optionIndex + 1}`}
                    title="删除选项"
                    onClick={() => removeOption(option.id)}
                  >
                    <TrashIcon size={14} />
                  </button>
                </div>
              ))}
            </div>
          )}
          {optionsError && <span className="field-error">{optionsError}</span>}
        </div>
      ) : showsUnit ? (
        <label className={`meta-field${unitError ? ' has-error' : ''}`}>
          <span className="field-label">单位</span>
          <input
            type="text"
            aria-label={`${labelPrefix} 单位`}
            aria-invalid={unitError ? true : undefined}
            value={condition.unit}
            placeholder={condition.component === 'datepicker' ? '如 年月日' : '如 分'}
            autoComplete="off"
            onChange={(event) => onChange({ ...condition, unit: event.target.value })}
          />
          {unitError && <span className="field-error">{unitError}</span>}
        </label>
      ) : null}

      {showsSources && (
        <label className={`meta-field${sourcesError ? ' has-error' : ''}`}>
          <span className="field-label">数据源</span>
          <input
            type="text"
            aria-label={`${labelPrefix} 数据源`}
            aria-invalid={sourcesError ? true : undefined}
            value={condition.sources}
            placeholder="多个用逗号分隔，可选"
            autoComplete="off"
            onChange={(event) => onChange({ ...condition, sources: event.target.value })}
          />
          {sourcesError && <span className="field-error">{sourcesError}</span>}
        </label>
      )}
    </article>
  )
}

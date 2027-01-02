import { useState } from 'react'
import type { FormEvent } from 'react'
import { createMatch, errorMessage } from '../api'
import { findScopeMeta } from '../ruleModel'
import type { MatchData, MatchField, MatchRecord, MetaResponse, RuleRecord } from '../types'
import { SelectMenu } from './SelectMenu'
import { AlertCircleIcon, PlayIcon } from './icons'

interface Props {
  meta: MetaResponse
  rules: RuleRecord[]
  rulesLoading: boolean
  rulesError: string
  onDone: (record: MatchRecord) => void
  onBack: () => void
  onCreateRule: () => void
}

type FieldValue = number[] | string

export function MatchCreatePage({
  meta,
  rules,
  rulesLoading,
  rulesError,
  onDone,
  onBack,
  onCreateRule,
}: Props) {
  const [ruleId, setRuleId] = useState('')
  const [values, setValues] = useState<Record<string, FieldValue>>({})
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const selectedRule = rules.find((rule) => String(rule.id) === ruleId)
  const scopeMeta = selectedRule ? findScopeMeta(meta, selectedRule.scope) : null
  const fields = scopeMeta?.dataFields ?? []
  const ruleOptions = rules.map((rule) => ({
    value: String(rule.id),
    label: rule.name,
    hint: `#${rule.id} · ${rule.scope} · v${rule.version}`,
  }))

  function handleRuleChange(next: string) {
    setRuleId(next)
    setValues({})
    setFieldErrors({})
    setFormError('')
  }

  function toggleOption(field: MatchField, optionValue: number) {
    const current = (values[field.key] as number[] | undefined) ?? []
    const next = current.includes(optionValue)
      ? current.filter((item) => item !== optionValue)
      : [...current, optionValue]
    const ordered = (field.options ?? [])
      .map((option) => Number(option.value))
      .filter((value) => next.includes(value))
    setValues({ ...values, [field.key]: ordered })
  }

  function setFieldValue(key: string, value: FieldValue) {
    setValues({ ...values, [key]: value })
    if (fieldErrors[key]) {
      const next = { ...fieldErrors }
      delete next[key]
      setFieldErrors(next)
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setFormError('')
    if (!selectedRule) {
      setFormError('请选择要执行的规则')
      return
    }
    if (!scopeMeta) {
      setFormError(`规则作用域「${selectedRule.scope}」不在当前规则元数据中`)
      return
    }
    const data: MatchData = {}
    const errors: Record<string, string> = {}
    for (const field of fields) {
      const value = values[field.key]
      if (field.component === 'select') {
        const selected = (value as number[] | undefined) ?? []
        if (selected.length > 0) data[field.key] = selected
        continue
      }
      const raw = typeof value === 'string' ? value.trim() : ''
      if (raw === '') continue
      if (field.component === 'input') {
        if (!/^-?\d+$/.test(raw)) {
          errors[field.key] = '请输入整数'
          continue
        }
        data[field.key] = Number(raw)
        continue
      }
      data[field.key] = raw
    }
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors)
      setFormError('请先修正匹配数据中的格式错误')
      return
    }
    setSubmitting(true)
    try {
      const record = await createMatch({ ruleId: Number(ruleId), data })
      onDone(record)
    } catch (error: unknown) {
      setFormError(errorMessage(error))
    } finally {
      setSubmitting(false)
    }
  }

  if (rulesLoading) {
    return (
      <div className="editor-page">
        <div className="editor-toolbar">
          <span className="editor-context">新建匹配</span>
        </div>
        <p className="editor-loading">正在读取规则…</p>
      </div>
    )
  }

  if (rulesError) {
    return (
      <div className="editor-page">
        <div className="editor-toolbar">
          <span className="editor-context">新建匹配</span>
          <button type="button" className="text-button" onClick={onBack}>
            返回匹配记录
          </button>
        </div>
        <p className="form-error" role="alert">
          <AlertCircleIcon size={15} />
          {rulesError}
        </p>
      </div>
    )
  }

  if (rules.length === 0) {
    return (
      <div className="page">
        <div className="page-head">
          <div>
            <h2 className="page-title">新建匹配</h2>
            <p className="page-desc">选择一条规则并提交待匹配的数据</p>
          </div>
        </div>
        <div className="empty-state">
          <h3>还没有可匹配的规则</h3>
          <p>先创建规则，再提交数据进行匹配。</p>
          <button type="button" className="primary-button" onClick={onCreateRule}>
            新建规则
          </button>
        </div>
      </div>
    )
  }

  return (
    <div className="editor-page">
      <div className="editor-toolbar">
        <span className="editor-context">新建匹配</span>
        <div className="editor-actions">
          <button type="button" className="text-button" onClick={onBack}>
            取消
          </button>
          <button type="submit" form="match-form" className="primary-button" disabled={submitting}>
            <PlayIcon size={13} />
            {submitting ? '匹配中…' : '执行匹配'}
          </button>
        </div>
      </div>

      <form id="match-form" className="editor-form" onSubmit={handleSubmit} noValidate>
        <div className="title-block">
          <h2 className="page-title">数据匹配</h2>
          <p className="page-desc">选择规则并填写待匹配的数据，空字段按缺失值处理。</p>
        </div>

        <section className="structure-section">
          <div className="section-head">
            <h3>匹配规则</h3>
            <span>从已保存规则中选择</span>
          </div>
          <SelectMenu
            ariaLabel="匹配规则"
            value={ruleId}
            options={ruleOptions}
            placeholder="请选择规则"
            onChange={handleRuleChange}
          />
          {selectedRule && (
            <p className="match-rule-preview">
              <span className="scope-badge">{selectedRule.scope}</span>
              <span className="scope-badge">v{selectedRule.version}</span>
              <span>{selectedRule.description}</span>
            </p>
          )}
        </section>

        <section className="structure-section">
          <div className="section-head">
            <h3>匹配数据</h3>
            <span>{selectedRule ? `按 ${selectedRule.scope} 的数据字段填写` : '选择规则后填写对应数据字段'}</span>
          </div>
          {!selectedRule ? (
            <p className="expr-empty">选择规则后填写对应的数据字段</p>
          ) : fields.length === 0 ? (
            <p className="expr-empty">当前规则作用域没有可填写的数据字段</p>
          ) : (
            <div className="match-fields">
              {fields.map((field) => {
                const error = fieldErrors[field.key]
                const value = values[field.key]
                return (
                  <div key={field.key} className={`match-field${error ? ' has-error' : ''}`}>
                    <span className="field-label">{field.label}</span>
                    {field.component === 'select' ? (
                      <div className="value-options" role="group" aria-label={field.label}>
                        {(field.options ?? []).map((option) => {
                          const optionValue = Number(option.value)
                          const active = ((value as number[] | undefined) ?? []).includes(optionValue)
                          return (
                            <button
                              key={option.value}
                              type="button"
                              className={`value-option${active ? ' active' : ''}`}
                              aria-pressed={active}
                              onClick={() => toggleOption(field, optionValue)}
                            >
                              {option.label}
                            </button>
                          )
                        })}
                      </div>
                    ) : field.component === 'datepicker' ? (
                      <input
                        aria-label={field.label}
                        type="date"
                        value={typeof value === 'string' ? value : ''}
                        onChange={(event) => setFieldValue(field.key, event.target.value)}
                      />
                    ) : (
                      <span className="input-with-unit">
                        <input
                          aria-label={field.label}
                          type="text"
                          inputMode="numeric"
                          placeholder="请输入整数"
                          value={typeof value === 'string' ? value : ''}
                          onChange={(event) => setFieldValue(field.key, event.target.value)}
                        />
                        {field.unit && <span className="unit">{field.unit}</span>}
                      </span>
                    )}
                    {error && <span className="field-error">{error}</span>}
                  </div>
                )
              })}
            </div>
          )}
        </section>

        {formError && (
          <p className="form-error" role="alert">
            <AlertCircleIcon size={15} />
            {formError}
          </p>
        )}
      </form>
    </div>
  )
}

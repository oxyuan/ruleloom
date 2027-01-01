import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import {
  ApiError,
  createRule,
  errorMessage,
  fetchRule,
  previewRule,
  updateRule,
} from '../api'
import {
  buildExpression,
  emptyComparison,
  formatTokenError,
  fromTokens,
  isComplete,
  locateTokenError,
  toTokens,
  type RuleItem,
} from '../ruleModel'
import type { MetaPage, RulePayload, RuleRecord } from '../types'
import { ConfirmDialog } from './ConfirmDialog'
import { GroupEditor } from './GroupEditor'
import { AlertCircleIcon, ArrowLeftIcon, CheckIcon, CopyIcon } from './icons'

interface Props {
  meta: MetaPage
  ruleId: number | null
  onSaved: (rule: RuleRecord, created: boolean) => void
  onBack: () => void
}

interface PreviewError {
  message: string
  tokenIndex?: number
}

function snapshotOf(name: string, items: RuleItem[]): string {
  return JSON.stringify({ name, tokens: toTokens(items) })
}

export function RuleEditorPage({ meta, ruleId, onSaved, onBack }: Props) {
  const [loading, setLoading] = useState(ruleId !== null)
  const [loadError, setLoadError] = useState('')
  const [name, setName] = useState('')
  const [nameError, setNameError] = useState('')
  const [items, setItems] = useState<RuleItem[]>(() => [emptyComparison()])
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')
  const [preview, setPreview] = useState('')
  const [previewError, setPreviewError] = useState<PreviewError | null>(null)
  const [previewing, setPreviewing] = useState(false)
  const [copied, setCopied] = useState(false)
  const [pendingLeave, setPendingLeave] = useState(false)
  const initialSnapshot = useRef('')

  useEffect(() => {
    if (ruleId === null) {
      initialSnapshot.current = snapshotOf('', items)
      setLoading(false)
      return
    }
    let active = true
    setLoading(true)
    setLoadError('')
    fetchRule(ruleId)
      .then((rule) => {
        if (!active) return
        const parsed = fromTokens(rule.tokens)
        if (!parsed || parsed.length === 0) {
          setLoadError('规则结构无法解析，无法进入编辑')
          setLoading(false)
          return
        }
        setName(rule.name)
        setItems(parsed)
        initialSnapshot.current = snapshotOf(rule.name, parsed)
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
  }, [ruleId])

  useEffect(() => {
    setPreview('')
    setPreviewError(null)
    if (!isComplete(items)) {
      setPreviewing(false)
      return
    }
    const controller = new AbortController()
    const tokens = toTokens(items)
    setPreviewing(true)
    const timer = window.setTimeout(() => {
      previewRule(tokens, controller.signal)
        .then((result) => {
          if (controller.signal.aborted) return
          setPreview(result.description)
          setPreviewError(null)
        })
        .catch((error: unknown) => {
          if (controller.signal.aborted) return
          setPreview('')
          setPreviewError({
            message: errorMessage(error),
            tokenIndex: error instanceof ApiError ? error.tokenIndex : undefined,
          })
        })
        .finally(() => {
          if (!controller.signal.aborted) setPreviewing(false)
        })
    }, 220)
    return () => {
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [items])

  const complete = isComplete(items)
  const expression = buildExpression(meta, items, previewError?.tokenIndex)
  const errorLocation = locateTokenError(items, previewError?.tokenIndex)
  const status = previewError ? 'error' : preview ? 'ok' : previewing || complete ? 'checking' : 'wait'
  const statusLabel = previewError ? '需修正' : preview ? '校验通过' : previewing || complete ? '校验中' : '待补全'
  const dirty = initialSnapshot.current !== '' && snapshotOf(name, items) !== initialSnapshot.current

  function leave() {
    if (dirty) {
      setPendingLeave(true)
      return
    }
    onBack()
  }

  function handleNameChange(value: string) {
    setName(value)
    if (nameError) setNameError('')
  }

  function copyText() {
    navigator.clipboard.writeText(preview).then(
      () => {
        setCopied(true)
        window.setTimeout(() => setCopied(false), 1500)
      },
      () => undefined,
    )
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setFormError('')
    const trimmedName = name.trim()
    if (!trimmedName) {
      setNameError('请输入规则名称')
      return
    }
    setNameError('')
    if (!isComplete(items)) {
      setFormError('请先补全规则中虚线的选择项')
      return
    }
    setSaving(true)
    try {
      const payload: RulePayload = { name: trimmedName, tokens: toTokens(items) }
      const saved = ruleId === null ? await createRule(payload) : await updateRule(ruleId, payload)
      onSaved(saved, ruleId === null)
    } catch (error: unknown) {
      if (error instanceof ApiError && error.status === 400) {
        setPreview('')
        setPreviewError({ message: error.message, tokenIndex: error.tokenIndex })
      } else {
        setFormError(errorMessage(error))
      }
    } finally {
      setSaving(false)
    }
  }

  const topbar = (
    <div className="editor-topbar">
      <button type="button" className="back-link" onClick={leave}>
        <ArrowLeftIcon size={15} />
        规则列表
      </button>
      <div className="editor-heading">
        <h2>{ruleId === null ? '新建规则' : `编辑规则 #${ruleId}`}</h2>
        <p className="muted">{ruleId === null ? '组合条件并保存为一条可复用规则' : '调整规则结构与名称后保存'}</p>
      </div>
    </div>
  )

  if (loading) {
    return (
      <div className="page">
        {topbar}
        <div className="card">
          <p className="empty-hint">正在读取规则…</p>
        </div>
      </div>
    )
  }

  if (loadError) {
    return (
      <div className="page">
        {topbar}
        <div className="card">
          <p className="form-error" role="alert">
            <AlertCircleIcon size={15} />
            {loadError}
          </p>
        </div>
      </div>
    )
  }

  return (
    <div className="page">
      {topbar}
      <form className="editor-grid" onSubmit={handleSubmit} noValidate>
        <section className="card editor-card">
          <label className={`field name-field${nameError ? ' has-error' : ''}`}>
            <span className="field-label">规则名称</span>
            <input
              aria-label="规则名称"
              aria-invalid={nameError ? true : undefined}
              type="text"
              value={name}
              autoComplete="off"
              placeholder="例如：加急订单处理"
              onChange={(event) => handleNameChange(event.target.value)}
            />
            {nameError && <span className="field-error">{nameError}</span>}
          </label>

          <div className="structure-head">
            <div>
              <h3>规则结构</h3>
              <p className="muted">“添加分组”等价于括号，组内条件优先组合；条件之间可选“且 / 或”</p>
            </div>
          </div>

          <GroupEditor
            meta={meta}
            items={items}
            onChange={setItems}
            errorLocation={errorLocation}
          />
        </section>

        <aside className="card preview-card">
          <div className="preview-head">
            <div>
              <h3>实时预览</h3>
              <p className="muted">根据当前结构实时校验</p>
            </div>
            <span className={`status-pill ${status}`}>
              <span className="status-dot" />
              {statusLabel}
            </span>
          </div>

          <div className="preview-flow">
            {expression.length === 0 ? (
              <span className="expr-empty">添加条件后在此展示表达式</span>
            ) : (
              expression.map((token) => (
                <span key={token.key} className={`expr-token kind-${token.kind} ${token.state}`}>
                  {token.text}
                </span>
              ))
            )}
          </div>

          <div className="preview-foot">
            {previewError ? (
              <span className="error-line">
                <AlertCircleIcon size={15} />
                {formatTokenError(previewError.message, previewError.tokenIndex)}
              </span>
            ) : preview ? (
              <div className="rule-text-block">
                <div className="preview-text-head">
                  <span className="preview-label">规则文本</span>
                  <button type="button" className="copy-button" onClick={copyText}>
                    {copied ? <CheckIcon size={12} /> : <CopyIcon size={12} />}
                    {copied ? '已复制' : '复制'}
                  </button>
                </div>
                <span className="rule-text">{preview}</span>
              </div>
            ) : previewing || complete ? (
              <span>正在校验规则…</span>
            ) : (
              <span>补全虚线占位项后自动生成规则文本</span>
            )}
          </div>

          {formError && (
            <p className="form-error" role="alert">
              <AlertCircleIcon size={15} />
              {formError}
            </p>
          )}

          <div className="editor-actions">
            <button type="submit" className="primary-button" disabled={saving}>
              {saving ? '保存中…' : ruleId === null ? '保存规则' : '更新规则'}
            </button>
            <button type="button" className="secondary-button" onClick={leave}>
              取消
            </button>
          </div>
        </aside>
      </form>
      {pendingLeave && (
        <ConfirmDialog
          title="放弃未保存的修改？"
          description="当前规则尚未保存，离开编辑页后修改将丢失。"
          confirmLabel="离开编辑页"
          cancelLabel="继续编辑"
          danger
          onConfirm={onBack}
          onCancel={() => setPendingLeave(false)}
        />
      )}
    </div>
  )
}

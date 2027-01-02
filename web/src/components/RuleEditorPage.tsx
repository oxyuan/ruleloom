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
  findScopeMeta,
  formatTokenError,
  fromExpression,
  hasValueFormatError,
  isComplete,
  locateExpressionError,
  toTokens,
  type RuleItem,
} from '../ruleModel'
import type { ExpressionLocation, MetaResponse, RulePayload, RuleRecord } from '../types'
import { ConfirmDialog } from './ConfirmDialog'
import { ExpressionFlow } from './ExpressionFlow'
import { GroupEditor } from './GroupEditor'
import { RuleVersionsDialog } from './RuleVersionsDialog'
import { SelectMenu } from './SelectMenu'
import { AlertCircleIcon } from './icons'

interface Props {
  meta: MetaResponse
  ruleId: number | null
  onSaved: (rule: RuleRecord, created: boolean) => void
  onBack: () => void
  onDirtyChange: (dirty: boolean) => void
}

interface PreviewError {
  message: string
  tokenIndex?: number
  location?: ExpressionLocation
}

function snapshotOf(name: string, items: RuleItem[], scope: string): string {
  return JSON.stringify({ name, scope, tokens: toTokens(items) })
}

export function RuleEditorPage({ meta, ruleId, onSaved, onBack, onDirtyChange }: Props) {
  const [loading, setLoading] = useState(ruleId !== null)
  const [loadError, setLoadError] = useState('')
  const [name, setName] = useState('')
  const [nameError, setNameError] = useState('')
  const [scope, setScope] = useState(() => meta.scopes[0]?.value ?? '')
  const [items, setItems] = useState<RuleItem[]>(() => [emptyComparison()])
  const [version, setVersion] = useState<number | null>(null)
  const [showVersions, setShowVersions] = useState(false)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')
  const [preview, setPreview] = useState('')
  const [previewError, setPreviewError] = useState<PreviewError | null>(null)
  const [previewing, setPreviewing] = useState(false)
  const [pendingLeave, setPendingLeave] = useState(false)
  const initialSnapshot = useRef('')

  useEffect(() => {
    if (ruleId === null) {
      initialSnapshot.current = snapshotOf('', items, scope)
      setLoading(false)
      return
    }
    let active = true
    setLoading(true)
    setLoadError('')
    fetchRule(ruleId)
      .then((rule) => {
        if (!active) return
        const parsed = fromExpression(rule.expression ?? [])
        if (parsed.length === 0) {
          setLoadError('规则结构无法解析，无法进入编辑')
          setLoading(false)
          return
        }
        const ruleScope = rule.scope || meta.scopes[0]?.value || ''
        setName(rule.name)
        setItems(parsed)
        setScope(ruleScope)
        setVersion(rule.version)
        initialSnapshot.current = snapshotOf(rule.name, parsed, ruleScope)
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

  const activeMeta = findScopeMeta(meta, scope)
  const complete = activeMeta ? isComplete(items) : false
  const localInvalid = activeMeta && complete ? hasValueFormatError(activeMeta, items) : false

  useEffect(() => {
    if (!activeMeta || !complete || localInvalid) {
      setPreview('')
      setPreviewError(null)
      setPreviewing(false)
      return
    }
    const controller = new AbortController()
    const tokens = toTokens(items)
    setPreviewing(true)
    const timer = window.setTimeout(() => {
      previewRule(scope, tokens, controller.signal)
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
            location: error instanceof ApiError ? error.location : undefined,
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
  }, [scope, activeMeta, items, complete, localInvalid])

  const expression = buildExpression(activeMeta, items, previewError?.tokenIndex)
  const errorLocation = locateExpressionError(items, previewError?.location)
  const checking = !localInvalid && (previewing || (complete && !preview && !previewError))
  const status = previewError || localInvalid ? 'error' : checking ? 'checking' : preview ? 'ok' : complete ? 'checking' : 'wait'
  const statusLabel = previewError || localInvalid ? '需修正' : checking ? '校验中' : preview ? '校验通过' : '待完善'
  const dirty = initialSnapshot.current !== '' && snapshotOf(name, items, scope) !== initialSnapshot.current

  useEffect(() => {
    onDirtyChange(dirty)
  }, [dirty, onDirtyChange])

  function leave() {
    if (dirty) {
      setPendingLeave(true)
      return
    }
    onBack()
  }

  function handleItemsChange(next: RuleItem[]) {
    setPreviewError(null)
    setFormError('')
    setItems(next)
  }

  function handleNameChange(value: string) {
    setName(value)
    if (nameError) setNameError('')
  }

  function handleScopeChange(next: string) {
    if (ruleId !== null || next === scope) return
    setScope(next)
    setItems([emptyComparison()])
    setPreview('')
    setPreviewError(null)
    setFormError('')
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
    if (!scope || !activeMeta) {
      setFormError('请选择规则作用域')
      return
    }
    if (!complete) {
      setFormError('请先补全规则中虚线的选择项')
      return
    }
    if (localInvalid) {
      setFormError('请先修正规则中的格式错误')
      return
    }
    setSaving(true)
    try {
      const payload: RulePayload = {
        name: trimmedName,
        scope,
        tokens: toTokens(items),
        ...(ruleId === null ? {} : { version: version ?? undefined }),
      }
      const saved = ruleId === null ? await createRule(payload) : await updateRule(ruleId, payload)
      onSaved(saved, ruleId === null)
    } catch (error: unknown) {
      if (error instanceof ApiError && error.status === 400) {
        setPreview('')
        setPreviewError({ message: error.message, tokenIndex: error.tokenIndex, location: error.location })
      } else {
        setFormError(errorMessage(error))
      }
    } finally {
      setSaving(false)
    }
  }

  const context = ruleId === null ? '新建规则' : version === null ? `编辑规则 #${ruleId}` : `编辑规则 #${ruleId} · v${version}`

  if (loading) {
    return (
      <div className="editor-page">
        <div className="editor-toolbar">
          <span className="editor-context">{context}</span>
        </div>
        <p className="editor-loading">正在读取规则…</p>
      </div>
    )
  }

  if (loadError) {
    return (
      <div className="editor-page">
        <div className="editor-toolbar">
          <span className="editor-context">{context}</span>
          <button type="button" className="text-button" onClick={onBack}>
            返回规则库
          </button>
        </div>
        <p className="form-error" role="alert">
          <AlertCircleIcon size={15} />
          {loadError}
        </p>
      </div>
    )
  }

  if (!activeMeta) {
    return (
      <div className="editor-page">
        <div className="editor-toolbar">
          <span className="editor-context">{context}</span>
          <button type="button" className="text-button" onClick={onBack}>
            返回规则库
          </button>
        </div>
        <p className="form-error" role="alert">
          <AlertCircleIcon size={15} />
          {scope ? `作用域「${scope}」不在当前规则元数据中` : '规则元数据中没有可用作用域'}
        </p>
      </div>
    )
  }

  return (
    <div className="editor-page">
      <div className="editor-toolbar">
        <span className="editor-context">{context}</span>
        <div className="editor-actions">
          {ruleId !== null && (
            <button type="button" className="text-button" onClick={() => setShowVersions(true)}>
              版本记录
            </button>
          )}
          <button type="button" className="text-button" onClick={leave}>
            取消
          </button>
          <button
            type="submit"
            form="rule-form"
            className="primary-button"
            disabled={saving || !complete || localInvalid}
            title={!complete ? '请先补全规则内容' : localInvalid ? '请先修正规则中的格式错误' : undefined}
          >
            {saving ? '保存中…' : ruleId === null ? '保存规则' : '更新规则'}
          </button>
        </div>
      </div>

      <form id="rule-form" className="editor-form" onSubmit={handleSubmit} noValidate>
        <div className="title-block">
          <input
            className="title-input"
            aria-label="规则名称"
            aria-invalid={nameError ? true : undefined}
            type="text"
            value={name}
            autoComplete="off"
            placeholder="未命名规则"
            onChange={(event) => handleNameChange(event.target.value)}
          />
          {nameError && <span className="field-error">{nameError}</span>}
        </div>

        <div className="scope-field">
          <span className="field-label">作用域</span>
          <SelectMenu
            ariaLabel="规则作用域"
            value={scope}
            options={meta.scopes.map((item) => ({ value: item.value, label: item.value }))}
            disabled={ruleId !== null}
            onChange={handleScopeChange}
          />
        </div>

        <section className="preview-surface" aria-label="实时预览">
          <div className="preview-head">
            <span className="preview-label">实时预览</span>
            <span className={`preview-status ${status}`}>
              <span className="status-dot" />
              {statusLabel}
            </span>
          </div>
          <ExpressionFlow tokens={expression} emptyText="添加条件后在此展示表达式" />
          {preview && !previewError && !checking && <p className="preview-summary">{preview}</p>}
          {previewError && (
            <span className="error-line">
              <AlertCircleIcon size={14} />
              {formatTokenError(previewError.message, previewError.tokenIndex)}
            </span>
          )}
        </section>

        <section className="structure-section">
          <div className="section-head">
            <h3>规则结构</h3>
            <span>分组自动添加括号</span>
          </div>
          <GroupEditor meta={activeMeta} items={items} onChange={handleItemsChange} errorLocation={errorLocation} />
        </section>

        {formError && (
          <p className="form-error" role="alert">
            <AlertCircleIcon size={15} />
            {formError}
          </p>
        )}
      </form>

      {showVersions && ruleId !== null && (
        <RuleVersionsDialog
          meta={meta}
          ruleId={ruleId}
          initialVersion={version ?? undefined}
          onClose={() => setShowVersions(false)}
        />
      )}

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

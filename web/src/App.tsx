import { useEffect, useState } from 'react'
import {
  ApiError,
  createRule,
  deleteRule,
  errorMessage,
  fetchMeta,
  fetchRules,
  previewRule,
  updateRule,
} from './api'
import { BuilderPanel } from './components/BuilderPanel'
import { RuleList } from './components/RuleList'
import { AlertCircleIcon, BrandIcon, CheckCircleIcon } from './components/icons'
import {
  emptyComparison,
  fromTokens,
  isComplete,
  toTokens,
  type BuilderPart,
} from './ruleModel'
import type { MetaPage, RulePayload, RuleRecord } from './types'

interface PreviewError {
  message: string
  tokenIndex?: number
}

export function App() {
  const [meta, setMeta] = useState<MetaPage | null>(null)
  const [metaError, setMetaError] = useState('')
  const [rules, setRules] = useState<RuleRecord[]>([])
  const [rulesError, setRulesError] = useState('')
  const [rulesLoading, setRulesLoading] = useState(true)
  const [name, setName] = useState('')
  const [nameError, setNameError] = useState('')
  const [parts, setParts] = useState<BuilderPart[]>(() => [emptyComparison()])
  const [editingId, setEditingId] = useState<number | null>(null)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')
  const [preview, setPreview] = useState('')
  const [previewError, setPreviewError] = useState<PreviewError | null>(null)
  const [previewPending, setPreviewPending] = useState(false)
  const [notice, setNotice] = useState('')

  useEffect(() => {
    let active = true
    fetchMeta()
      .then((page) => {
        if (!active) return
        setMeta(page)
        setMetaError('')
      })
      .catch((error: unknown) => {
        if (active) setMetaError(errorMessage(error))
      })
    fetchRules()
      .then((list) => {
        if (!active) return
        setRules(list)
        setRulesError('')
      })
      .catch((error: unknown) => {
        if (active) setRulesError(errorMessage(error))
      })
      .finally(() => {
        if (active) setRulesLoading(false)
      })
    return () => {
      active = false
    }
  }, [])

  useEffect(() => {
    if (!meta) return
    setPreview('')
    setPreviewError(null)
    if (!isComplete(parts)) {
      setPreviewPending(false)
      return
    }
    const controller = new AbortController()
    const tokens = toTokens(parts)
    setPreviewPending(true)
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
          if (!controller.signal.aborted) setPreviewPending(false)
        })
    }, 220)
    return () => {
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [meta, parts])

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(''), 3600)
    return () => window.clearTimeout(timer)
  }, [notice])

  function resetBuilder() {
    setName('')
    setNameError('')
    setParts([emptyComparison()])
    setEditingId(null)
    setFormError('')
    setPreview('')
    setPreviewError(null)
    setPreviewPending(false)
  }

  function handleNameChange(value: string) {
    setName(value)
    if (nameError) setNameError('')
  }

  function handleReset() {
    resetBuilder()
    setNotice('')
  }

  async function handleSave() {
    setFormError('')
    setNotice('')
    const trimmedName = name.trim()
    if (!trimmedName) {
      setNameError('请输入规则名称')
      return
    }
    setNameError('')
    if (!isComplete(parts)) {
      setFormError('请先补全规则中的占位项，虚线标记处仍需选择或填写')
      return
    }
    setSaving(true)
    try {
      const payload: RulePayload = { name: trimmedName, tokens: toTokens(parts) }
      if (editingId === null) {
        const created = await createRule(payload)
        setRules((current) => [created, ...current])
        setNotice(`规则「${created.name}」已保存`)
      } else {
        const updated = await updateRule(editingId, payload)
        setRules((current) => current.map((rule) => (rule.id === updated.id ? updated : rule)))
        setNotice(`规则「${updated.name}」已更新`)
      }
      resetBuilder()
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

  function startEdit(rule: RuleRecord) {
    const parsed = fromTokens(rule.tokens)
    if (!parsed || parsed.length === 0) {
      setRulesError(`规则 #${rule.id} 的结构无法解析`)
      return
    }
    setEditingId(rule.id)
    setName(rule.name)
    setNameError('')
    setParts(parsed)
    setFormError('')
    setPreview('')
    setPreviewError(null)
    setRulesError('')
    setNotice('')
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  function cancelEdit() {
    resetBuilder()
    setNotice('')
  }

  async function handleDelete(rule: RuleRecord) {
    if (!window.confirm(`确定删除规则「${rule.name}」？`)) return
    setRulesError('')
    setNotice('')
    try {
      await deleteRule(rule.id)
      setRules((current) => current.filter((item) => item.id !== rule.id))
      if (editingId === rule.id) {
        resetBuilder()
      }
      setNotice(`规则「${rule.name}」已删除`)
    } catch (error: unknown) {
      setRulesError(errorMessage(error))
    }
  }

  return (
    <div className="app-shell">
      <header className="app-header">
        <div className="brand">
          <span className="brand-mark" aria-hidden="true">
            <BrandIcon size={22} />
          </span>
          <div>
            <h1>RuleLoom</h1>
            <p className="subtitle">可视化编排规则，实时校验并保存到本地规则库</p>
          </div>
        </div>
        <span className="engine-badge">
          <span className="engine-dot" />
          RuleForge 引擎 · 本地 SQLite
        </span>
      </header>

      {notice && (
        <div className="toast" role="status">
          <span className="toast-icon">
            <CheckCircleIcon size={17} />
          </span>
          {notice}
        </div>
      )}

      {metaError && (
        <p className="error-banner" role="alert">
          <AlertCircleIcon size={16} />
          加载规则元数据失败：{metaError}
        </p>
      )}

      <main className="workspace">
        {meta ? (
          <BuilderPanel
            meta={meta}
            name={name}
            nameError={nameError}
            onNameChange={handleNameChange}
            parts={parts}
            onPartsChange={setParts}
            editingId={editingId}
            saving={saving}
            previewing={previewPending}
            formError={formError}
            preview={preview}
            previewError={previewError}
            onSave={handleSave}
            onCancelEdit={cancelEdit}
            onReset={handleReset}
          />
        ) : (
          !metaError && (
            <section className="card">
              <p className="empty-hint">正在加载规则元数据…</p>
            </section>
          )
        )}
        <RuleList
          rules={rules}
          loading={rulesLoading}
          error={rulesError}
          meta={meta}
          editingId={editingId}
          onEdit={startEdit}
          onDelete={handleDelete}
        />
      </main>
    </div>
  )
}

import { useEffect, useState } from 'react'
import { deleteRule, errorMessage, fetchMeta, fetchRules } from './api'
import { ConfirmDialog } from './components/ConfirmDialog'
import { RuleEditorPage } from './components/RuleEditorPage'
import { RuleListPage } from './components/RuleListPage'
import { AlertCircleIcon, BrandIcon, CheckCircleIcon } from './components/icons'
import type { MetaPage, RuleRecord } from './types'

type Route =
  | { name: 'list' }
  | { name: 'create' }
  | { name: 'edit'; id: number }
  | { name: 'notfound' }

function parseRoute(pathname: string): Route {
  const path = pathname.replace(/\/+$/, '') || '/'
  if (path === '/') return { name: 'list' }
  if (path === '/new') return { name: 'create' }
  const match = /^\/rules\/(\d+)\/edit$/.exec(path)
  if (match) {
    const id = Number(match[1])
    if (Number.isInteger(id) && id > 0) return { name: 'edit', id }
  }
  return { name: 'notfound' }
}

export function App() {
  const [path, setPath] = useState(() => window.location.pathname)
  const [meta, setMeta] = useState<MetaPage | null>(null)
  const [metaError, setMetaError] = useState('')
  const [rules, setRules] = useState<RuleRecord[]>([])
  const [rulesError, setRulesError] = useState('')
  const [rulesLoading, setRulesLoading] = useState(true)
  const [notice, setNotice] = useState('')
  const [pendingDelete, setPendingDelete] = useState<RuleRecord | null>(null)
  const [deleting, setDeleting] = useState(false)

  useEffect(() => {
    const onPopState = () => setPath(window.location.pathname)
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  }, [])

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
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(''), 3600)
    return () => window.clearTimeout(timer)
  }, [notice])

  function navigate(to: string, replace = false) {
    if (replace) {
      window.history.replaceState({}, '', to)
    } else {
      window.history.pushState({}, '', to)
    }
    setPath(to)
    window.scrollTo({ top: 0 })
  }

  function handleSaved(rule: RuleRecord, created: boolean) {
    setRules((current) =>
      created ? [rule, ...current] : current.map((item) => (item.id === rule.id ? rule : item)),
    )
    setNotice(created ? `规则「${rule.name}」已保存` : `规则「${rule.name}」已更新`)
    navigate('/', true)
  }

  async function confirmDelete() {
    if (!pendingDelete) return
    const rule = pendingDelete
    setDeleting(true)
    setRulesError('')
    setNotice('')
    try {
      await deleteRule(rule.id)
      setRules((current) => current.filter((item) => item.id !== rule.id))
      setPendingDelete(null)
      setNotice(`规则「${rule.name}」已删除`)
    } catch (error: unknown) {
      setRulesError(errorMessage(error))
      setPendingDelete(null)
    } finally {
      setDeleting(false)
    }
  }

  const route = parseRoute(path)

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

      <main>
        {route.name === 'list' && (
          <RuleListPage
            rules={rules}
            loading={rulesLoading}
            error={rulesError}
            onCreate={() => navigate('/new')}
            onEdit={(rule) => navigate(`/rules/${rule.id}/edit`)}
            onDelete={setPendingDelete}
          />
        )}
        {route.name === 'create' &&
          (meta ? (
            <RuleEditorPage
              key="create"
              meta={meta}
              ruleId={null}
              onSaved={handleSaved}
              onBack={() => navigate('/', true)}
            />
          ) : (
            <div className="card">
              <p className="empty-hint">{metaError ? '规则元数据不可用，无法创建规则。' : '正在加载规则元数据…'}</p>
            </div>
          ))}
        {route.name === 'edit' &&
          (meta ? (
            <RuleEditorPage
              key={`edit-${route.id}`}
              meta={meta}
              ruleId={route.id}
              onSaved={handleSaved}
              onBack={() => navigate('/', true)}
            />
          ) : (
            <div className="card">
              <p className="empty-hint">{metaError ? '规则元数据不可用，无法编辑规则。' : '正在加载规则元数据…'}</p>
            </div>
          ))}
        {route.name === 'notfound' && (
          <div className="card notfound-card">
            <h2>页面不存在</h2>
            <p className="muted">当前地址没有对应的页面。</p>
            <button type="button" className="secondary-button" onClick={() => navigate('/', true)}>
              返回规则列表
            </button>
          </div>
        )}
      </main>
      {pendingDelete && (
        <ConfirmDialog
          title="删除规则"
          description={`确定删除规则「${pendingDelete.name}」？删除后无法恢复。`}
          confirmLabel="删除"
          danger
          busy={deleting}
          onConfirm={confirmDelete}
          onCancel={() => {
            if (!deleting) setPendingDelete(null)
          }}
        />
      )}
    </div>
  )
}

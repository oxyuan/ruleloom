import { useCallback, useEffect, useRef, useState } from 'react'
import { deleteRule, errorMessage, fetchMatches, fetchMeta, fetchRules } from './api'
import { MetaPage } from './components/MetaPage'
import { ConfirmDialog } from './components/ConfirmDialog'
import { MatchCreatePage } from './components/MatchCreatePage'
import { MatchDetailPage } from './components/MatchDetailPage'
import { MatchListPage } from './components/MatchListPage'
import { RuleEditorPage } from './components/RuleEditorPage'
import { RuleListPage } from './components/RuleListPage'
import { AlertCircleIcon, BrandIcon, CheckCircleIcon } from './components/icons'
import type { MatchRecord, MetaResponse, RuleRecord } from './types'

type Route =
  | { name: 'list' }
  | { name: 'create' }
  | { name: 'edit'; id: number }
  | { name: 'matches' }
  | { name: 'matchCreate' }
  | { name: 'matchDetail'; id: number }
  | { name: 'meta' }
  | { name: 'notfound' }

function parseRoute(pathname: string): Route {
  const path = pathname.replace(/\/+$/, '') || '/'
  if (path === '/') return { name: 'list' }
  if (path === '/new') return { name: 'create' }
  if (path === '/matches') return { name: 'matches' }
  if (path === '/matches/new') return { name: 'matchCreate' }
  if (path === '/meta') return { name: 'meta' }
  const match = /^\/rules\/(\d+)\/edit$/.exec(path)
  if (match) {
    const id = Number(match[1])
    if (Number.isInteger(id) && id > 0) return { name: 'edit', id }
  }
  const matchDetail = /^\/matches\/(\d+)$/.exec(path)
  if (matchDetail) {
    const id = Number(matchDetail[1])
    if (Number.isInteger(id) && id > 0) return { name: 'matchDetail', id }
  }
  return { name: 'notfound' }
}

export function App() {
  const [path, setPath] = useState(() => window.location.pathname)
  const [meta, setMeta] = useState<MetaResponse | null>(null)
  const [metaError, setMetaError] = useState('')
  const [rules, setRules] = useState<RuleRecord[]>([])
  const [rulesError, setRulesError] = useState('')
  const [rulesLoading, setRulesLoading] = useState(true)
  const [matches, setMatches] = useState<MatchRecord[]>([])
  const [matchesError, setMatchesError] = useState('')
  const [matchesLoading, setMatchesLoading] = useState(true)
  const [matchQuery, setMatchQuery] = useState('')
  const [notice, setNotice] = useState('')
  const [pendingDelete, setPendingDelete] = useState<RuleRecord | null>(null)
  const [deleting, setDeleting] = useState(false)
  const [editorDirty, setEditorDirty] = useState(false)
  const [pendingPath, setPendingPath] = useState<string | null>(null)
  const [listQuery, setListQuery] = useState('')
  const dirtyRef = useRef(false)
  const pathRef = useRef(path)

  const loadMeta = useCallback(() => {
    setMetaError('')
    fetchMeta()
      .then((page) => {
        setMeta(page)
        setMetaError('')
      })
      .catch((error: unknown) => setMetaError(errorMessage(error)))
  }, [])

  const loadRules = useCallback(() => {
    setRulesLoading(true)
    setRulesError('')
    fetchRules()
      .then((list) => {
        setRules(list)
        setRulesError('')
      })
      .catch((error: unknown) => setRulesError(errorMessage(error)))
      .finally(() => setRulesLoading(false))
  }, [])

  const loadMatches = useCallback(() => {
    setMatchesLoading(true)
    setMatchesError('')
    fetchMatches()
      .then((list) => {
        setMatches(list)
        setMatchesError('')
      })
      .catch((error: unknown) => setMatchesError(errorMessage(error)))
      .finally(() => setMatchesLoading(false))
  }, [])

  useEffect(() => {
    loadMeta()
    loadRules()
    loadMatches()
  }, [loadMeta, loadRules, loadMatches])

  useEffect(() => {
    dirtyRef.current = editorDirty
  }, [editorDirty])

  useEffect(() => {
    pathRef.current = path
  }, [path])

  useEffect(() => {
    const onPopState = () => {
      const target = window.location.pathname
      if (dirtyRef.current && target !== pathRef.current) {
        window.history.pushState({}, '', pathRef.current)
        setPendingPath(target)
        return
      }
      setPath(target)
    }
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  }, [])

  useEffect(() => {
    if (!editorDirty) return
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [editorDirty])

  useEffect(() => {
    setEditorDirty(false)
  }, [path])

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(''), 3200)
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

  function requestNavigate(to: string) {
    if (editorDirty) {
      setPendingPath(to)
      return
    }
    navigate(to)
  }

  function confirmPendingPath() {
    const target = pendingPath
    setPendingPath(null)
    setEditorDirty(false)
    if (target) navigate(target)
  }

  function handleSaved(rule: RuleRecord, created: boolean) {
    setRules((current) =>
      created ? [rule, ...current] : current.map((item) => (item.id === rule.id ? rule : item)),
    )
    setNotice(created ? `规则「${rule.name}」已保存` : `规则「${rule.name}」已更新`)
    navigate('/', true)
  }

  function handleMatchDone(record: MatchRecord) {
    setMatches((current) => [record, ...current.filter((item) => item.id !== record.id)])
    setNotice(`已对规则「${record.ruleName}」执行匹配`)
    navigate(`/matches/${record.id}`)
  }

  function handleConfigSaved() {
    setNotice('规则元数据已保存')
    loadMeta()
    loadRules()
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
    <div className="site">
      <header className="site-header">
        <div className="site-inner">
          <a
            href="/"
            className="wordmark"
            onClick={(event) => {
              if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
              event.preventDefault()
              requestNavigate('/')
            }}
          >
            <span className="wordmark-mark" aria-hidden="true">
              <BrandIcon size={14} />
            </span>
            RuleLoom
          </a>
          <nav className="site-nav" aria-label="主导航">
            <a
              href="/"
              className={route.name === 'list' || route.name === 'create' || route.name === 'edit' ? 'active' : ''}
              onClick={(event) => {
                if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
                event.preventDefault()
                requestNavigate('/')
              }}
            >
              规则库
            </a>
            <a
              href="/matches"
              className={
                route.name === 'matches' || route.name === 'matchCreate' || route.name === 'matchDetail'
                  ? 'active'
                  : ''
              }
              onClick={(event) => {
                if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
                event.preventDefault()
                requestNavigate('/matches')
              }}
            >
              匹配记录
            </a>
            <a
              href="/meta"
              className={route.name === 'meta' ? 'active' : ''}
              onClick={(event) => {
                if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return
                event.preventDefault()
                requestNavigate('/meta')
              }}
            >
              元数据
            </a>
          </nav>
        </div>
      </header>

      <main className="site-main">
        {notice && (
          <div className="toast" role="status">
            <span className="toast-icon">
              <CheckCircleIcon size={16} />
            </span>
            {notice}
          </div>
        )}

        {metaError && (
          <p className="error-banner" role="alert">
            <AlertCircleIcon size={16} />
            <span>加载规则元数据失败：{metaError}</span>
            <button type="button" className="text-button banner-action" onClick={loadMeta}>
              重试
            </button>
          </p>
        )}

        {route.name === 'list' && (
          <RuleListPage
            meta={meta}
            rules={rules}
            loading={rulesLoading}
            error={rulesError}
            query={listQuery}
            onQueryChange={setListQuery}
            onCreate={() => navigate('/new')}
            onEdit={(rule) => navigate(`/rules/${rule.id}/edit`)}
            onDelete={setPendingDelete}
            onRetry={loadRules}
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
              onDirtyChange={setEditorDirty}
            />
          ) : (
            <p className="editor-loading">
              {metaError ? '规则元数据不可用，无法创建规则。' : '正在加载规则元数据…'}
            </p>
          ))}
        {route.name === 'edit' &&
          (meta ? (
            <RuleEditorPage
              key={`edit-${route.id}`}
              meta={meta}
              ruleId={route.id}
              onSaved={handleSaved}
              onBack={() => navigate('/', true)}
              onDirtyChange={setEditorDirty}
            />
          ) : (
            <p className="editor-loading">
              {metaError ? '规则元数据不可用，无法编辑规则。' : '正在加载规则元数据…'}
            </p>
          ))}
        {route.name === 'matches' && (
          <MatchListPage
            meta={meta}
            matches={matches}
            loading={matchesLoading}
            error={matchesError}
            query={matchQuery}
            onQueryChange={setMatchQuery}
            onCreate={() => navigate('/matches/new')}
            onOpen={(record) => navigate(`/matches/${record.id}`)}
            onRetry={loadMatches}
          />
        )}
        {route.name === 'matchCreate' &&
          (meta ? (
            <MatchCreatePage
              meta={meta}
              rules={rules}
              rulesLoading={rulesLoading}
              rulesError={rulesError}
              onDone={handleMatchDone}
              onBack={() => navigate('/matches')}
              onCreateRule={() => navigate('/new')}
            />
          ) : (
            <p className="editor-loading">
              {metaError ? '规则元数据不可用，无法执行匹配。' : '正在加载规则元数据…'}
            </p>
          ))}
        {route.name === 'matchDetail' && (
          <MatchDetailPage
            key={`match-${route.id}`}
            id={route.id}
            meta={meta}
            onBack={() => navigate('/matches')}
          />
        )}
        {route.name === 'meta' &&
          (meta ? (
            <MetaPage
              key="meta"
              meta={meta}
              onSaved={handleConfigSaved}
              onDirtyChange={setEditorDirty}
            />
          ) : (
            <p className="editor-loading">
              {metaError ? '规则元数据不可用，无法编辑。' : '正在加载规则元数据…'}
            </p>
          ))}
        {route.name === 'notfound' && (
          <div className="notfound">
            <h2>页面不存在</h2>
            <p>当前地址没有对应的页面。</p>
            <button type="button" className="text-button" onClick={() => navigate('/', true)}>
              返回规则库
            </button>
          </div>
        )}
      </main>

      {pendingDelete && (
        <ConfirmDialog
          title="删除规则"
          description={`确定删除规则「${pendingDelete.name}」？规则将从规则库移除，历史匹配记录与版本快照仍会保留。`}
          confirmLabel="删除"
          danger
          busy={deleting}
          onConfirm={confirmDelete}
          onCancel={() => {
            if (!deleting) setPendingDelete(null)
          }}
        />
      )}
      {pendingPath && (
        <ConfirmDialog
          title="放弃未保存的修改？"
          description="当前页面存在未保存的修改，离开后修改将丢失。"
          confirmLabel="离开页面"
          cancelLabel="继续编辑"
          danger
          onConfirm={confirmPendingPath}
          onCancel={() => setPendingPath(null)}
        />
      )}
    </div>
  )
}

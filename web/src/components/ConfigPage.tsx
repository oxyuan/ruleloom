import { useCallback, useEffect, useState } from 'react'
import { errorMessage, fetchConfig, saveConfig } from '../api'
import { AlertCircleIcon } from './icons'

interface Props {
  onSaved: () => void
}

function formatConfig(value: unknown): string {
  return `${JSON.stringify(value, null, 2)}\n`
}

export function ConfigPage({ onSaved }: Props) {
  const [text, setText] = useState('')
  const [baseline, setBaseline] = useState('')
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState('')

  const load = useCallback(() => {
    setLoading(true)
    setLoadError('')
    fetchConfig()
      .then((config) => {
        const formatted = formatConfig(config)
        setText(formatted)
        setBaseline(formatted)
        setSaveError('')
      })
      .catch((error: unknown) => setLoadError(errorMessage(error)))
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    load()
  }, [load])

  async function handleSave() {
    setSaving(true)
    setSaveError('')
    try {
      const saved = await saveConfig(text)
      const formatted = formatConfig(saved)
      setText(formatted)
      setBaseline(formatted)
      onSaved()
    } catch (error: unknown) {
      setSaveError(errorMessage(error))
    } finally {
      setSaving(false)
    }
  }

  const dirty = !loading && text !== baseline

  return (
    <div className="editor-page config-page">
      <div className="editor-toolbar">
        <span className="editor-context">规则配置</span>
        <div className="editor-actions">
          <button
            type="button"
            className="text-button"
            disabled={!dirty || saving}
            onClick={() => {
              setText(baseline)
              setSaveError('')
            }}
          >
            重置
          </button>
          <button type="button" className="primary-button" disabled={loading || saving || !dirty} onClick={handleSave}>
            {saving ? '保存中…' : '保存配置'}
          </button>
        </div>
      </div>

      {loading ? (
        <p className="editor-loading">正在读取规则配置…</p>
      ) : loadError ? (
        <div className="form-error" role="alert">
          <AlertCircleIcon size={15} />
          <span>{loadError}</span>
          <button type="button" className="text-button banner-action" onClick={load}>
            重试
          </button>
        </div>
      ) : (
        <>
          <div className="title-block">
            <h2 className="page-title">规则配置</h2>
            <p className="page-desc">维护作用域与条件 JSON，保存后写入数据库并立即对所有规则与匹配流程生效。</p>
          </div>

          <section className="structure-section">
            <div className="section-head">
              <h3>规则集 JSON</h3>
              <span>{dirty ? '有未保存修改' : '已同步数据库'}</span>
            </div>
            <textarea
              className="config-textarea"
              aria-label="规则集配置 JSON"
              spellCheck={false}
              value={text}
              onChange={(event) => {
                setText(event.target.value)
                if (saveError) setSaveError('')
              }}
            />
            <p className="config-hint">
              配置为作用域数组，每项包含 scope 与 conditions；字段定义见 README 的规则集配置说明。
            </p>
          </section>

          {saveError && (
            <p className="form-error" role="alert">
              <AlertCircleIcon size={15} />
              {saveError}
            </p>
          )}
        </>
      )}
    </div>
  )
}

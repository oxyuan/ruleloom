import type { ComponentKind, ConfigIssue, MetaComponent, MetaOperator, RuleConditionConfig, RuleScopeConfig } from './types'

export interface OptionDraft {
  id: string
  value: string
  label: string
}

export interface ConditionDraft {
  id: string
  code: string
  label: string
  component: ComponentKind
  operators: string[]
  options: OptionDraft[]
  unit: string
  contextKey: string
  aggregate: string
  sources: string
}

export interface ScopeDraft {
  id: string
  scope: string
  conditions: ConditionDraft[]
}

export interface ConfigErrors {
  [key: string]: string
}

let seed = 0

function newId(): string {
  seed += 1
  return `config-${seed}`
}

export function scopeNameKey(scopeId: string): string {
  return `scope:${scopeId}`
}

export function scopeConditionsKey(scopeId: string): string {
  return `scope-conditions:${scopeId}`
}

export function conditionFieldKey(conditionId: string, field: string): string {
  return `condition:${conditionId}:${field}`
}

export function emptyOptionDraft(): OptionDraft {
  return { id: newId(), value: '', label: '' }
}

export function componentOptions(components: MetaComponent[], component: ComponentKind): MetaOperator[] {
  return components.find((item) => item.value === component)?.operators ?? []
}

export function defaultOperators(components: MetaComponent[], component: ComponentKind): string[] {
  const componentMeta = components.find((item) => item.value === component)
  const allowed = (componentMeta?.operators ?? []).map((item) => item.symbol)
  const defaults = (componentMeta?.defaultOperators ?? []).filter((value) => allowed.includes(value))
  return defaults.length > 0 ? defaults : allowed
}

export function nextConditionCode(conditions: ConditionDraft[], codeLimit: number): string {
  const used = new Set<number>()
  for (const condition of conditions) {
    const text = condition.code.trim()
    const code = Number(text)
    if (text !== '' && Number.isInteger(code) && code >= 0 && code < codeLimit) {
      used.add(code)
    }
  }
  for (let code = 1; code < codeLimit; code += 1) {
    if (!used.has(code)) return String(code)
  }
  return codeLimit > 0 && !used.has(0) ? '0' : ''
}

export function emptyConditionDraft(components: MetaComponent[], code = '1'): ConditionDraft {
  const component: ComponentKind = 'select'
  return {
    id: newId(),
    code,
    label: '',
    component,
    operators: defaultOperators(components, component),
    options: [emptyOptionDraft()],
    unit: '',
    contextKey: '',
    aggregate: '',
    sources: '',
  }
}

export function emptyScopeDraft(components: MetaComponent[]): ScopeDraft {
  return { id: newId(), scope: '', conditions: [emptyConditionDraft(components)] }
}

function conditionDraftFromConfig(config: RuleConditionConfig): ConditionDraft {
  const options = (config.options ?? []).map((option) => ({
    id: newId(),
    value: option.value,
    label: option.label,
  }))
  return {
    id: newId(),
    code: String(config.code ?? ''),
    label: config.label ?? '',
    component: config.component ?? 'select',
    operators: Array.isArray(config.operators) ? [...config.operators] : [],
    options: config.component === 'select' && options.length === 0 ? [emptyOptionDraft()] : options,
    unit: config.unit ?? '',
    contextKey: config.contextKey ?? '',
    aggregate: config.aggregate ?? '',
    sources: (config.sources ?? []).join(', '),
  }
}

export function parseSources(value: string): string[] {
  return value
    .split(',')
    .map((item) => item.trim())
    .filter((item) => item !== '')
}

export function toScopeDrafts(configs: RuleScopeConfig[]): ScopeDraft[] {
  return configs.map((config) => ({
    id: newId(),
    scope: config.scope ?? '',
    conditions: (config.conditions ?? []).map(conditionDraftFromConfig),
  }))
}

function toConditionPayload(draft: ConditionDraft): RuleConditionConfig {
  const code = Number(draft.code.trim())
  const payload: RuleConditionConfig = {
    code: Number.isInteger(code) ? code : 0,
    label: draft.label.trim(),
    component: draft.component,
    operators: [...draft.operators],
  }
  if (draft.component === 'select') {
    payload.options = draft.options.map((option) => ({ value: option.value.trim(), label: option.label.trim() }))
  } else if (draft.unit.trim() !== '') {
    payload.unit = draft.unit.trim()
  }
  if (draft.contextKey.trim() !== '') {
    payload.contextKey = draft.contextKey.trim()
  }
  const aggregate = draft.aggregate.trim()
  if (aggregate !== '') {
    payload.aggregate = aggregate
  }
  const sources = parseSources(draft.sources)
  if (sources.length > 0) {
    payload.sources = sources
  }
  return payload
}

export function toConfigPayload(scopes: ScopeDraft[]): RuleScopeConfig[] {
  return scopes.map((scope) => ({
    scope: scope.scope.trim(),
    conditions: scope.conditions.map(toConditionPayload),
  }))
}

export function snapshotOf(scopes: ScopeDraft[]): string {
  return JSON.stringify(toConfigPayload(scopes))
}

export function validateConfig(scopes: ScopeDraft[], components: MetaComponent[], codeLimit: number): ConfigErrors {
  const errors: ConfigErrors = {}
  const scopeCounts = new Map<string, number>()
  for (const scope of scopes) {
    const name = scope.scope.trim()
    if (name !== '') scopeCounts.set(name, (scopeCounts.get(name) ?? 0) + 1)
  }
  for (const scope of scopes) {
    const name = scope.scope.trim()
    if (name === '') {
      errors[scopeNameKey(scope.id)] = '请填写作用域名称'
    } else if ((scopeCounts.get(name) ?? 0) > 1) {
      errors[scopeNameKey(scope.id)] = `作用域名称重复：${name}`
    }
    if (scope.conditions.length === 0) {
      errors[scopeConditionsKey(scope.id)] = '至少添加一个条件'
      continue
    }
    const codes: (number | null)[] = scope.conditions.map((condition) => {
      const text = condition.code.trim()
      const code = Number(text)
      if (!/^\d+$/.test(text) || !Number.isInteger(code) || code < 0 || code >= codeLimit) return null
      return code
    })
    const codeCounts = new Map<number, number>()
    for (const code of codes) {
      if (code !== null) codeCounts.set(code, (codeCounts.get(code) ?? 0) + 1)
    }
    scope.conditions.forEach((condition, index) => {
      const code = codes[index]
      if (code === null) {
        errors[conditionFieldKey(condition.id, 'code')] = `条件码须为 0 到 ${codeLimit - 1} 的整数`
      } else if ((codeCounts.get(code) ?? 0) > 1) {
        errors[conditionFieldKey(condition.id, 'code')] = `条件码 ${code} 重复`
      }
      if (condition.label.trim() === '') {
        errors[conditionFieldKey(condition.id, 'label')] = '请填写条件名称'
      }
      const componentMeta = components.find((item) => item.value === condition.component)
      const allowed = (componentMeta?.operators ?? []).map((item) => item.symbol)
      if (condition.operators.length === 0) {
        errors[conditionFieldKey(condition.id, 'operators')] = '至少选择一个操作符'
      } else if (new Set(condition.operators).size !== condition.operators.length) {
        errors[conditionFieldKey(condition.id, 'operators')] = '操作符不能重复选择'
      } else if (condition.operators.some((operator) => !allowed.includes(operator))) {
        errors[conditionFieldKey(condition.id, 'operators')] = '当前控件不支持所选操作符'
      }
      if (componentMeta?.requiresOptions ?? condition.component === 'select') {
        if (condition.options.length === 0) {
          errors[conditionFieldKey(condition.id, 'options')] = '至少添加一个选项'
        } else if (condition.options.some((option) => option.value.trim() === '' || option.label.trim() === '')) {
          errors[conditionFieldKey(condition.id, 'options')] = '选项编码与名称不能为空'
        } else {
          const seen = new Set<string>()
          const duplicate = condition.options.find((option) => {
            const value = option.value.trim()
            if (seen.has(value)) return true
            seen.add(value)
            return false
          })
          if (duplicate) {
            errors[conditionFieldKey(condition.id, 'options')] = `选项编码重复：${duplicate.value.trim()}`
          }
        }
      }
      const aggregate = condition.aggregate.trim()
      if (aggregate !== '') {
        const allowedAggregates = (componentMeta?.aggregates ?? []).map((item) => item.value)
        if (!allowedAggregates.includes(aggregate)) {
          errors[conditionFieldKey(condition.id, 'aggregate')] = '当前控件不支持所选聚合方式'
        }
      }
      const sources = parseSources(condition.sources)
      if (sources.length > 0 && componentMeta && !componentMeta.supportsSources) {
        errors[conditionFieldKey(condition.id, 'sources')] = '当前控件不支持数据源'
      } else if (new Set(sources).size !== sources.length) {
        errors[conditionFieldKey(condition.id, 'sources')] = '数据源不能重复'
      }
    })
  }
  return errors
}

export function serverIssueErrors(scopes: ScopeDraft[], issues: ConfigIssue[]): ConfigErrors {
  const errors: ConfigErrors = {}
  for (const issue of issues) {
    const scope = scopes[issue.scopeIndex]
    if (!scope) continue
    if (issue.conditionIndex < 0) {
      if (issue.field === 'scope') errors[scopeNameKey(scope.id)] = issue.message
      else if (issue.field === 'conditions') errors[scopeConditionsKey(scope.id)] = issue.message
      continue
    }
    const condition = scope.conditions[issue.conditionIndex]
    if (!condition) continue
    errors[conditionFieldKey(condition.id, issue.field)] = issue.message
  }
  return errors
}

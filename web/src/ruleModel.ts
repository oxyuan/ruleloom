import type {
  Connector,
  ExpressionLocation,
  MetaConfig,
  MetaItem,
  MetaPage,
  MetaResponse,
  Option,
  RuleExpression,
  Token,
  TokenKind,
} from './types'

export function findScopeMeta(meta: MetaResponse | null | undefined, scope: string): MetaPage | null {
  return meta?.scopes.find((item) => item.value === scope) ?? null
}

export interface ComparisonItem {
  id: string
  connector: string
  kind: 'comparison'
  condition: string
  operator: string
  value: string
}

export interface GroupItem {
  id: string
  connector: string
  kind: 'group'
  items: RuleItem[]
}

export type RuleItem = ComparisonItem | GroupItem

let seed = 0

function newId(): string {
  seed += 1
  return `item-${seed}`
}

export function emptyComparison(connector = '1'): ComparisonItem {
  return { id: newId(), connector, kind: 'comparison', condition: '', operator: '', value: '' }
}

export function emptyGroup(connector = '1'): GroupItem {
  return { id: newId(), connector, kind: 'group', items: [emptyComparison()] }
}

export function logicalConnectors(meta: MetaPage | null): Connector[] {
  const connectors = meta?.connectors.filter((item) => item.value === '1' || item.value === '2') ?? []
  if (connectors.length > 0) {
    return connectors
  }
  return [
    { kind: 'operator', value: '1', label: '且' },
    { kind: 'operator', value: '2', label: '或' },
  ]
}

export function toTokens(items: RuleItem[]): Token[] {
  const tokens: Token[] = []
  items.forEach((item, index) => {
    if (index > 0) {
      tokens.push({ kind: 'operator', value: item.connector === '2' ? '2' : '1' })
    }
    if (item.kind === 'comparison') {
      tokens.push(
        { kind: 'condition', value: item.condition },
        { kind: 'operator', value: item.operator },
        { kind: 'value', value: item.value },
      )
      return
    }
    tokens.push({ kind: 'operator', value: '3' })
    tokens.push(...toTokens(item.items))
    tokens.push({ kind: 'operator', value: '4' })
  })
  return tokens
}

export function fromExpression(expressions: RuleExpression[]): RuleItem[] {
  return expressions.map((expression) => {
    if (expression.kind === 'group') {
      return {
        id: newId(),
        connector: expression.connector === '2' ? '2' : '1',
        kind: 'group',
        items: fromExpression(expression.items ?? []),
      }
    }
    return {
      id: newId(),
      connector: expression.connector === '2' ? '2' : '1',
      kind: 'comparison',
      condition: expression.condition ?? '',
      operator: expression.operator ?? '',
      value: expression.value ?? '',
    }
  })
}

export function findConfig(meta: MetaPage | null, code: string): MetaConfig | undefined {
  return meta?.configList.find((config) => config.value === code)
}

export function displayConfigLabel(config: MetaConfig | undefined): string {
  if (!config) return ''
  return config.aggregateLabel ? `${config.label}（${config.aggregateLabel}）` : config.label
}

export function operatorItem(config: MetaConfig | undefined): MetaItem | undefined {
  return config?.chain.find((item) => item.kind === 'operator')
}

export function valueItem(config: MetaConfig | undefined): MetaItem | undefined {
  return config?.chain.find((item) => item.kind === 'value')
}

export function operatorOptions(config: MetaConfig | undefined): Option[] {
  return operatorItem(config)?.enums ?? []
}

export function isSetComparison(meta: MetaPage | null, condition: string, operator: string): boolean {
  const operators = operatorItem(findConfig(meta, condition))?.operators ?? []
  return operators.some((item) => item.value === operator && item.multipleValues)
}

export function isComplete(items: RuleItem[]): boolean {
  if (items.length === 0) return false
  return items.every((item) => {
    if (item.kind === 'comparison') {
      return item.condition !== '' && item.operator !== '' && item.value.trim() !== ''
    }
    return item.items.length > 0 && isComplete(item.items)
  })
}

export function hasValueFormatError(meta: MetaPage | null, items: RuleItem[]): boolean {
  return items.some((item) =>
    item.kind === 'comparison' ? valueFormatError(meta, item) !== null : hasValueFormatError(meta, item.items),
  )
}

export function valueFormatError(meta: MetaPage | null, item: ComparisonItem): string | null {
  if (item.condition === '' || item.operator === '' || item.value.trim() === '') return null
  const definition = valueItem(findConfig(meta, item.condition))
  if (!definition || definition.component !== 'input') return null
  const parts = item.value.split(',')
  if (!isSetComparison(meta, item.condition, item.operator) && parts.length > 1) {
    return '当前操作符只允许填写一个值'
  }
  for (const raw of parts) {
    const trimmed = raw.trim()
    if (!/^-?\d+$/.test(trimmed)) {
      return `值 ${trimmed === '' ? '空' : trimmed} 不是合法整数`
    }
  }
  return null
}

export interface ErrorLocation {
  itemId: string
  field?: 'condition' | 'operator' | 'value'
}

export function locateExpressionError(items: RuleItem[], location?: ExpressionLocation): ErrorLocation | null {
  if (!location || !Array.isArray(location.path) || location.path.length === 0) return null
  let list = items
  let current: RuleItem | undefined
  for (const index of location.path) {
    current = list[index]
    if (!current) return null
    if (current.kind === 'group') {
      list = current.items
    }
  }
  if (!current) return null
  const field =
    location.field === 'condition' || location.field === 'operator' || location.field === 'value'
      ? location.field
      : undefined
  return { itemId: current.id, field }
}

export type ExpressionKind = TokenKind | 'connector' | 'paren'
export type ExpressionState = 'filled' | 'missing' | 'error'

export interface ExpressionToken {
  key: string
  kind: ExpressionKind
  text: string
  state: ExpressionState
}

function formatValue(item: MetaItem | undefined, value: string): string {
  if (item && item.enums.length > 0) {
    return value
      .split(',')
      .map((raw) => {
        const trimmed = raw.trim()
        return item.enums.find((entry) => entry.value === trimmed)?.label ?? trimmed
      })
      .join('、')
  }
  if (item?.desc) {
    return `${value} ${item.desc}`
  }
  return value
}

function valuePlaceholder(item: MetaItem | undefined): string {
  if (item?.component === 'select') return '选择右值'
  if (item?.component === 'datepicker') return '选择日期'
  return '填写右值'
}

function connectorFallback(value: string): string {
  if (value === '1') return '且'
  if (value === '2') return '或'
  return value
}

export function buildExpression(
  meta: MetaPage | null,
  items: RuleItem[],
  errorTokenIndex?: number,
): ExpressionToken[] {
  const expression: ExpressionToken[] = []
  let offset = 0

  function stateAt(tokenIndex: number, missing: boolean): ExpressionState {
    if (errorTokenIndex === tokenIndex) return 'error'
    return missing ? 'missing' : 'filled'
  }

  function pushConnector(value: string) {
    const connector = meta?.connectors.find((item) => item.value === value)
    expression.push({
      key: `token-${offset}`,
      kind: 'connector',
      text: connector?.label ?? connectorFallback(value),
      state: stateAt(offset, false),
    })
    offset += 1
  }

  function pushParen(text: string) {
    expression.push({
      key: `token-${offset}`,
      kind: 'paren',
      text,
      state: stateAt(offset, false),
    })
    offset += 1
  }

  function walk(list: RuleItem[]) {
    list.forEach((item, index) => {
      if (index > 0) {
        pushConnector(item.connector)
      }
      if (item.kind === 'group') {
        pushParen('(')
        walk(item.items)
        pushParen(')')
        return
      }
      const config = findConfig(meta, item.condition)
      expression.push({
        key: `${item.id}-condition`,
        kind: 'condition',
        text: config ? displayConfigLabel(config) : item.condition ? `条件 ${item.condition}` : '选择条件',
        state: stateAt(offset, item.condition === ''),
      })
      const operator = operatorOptions(config).find((option) => option.value === item.operator)
      expression.push({
        key: `${item.id}-operator`,
        kind: 'operator',
        text: operator?.label ?? (item.operator ? `操作符 ${item.operator}` : '选择符号'),
        state: stateAt(offset + 1, item.operator === ''),
      })
      const definition = valueItem(config)
      const missingValue = item.value.trim() === ''
      expression.push({
        key: `${item.id}-value`,
        kind: 'value',
        text: missingValue ? valuePlaceholder(definition) : formatValue(definition, item.value),
        state: stateAt(offset + 2, missingValue),
      })
      offset += 3
    })
  }

  walk(items)
  return expression
}

export function formatTokenError(message: string, tokenIndex?: number): string {
  return tokenIndex === undefined ? message : `第 ${tokenIndex + 1} 个位置：${message}`
}

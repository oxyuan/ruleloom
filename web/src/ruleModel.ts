import type { MetaConfig, MetaItem, MetaPage, Option, Token, TokenKind } from './types'

export interface ComparisonPart {
  id: string
  kind: 'comparison'
  condition: string
  operator: string
  value: string
}

export interface ConnectorPart {
  id: string
  kind: 'connector'
  operator: string
}

export type BuilderPart = ComparisonPart | ConnectorPart

let seed = 0

function newId(): string {
  seed += 1
  return `part-${seed}`
}

export function emptyComparison(): ComparisonPart {
  return { id: newId(), kind: 'comparison', condition: '', operator: '', value: '' }
}

export function emptyConnector(operator: string): ConnectorPart {
  return { id: newId(), kind: 'connector', operator }
}

export function toTokens(parts: BuilderPart[]): Token[] {
  const tokens: Token[] = []
  for (const part of parts) {
    if (part.kind === 'connector') {
      tokens.push({ kind: 'operator', value: part.operator })
    } else {
      tokens.push(
        { kind: 'condition', value: part.condition },
        { kind: 'operator', value: part.operator },
        { kind: 'value', value: part.value },
      )
    }
  }
  return tokens
}

export function fromTokens(tokens: Token[]): BuilderPart[] | null {
  const parts: BuilderPart[] = []
  let index = 0
  while (index < tokens.length) {
    const token = tokens[index]
    if (
      token.kind === 'condition' &&
      index + 2 < tokens.length &&
      tokens[index + 1].kind === 'operator' &&
      tokens[index + 2].kind === 'value'
    ) {
      parts.push({
        id: newId(),
        kind: 'comparison',
        condition: token.value,
        operator: tokens[index + 1].value,
        value: tokens[index + 2].value,
      })
      index += 3
    } else if (token.kind === 'operator') {
      parts.push({ id: newId(), kind: 'connector', operator: token.value })
      index += 1
    } else {
      return null
    }
  }
  return parts
}

export function findConfig(meta: MetaPage | null, code: string): MetaConfig | undefined {
  return meta?.configList.find((config) => config.value === code)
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

export function isSetComparison(operator: string): boolean {
  return operator === '11' || operator === '13' || operator === '14'
}

export function isComplete(parts: BuilderPart[]): boolean {
  const comparisons = parts.filter((part): part is ComparisonPart => part.kind === 'comparison')
  return (
    comparisons.length > 0 &&
    comparisons.every((part) => part.condition !== '' && part.operator !== '' && part.value.trim() !== '')
  )
}

export function tokenOffset(parts: BuilderPart[], partIndex: number): number {
  let offset = 0
  for (let index = 0; index < partIndex; index += 1) {
    offset += parts[index].kind === 'comparison' ? 3 : 1
  }
  return offset
}

export type ExpressionKind = TokenKind | 'connector'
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

export function buildExpression(
  meta: MetaPage | null,
  parts: BuilderPart[],
  errorTokenIndex?: number,
): ExpressionToken[] {
  const expression: ExpressionToken[] = []
  let offset = 0

  function stateAt(tokenIndex: number, missing: boolean): ExpressionState {
    if (errorTokenIndex === tokenIndex) return 'error'
    return missing ? 'missing' : 'filled'
  }

  for (const part of parts) {
    if (part.kind === 'connector') {
      const connector = meta?.connectors.find((item) => item.value === part.operator)
      expression.push({
        key: part.id,
        kind: 'connector',
        text: connector?.label ?? `连接符 ${part.operator}`,
        state: errorTokenIndex === offset ? 'error' : 'filled',
      })
      offset += 1
      continue
    }

    const config = findConfig(meta, part.condition)
    expression.push({
      key: `${part.id}-condition`,
      kind: 'condition',
      text: config?.label ?? (part.condition ? `条件 ${part.condition}` : '选择条件'),
      state: stateAt(offset, part.condition === ''),
    })

    const operator = operatorOptions(config).find((option) => option.value === part.operator)
    expression.push({
      key: `${part.id}-operator`,
      kind: 'operator',
      text: operator?.label ?? (part.operator ? `操作符 ${part.operator}` : '选择符号'),
      state: stateAt(offset + 1, part.operator === ''),
    })

    const item = valueItem(config)
    const missingValue = part.value.trim() === ''
    expression.push({
      key: `${part.id}-value`,
      kind: 'value',
      text: missingValue ? valuePlaceholder(item) : formatValue(item, part.value),
      state: stateAt(offset + 2, missingValue),
    })
    offset += 3
  }
  return expression
}

export interface TokenLabel {
  kind: TokenKind
  text: string
}

export function annotateTokens(meta: MetaPage | null, tokens: Token[]): TokenLabel[] {
  const labels: TokenLabel[] = []
  let conditionConfig: MetaConfig | undefined
  for (const token of tokens) {
    if (token.kind === 'condition') {
      conditionConfig = findConfig(meta, token.value)
      labels.push({ kind: 'condition', text: conditionConfig?.label ?? `条件 ${token.value}` })
      continue
    }
    if (token.kind === 'operator') {
      const connector = meta?.connectors.find((item) => item.value === token.value)
      if (connector) {
        labels.push({ kind: 'operator', text: connector.label })
      } else {
        const option = operatorOptions(conditionConfig).find((item) => item.value === token.value)
        labels.push({ kind: 'operator', text: option?.label ?? `操作符 ${token.value}` })
      }
      continue
    }
    labels.push({ kind: 'value', text: formatValue(valueItem(conditionConfig), token.value) })
  }
  return labels
}

export function connectorText(connector: { value: string; label: string }): string {
  if (connector.value === '3') return '（ 左括号'
  if (connector.value === '4') return '） 右括号'
  return connector.label
}

export function connectorActionLabel(connector: { value: string; label: string }): string {
  if (connector.value === '3') return '左括号'
  if (connector.value === '4') return '右括号'
  return connector.label
}

export function formatTokenError(message: string, tokenIndex?: number): string {
  return tokenIndex === undefined ? message : `第 ${tokenIndex + 1} 个位置：${message}`
}

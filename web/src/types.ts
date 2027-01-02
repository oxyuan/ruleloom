export type TokenKind = 'condition' | 'operator' | 'value'
export type ComponentKind = 'select' | 'input' | 'datepicker'

export interface Token {
  kind: TokenKind
  value: string
}

export interface Option {
  value: string
  label: string
}

export interface MetaOperator {
  value: string
  symbol: string
  label: string
  multipleValues: boolean
}

export interface MetaItem {
  kind: TokenKind
  component: ComponentKind
  enums: Option[]
  operators?: MetaOperator[]
  desc: string
}

export interface MetaConfig {
  value: string
  label: string
  contextKey?: string
  aggregate?: string
  aggregateLabel?: string
  chain: MetaItem[]
}

export interface Connector {
  kind: TokenKind
  value: string
  label: string
}

export interface MatchField {
  key: string
  label: string
  component: ComponentKind
  unit?: string
  options?: Option[]
}

export interface MetaPage {
  value: string
  configList: MetaConfig[]
  connectors: Connector[]
  dataFields?: MatchField[]
}

export interface MetaAggregate {
  value: string
  label: string
}

export interface MetaComponent {
  value: ComponentKind
  label: string
  operators: MetaOperator[]
  defaultOperators: string[]
  aggregates: MetaAggregate[]
  requiresOptions: boolean
  supportsUnit: boolean
  supportsSources: boolean
}

export interface MetaResponse {
  scopes: MetaPage[]
  components: MetaComponent[]
  codeLimit: number
}

export interface ConfigIssue {
  scopeIndex: number
  scope?: string
  conditionIndex: number
  field: string
  message: string
}

export interface RuleRecord {
  id: number
  name: string
  scope: string
  version: number
  tokens: Token[]
  expression: RuleExpression[]
  description: string
  createdAt: string
  updatedAt: string
}

export interface RulePayload {
  name: string
  scope: string
  tokens: Token[]
  version?: number
}

export interface RuleConditionConfig {
  code: number
  label: string
  component: ComponentKind
  operators: string[]
  options?: Option[]
  unit?: string
  contextKey?: string
  aggregate?: string
  sources?: string[]
}

export interface RuleScopeConfig {
  scope: string
  conditions: RuleConditionConfig[]
}

export type RuleExpressionKind = 'comparison' | 'group'

export interface RuleExpression {
  kind: RuleExpressionKind
  connector: string
  condition?: string
  operator?: string
  value?: string
  items?: RuleExpression[]
}

export interface ExpressionLocation {
  path: number[]
  field?: string
}

export interface RuleVersionRecord {
  ruleId: number
  version: number
  currentVersion: number
  name: string
  scope: string
  tokens: Token[]
  expression: RuleExpression[]
  description: string
  createdAt: string
}

export interface PreviewResult {
  description: string
}

export interface TraceEntry {
  kind: 'group' | 'condition' | 'note'
  message: string
  passed?: boolean
  children?: TraceEntry[]
}

export type MatchData = Record<string, number | number[] | string | string[]>

export interface MatchRecord {
  id: number
  ruleId: number
  scope: string
  ruleName: string
  ruleVersion: number
  ruleDescription: string
  data: MatchData
  matched: boolean
  trace: string
  traceEntries: TraceEntry[]
  error?: string
  createdAt: string
}

export interface MatchPayload {
  ruleId: number
  data: MatchData
}

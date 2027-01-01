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

export interface MetaItem {
  kind: TokenKind
  component: ComponentKind
  enums: Option[]
  desc: string
}

export interface MetaConfig {
  value: string
  label: string
  chain: MetaItem[]
}

export interface Connector {
  kind: TokenKind
  value: string
  label: string
}

export interface MetaPage {
  configList: MetaConfig[]
  connectors: Connector[]
}

export interface RuleRecord {
  id: number
  name: string
  version: number
  revision: number
  tokens: Token[]
  description: string
  createdAt: string
  updatedAt: string
}

export interface RulePayload {
  name: string
  tokens: Token[]
  revision?: number
}

export interface PreviewResult {
  description: string
}

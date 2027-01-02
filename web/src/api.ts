import type {
  ConfigIssue,
  ExpressionLocation,
  MatchPayload,
  MatchRecord,
  MetaResponse,
  PreviewResult,
  RulePayload,
  RuleRecord,
  RuleScopeConfig,
  RuleVersionRecord,
  Token,
} from './types'

export class ApiError extends Error {
  status: number
  tokenIndex?: number
  issues?: ConfigIssue[]
  location?: ExpressionLocation

  constructor(
    message: string,
    status: number,
    tokenIndex?: number,
    issues?: ConfigIssue[],
    location?: ExpressionLocation,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.tokenIndex = tokenIndex
    this.issues = issues
    this.location = location
  }
}

interface ErrorBody {
  error?: string
  tokenIndex?: number
  issues?: ConfigIssue[]
  location?: ExpressionLocation
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  if (init?.body !== undefined) {
    headers.set('Content-Type', 'application/json')
  }
  const response = await fetch(path, { ...init, headers })
  if (response.status === 204) {
    return undefined as T
  }
  const text = await response.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = null
    }
  }
  if (!response.ok) {
    const body = (data ?? {}) as ErrorBody
    const tokenIndex = typeof body.tokenIndex === 'number' ? body.tokenIndex : undefined
    const issues = Array.isArray(body.issues) ? body.issues : undefined
    const location =
      body.location && Array.isArray(body.location.path) ? body.location : undefined
    throw new ApiError(
      body.error ?? `请求失败（HTTP ${response.status}）`,
      response.status,
      tokenIndex,
      issues,
      location,
    )
  }
  return data as T
}

export function fetchMeta(): Promise<MetaResponse> {
  return request<MetaResponse>('/api/meta')
}

export function fetchConfig(): Promise<RuleScopeConfig[]> {
  return request<RuleScopeConfig[]>('/api/config')
}

export function saveConfig(config: RuleScopeConfig[]): Promise<RuleScopeConfig[]> {
  return request<RuleScopeConfig[]>('/api/config', {
    method: 'PUT',
    body: JSON.stringify(config),
  })
}

export function previewRule(scope: string, tokens: Token[], signal?: AbortSignal): Promise<PreviewResult> {
  return request<PreviewResult>('/api/preview', {
    method: 'POST',
    body: JSON.stringify({ scope, tokens }),
    signal,
  })
}

export function fetchRules(): Promise<RuleRecord[]> {
  return request<RuleRecord[]>('/api/rules')
}

export function fetchRule(id: number): Promise<RuleRecord> {
  return request<RuleRecord>(`/api/rules/${id}`)
}

export function createRule(payload: RulePayload): Promise<RuleRecord> {
  return request<RuleRecord>('/api/rules', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export function fetchRuleVersions(id: number): Promise<RuleVersionRecord[]> {
  return request<RuleVersionRecord[]>(`/api/rules/${id}/versions`)
}

export function fetchRuleVersion(id: number, version: number): Promise<RuleVersionRecord> {
  return request<RuleVersionRecord>(`/api/rules/${id}/versions/${version}`)
}

export function updateRule(id: number, payload: RulePayload): Promise<RuleRecord> {
  return request<RuleRecord>(`/api/rules/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  })
}

export function deleteRule(id: number): Promise<void> {
  return request<void>(`/api/rules/${id}`, { method: 'DELETE' })
}

export function fetchMatches(): Promise<MatchRecord[]> {
  return request<MatchRecord[]>('/api/matches')
}

export function fetchMatch(id: number): Promise<MatchRecord> {
  return request<MatchRecord>(`/api/matches/${id}`)
}

export function createMatch(payload: MatchPayload): Promise<MatchRecord> {
  return request<MatchRecord>('/api/matches', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : '请求失败'
}

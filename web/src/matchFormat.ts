import type { MatchData, MatchField } from './types'

export function formatMatchTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return date.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function asList(value: number | number[] | string | string[]): Array<number | string> {
  return Array.isArray(value) ? value : [value]
}

export function formatFieldValue(field: MatchField, value: number | number[] | string | string[]): string {
  const values = asList(value)
  if (field.component === 'select' && field.options && field.options.length > 0) {
    return values
      .map((item) => field.options?.find((option) => option.value === String(item))?.label ?? String(item))
      .join('、')
  }
  const text = values.join('、')
  return field.unit ? `${text} ${field.unit}` : text
}

export function dataSummary(data: MatchData, fields: MatchField[]): string {
  const parts: string[] = []
  const known = new Set<string>()
  for (const field of fields) {
    const value = data[field.key]
    if (value === undefined) continue
    if (Array.isArray(value) && value.length === 0) continue
    if (typeof value === 'string' && value.trim() === '') continue
    known.add(field.key)
    parts.push(`${field.label}：${formatFieldValue(field, value)}`)
  }
  for (const [key, value] of Object.entries(data)) {
    if (known.has(key)) continue
    if (Array.isArray(value) && value.length === 0) continue
    if (typeof value === 'string' && value.trim() === '') continue
    parts.push(`${key}：${asList(value).join('、')}`)
  }
  return parts.join('；')
}

export function dataRows(
  data: MatchData,
  fields: MatchField[],
): Array<{ key: string; label: string; value: string }> {
  const rows: Array<{ key: string; label: string; value: string }> = []
  const known = new Set<string>()
  for (const field of fields) {
    const value = data[field.key]
    if (value === undefined) continue
    if (Array.isArray(value) && value.length === 0) continue
    if (typeof value === 'string' && value.trim() === '') continue
    known.add(field.key)
    rows.push({ key: field.key, label: field.label, value: formatFieldValue(field, value) })
  }
  for (const [key, value] of Object.entries(data)) {
    if (known.has(key)) continue
    rows.push({ key, label: key, value: asList(value).join('、') })
  }
  return rows
}

export function matchStatus(record: { matched: boolean; error?: string }): { label: string; tone: string } {
  if (record.error) return { label: '匹配失败', tone: 'fail' }
  if (record.matched) return { label: '命中', tone: 'hit' }
  return { label: '未命中', tone: 'miss' }
}

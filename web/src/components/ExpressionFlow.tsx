import type { ExpressionToken } from '../ruleModel'

interface Props {
  tokens: ExpressionToken[]
  emptyText: string
  className?: string
}

export function ExpressionFlow({ tokens, emptyText, className }: Props) {
  if (tokens.length === 0) {
    return <span className={`expr-empty${className ? ` ${className}` : ''}`}>{emptyText}</span>
  }
  return (
    <div className={`expression-flow${className ? ` ${className}` : ''}`}>
      {tokens.map((token) => (
        <span key={token.key} className={`expr-token kind-${token.kind} ${token.state}`}>
          {token.text}
        </span>
      ))}
    </div>
  )
}

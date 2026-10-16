export const ACTIONS = ['click', 'dblclick', 'hover', 'focus', 'type', 'press', 'select', 'check', 'uncheck', 'spot', 'zoom'] as const
export const EXPECTS = ['visible', 'hidden', 'text', 'value', 'url', 'count'] as const

export type Action = (typeof ACTIONS)[number]
export type ExpectKind = (typeof EXPECTS)[number]

export interface Expect {
  kind: ExpectKind
  arg: string | null
  op: string | null
  n: number | null
}

export interface Clause {
  test: string
  order: number | null
  action: Action | null
  arg: string | null
  expect: Expect | null
}

function splitOutsideQuotes(value: string, sep: string): string[] {
  const parts: string[] = []
  let quote = ''
  let start = 0
  for (let i = 0; i < value.length; i++) {
    const c = value[i]
    if (quote) {
      if (c === quote) quote = ''
    } else if (c === '"' || c === "'") {
      quote = c
    } else if (value.startsWith(sep, i)) {
      parts.push(value.slice(start, i))
      i += sep.length - 1
      start = i + 1
    }
  }
  parts.push(value.slice(start))
  return parts
}

function tokens(value: string): string[] {
  const out: string[] = []
  let quote = ''
  let cur = ''
  let has = false
  for (const c of value) {
    if (quote) {
      if (c === quote) quote = ''
      else cur += c
    } else if (c === '"' || c === "'") {
      quote = c
      has = true
    } else if (/\s/.test(c)) {
      if (has || cur) out.push(cur)
      cur = ''
      has = false
    } else {
      cur += c
      has = true
    }
  }
  if (has || cur) out.push(cur)
  return out
}

function unquote(value: string): string {
  const q = value[0]
  if ((q === '"' || q === "'") && value.endsWith(q) && value.length >= 2) return value.slice(1, -1)
  return value
}

function parseExpect(value: string): Expect | null {
  const text = value.trim()
  if (!text) return null
  const count = /^count\s*(>=|<=|!=|==|=|>|<)\s*(\d+)$/.exec(text)
  if (count) return { kind: 'count', arg: null, op: count[1] === '==' ? '=' : count[1], n: Number(count[2]) }
  const colon = text.indexOf(':')
  const kind = (colon < 0 ? text : text.slice(0, colon)) as ExpectKind
  if (!EXPECTS.includes(kind) || kind === 'count') return null
  const arg = colon < 0 ? null : unquote(text.slice(colon + 1).trim())
  return { kind, arg, op: null, n: null }
}

function parseClause(value: string): Clause | null {
  const [left, ...rest] = splitOutsideQuotes(value, '->')
  const words = tokens(left.trim())
  if (!words.length) return null
  const [head, ...actionWords] = words
  const hash = head.indexOf('#')
  const test = hash < 0 ? head : head.slice(0, hash)
  if (!test) return null
  const orderText = hash < 0 ? '' : head.slice(hash + 1)
  const order = orderText && /^\d+$/.test(orderText) ? Number(orderText) : null
  let action: Action | null = null
  let arg: string | null = null
  if (actionWords.length) {
    const raw = actionWords.join(' ')
    const colon = raw.indexOf(':')
    const name = (colon < 0 ? raw : raw.slice(0, colon)) as Action
    if (ACTIONS.includes(name)) {
      action = name
      arg = colon < 0 ? null : raw.slice(colon + 1)
    }
  }
  const expect = rest.length ? parseExpect(rest.join('->')) : null
  return { test, order, action, arg, expect }
}

export function parseTags(value: string): Clause[] {
  return splitOutsideQuotes(value, ';')
    .map(parseClause)
    .filter((c): c is Clause => c !== null)
}

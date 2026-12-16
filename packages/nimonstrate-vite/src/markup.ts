import { relative, sep } from 'node:path'

export interface Attribute {
  name: string
  start: number
  end: number
}

export interface Tag {
  name: string
  start: number
  nameEnd: number
  end: number
  attributes: Attribute[]
}

const SKIP = /<!--[\s\S]*?-->|<(script|style)\b[^>]*>[\s\S]*?<\/\1\s*>/gy

export function tags(markup: string): Tag[] {
  const out: Tag[] = []
  let i = 0
  while (i < markup.length) {
    SKIP.lastIndex = i
    const skipped = SKIP.exec(markup)
    if (skipped && skipped.index === i) {
      i += skipped[0].length
      continue
    }
    if (markup[i] !== '<' || !/[a-zA-Z]/.test(markup[i + 1] ?? '')) {
      i++
      continue
    }
    const start = i
    i++
    while (i < markup.length && /[^\s/>]/.test(markup[i])) i++
    const tag: Tag = { name: markup.slice(start + 1, i), start, nameEnd: i, end: i, attributes: [] }
    while (i < markup.length) {
      while (i < markup.length && /\s/.test(markup[i])) i++
      const c = markup[i]
      if (c === '>' || c === undefined) {
        i++
        break
      }
      if (c === '/' && markup[i + 1] === '>') {
        i += 2
        break
      }
      const attrStart = i
      if (c === '{') {
        i = closeBrace(markup, i)
        tag.attributes.push({ name: markup.slice(attrStart + 1, i - 1).trim(), start: attrStart, end: i })
        continue
      }
      while (i < markup.length && /[^\s=/>]/.test(markup[i])) i++
      const name = markup.slice(attrStart, i)
      let j = i
      while (j < markup.length && /\s/.test(markup[j])) j++
      if (markup[j] === '=') {
        j++
        while (j < markup.length && /\s/.test(markup[j])) j++
        const q = markup[j]
        if (q === '"' || q === "'") {
          const close = markup.indexOf(q, j + 1)
          i = close < 0 ? markup.length : close + 1
        } else if (q === '{') i = closeBrace(markup, j)
        else {
          i = j
          while (i < markup.length && /[^\s>]/.test(markup[i])) i++
        }
      }
      if (i === attrStart) i++
      tag.attributes.push({ name, start: attrStart, end: i })
    }
    tag.end = i
    out.push(tag)
  }
  return out
}

function closeBrace(markup: string, from: number): number {
  let depth = 0
  let quote = ''
  for (let i = from; i < markup.length; i++) {
    const c = markup[i]
    if (quote) {
      if (c === '\\') i++
      else if (c === quote) quote = ''
    } else if (c === '"' || c === "'" || c === '`') quote = c
    else if (c === '{') depth++
    else if (c === '}' && --depth === 0) return i + 1
  }
  return markup.length
}

export function prefixed(attr: Attribute, prefix: string): boolean {
  const name = attr.name.replace(/^[:@]|^(?:bind|on|v-bind|v-on):/, '')
  return name === prefix || name.startsWith(`${prefix}-`)
}

export function stripRanges(markup: string, prefix: string): [number, number][] {
  const out: [number, number][] = []
  for (const tag of tags(markup)) {
    for (const attr of tag.attributes) {
      if (!prefixed(attr, prefix)) continue
      let start = attr.start
      while (start > tag.nameEnd && /\s/.test(markup[start - 1])) start--
      out.push([start, attr.end])
    }
  }
  return out
}

export function stripMarkup(markup: string, prefix: string): string {
  let out = ''
  let last = 0
  for (const [start, end] of stripRanges(markup, prefix)) {
    out += markup.slice(last, start)
    last = end
  }
  return out + markup.slice(last)
}

export function attributeValue(markup: string, attr: Attribute): string | null {
  const text = markup.slice(attr.start, attr.end)
  const m = /^[^=]*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))$/.exec(text)
  if (!m) return null
  return m[1] ?? m[2] ?? m[3] ?? null
}

export function sourceAt(root: string, filename: string, line: number, column: number): string {
  return `${relative(root, filename.split('?')[0]).split(sep).join('/')}:${line}:${column}`
}

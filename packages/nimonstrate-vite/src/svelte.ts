import MagicString from 'magic-string'
import { stripRanges, tags } from './markup'

export type SvelteMode = 'tag' | 'strip' | 'off'

let mode: SvelteMode = 'tag'

export function setSvelteMode(next: SvelteMode): void {
  mode = next
}

export interface MarkupInput {
  content: string
  filename?: string
}

export interface MarkupOutput {
  code: string
  map?: ReturnType<MagicString['generateMap']>
}

export function stripSvelte(content: string, prefix: string, filename?: string): MarkupOutput {
  const s = new MagicString(content)
  const ranges = stripRanges(content, prefix)
  for (const [start, end] of ranges) s.remove(start, end)
  return ranges.length ? { code: s.toString(), map: s.generateMap({ hires: true, source: filename, includeContent: true }) } : { code: content }
}

export function tagSvelte(content: string, prefix: string, filename?: string): MarkupOutput {
  const s = new MagicString(content)
  const click = `${prefix}-click`
  let changed = false
  for (const tag of tags(content)) {
    const names = tag.attributes.map((a) => a.name)
    if (!names.some((n) => n === 'onclick' || n === 'on:click' || n.startsWith('on:click|'))) continue
    if (names.includes(click)) continue
    s.appendLeft(tag.nameEnd, ` ${click}`)
    changed = true
  }
  return changed ? { code: s.toString(), map: s.generateMap({ hires: true, source: filename, includeContent: true }) } : { code: content }
}

export function sveltePreprocess(prefix = 'data-nim', force?: SvelteMode): { name: string; markup(input: MarkupInput): MarkupOutput } {
  return {
    name: 'nimonstrate',
    markup({ content, filename }) {
      const current = force ?? mode
      if (current === 'strip') return stripSvelte(content, prefix, filename)
      if (current === 'tag') return tagSvelte(content, prefix, filename)
      return { code: content }
    },
  }
}

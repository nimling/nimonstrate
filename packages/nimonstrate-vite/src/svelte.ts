import MagicString from 'magic-string'
import { sourceAt, stripRanges, tags } from './markup'

export type SvelteMode = 'tag' | 'strip' | 'off'

let mode: SvelteMode = 'tag'
let root = process.cwd()

export function setSvelteMode(next: SvelteMode, at = root): void {
  mode = next
  root = at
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
  const src = `${prefix}-src`
  const lines = [0]
  for (let i = content.indexOf('\n'); i >= 0; i = content.indexOf('\n', i + 1)) lines.push(i + 1)
  let changed = false
  for (const tag of tags(content)) {
    const names = tag.attributes.map((a) => a.name)
    if (filename && /^[a-z][a-z0-9-]*$/.test(tag.name) && tag.name !== 'slot' && !names.includes(src)) {
      let line = lines.length - 1
      while (lines[line] > tag.start) line--
      s.appendLeft(tag.nameEnd, ` ${src}="${sourceAt(root, filename, line + 1, tag.start - lines[line] + 1)}"`)
      changed = true
    }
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

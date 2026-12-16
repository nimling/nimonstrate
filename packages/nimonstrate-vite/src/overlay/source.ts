import { type Box, box, collapse, inViewport, isElementVisible, queryAll, uniqueSelector } from './dom'

export interface Source {
  file: string
  line: number
  column: number
}

export interface Target {
  selector: string
  label: string
  rect: Box
  text: string
  source?: Source
  styles: Record<string, string>
  attrs: Record<string, string>
  ancestors: string[]
}

const wanted = [
  'display',
  'position',
  'width',
  'height',
  'font-family',
  'font-size',
  'font-weight',
  'line-height',
  'color',
  'background-color',
  'border',
  'border-radius',
  'margin',
  'padding',
  'gap',
  'grid-template-columns',
  'flex',
  'overflow',
  'z-index',
  'opacity',
  'transform',
]

const dull: Record<string, string> = {
  border: '0px none rgb(0, 0, 0)',
  'border-radius': '0px',
  margin: '0px',
  padding: '0px',
  gap: 'normal',
  'grid-template-columns': 'none',
  flex: '0 1 auto',
  overflow: 'visible',
  'z-index': 'auto',
  opacity: '1',
  transform: 'none',
  position: 'static',
}

const unmapped = new Set(['HEAD', 'SCRIPT', 'STYLE', 'META', 'LINK', 'NOSCRIPT', 'TEMPLATE', 'TITLE'])

function label(el: Element): string {
  const id = el.id ? `#${el.id}` : ''
  const cls =
    typeof el.className === 'string' && el.className.trim()
      ? `.${el.className.trim().split(/\s+/).filter((c) => !c.startsWith('svelte-')).slice(0, 3).join('.')}`
      : ''
  return `${el.tagName.toLowerCase()}${id}${cls}`.replace(/\.$/, '')
}

function located(value: string): Source {
  const [file, line, column] = value.split(':')
  return { file, line: Number(line) || 0, column: Number(column) || 0 }
}

export function sourceOf(el: Element | null, prefix: string): Source | null {
  for (let node = el; node; node = node.parentElement) {
    const own = node.getAttribute(`${prefix}-src`)
    if (own) return located(own)
    const meta = (node as { __svelte_meta?: { loc?: { file?: string; line?: number; column?: number } } }).__svelte_meta?.loc
    if (meta?.file) return { file: meta.file, line: meta.line || 0, column: meta.column || 0 }
    const vue = (node as { __vueParentComponent?: { type?: { __file?: string } } }).__vueParentComponent?.type?.__file
    if (vue) return { file: vue, line: 0, column: 0 }
    const attr = node.getAttribute('data-source') || node.getAttribute('data-v-file')
    if (attr) return located(attr)
  }
  return null
}

function styles(el: Element): Record<string, string> {
  const computed = getComputedStyle(el)
  const out: Record<string, string> = {}
  for (const key of wanted) {
    const value = computed.getPropertyValue(key).trim()
    if (!value || value === dull[key]) continue
    out[key] = value
  }
  return out
}

function attrs(el: Element): Record<string, string> {
  const out: Record<string, string> = {}
  for (const a of Array.from(el.attributes)) {
    if (a.name === 'class' || a.name === 'style') continue
    out[a.name] = a.value.slice(0, 120)
  }
  return out
}

export function describe(el: Element | null, prefix: string): Target | null {
  if (!el) return null
  const ancestors: string[] = []
  for (let node = el.parentElement; node && node !== document.body && ancestors.length < 4; node = node.parentElement) ancestors.unshift(label(node))
  const read = (el as HTMLElement).innerText ?? el.textContent
  const source = sourceOf(el, prefix)
  return {
    selector: uniqueSelector(el),
    label: label(el),
    rect: box(el),
    text: collapse(read).slice(0, 200),
    ...(source ? { source } : {}),
    styles: styles(el),
    attrs: attrs(el),
    ancestors,
  }
}

export function targets(prefix: string): Target[] {
  const out: Target[] = []
  for (const el of queryAll('body, body *')) {
    if (unmapped.has(el.tagName) || !isElementVisible(el) || !inViewport(box(el))) continue
    const target = describe(el, prefix)
    if (target) out.push(target)
  }
  return out
}

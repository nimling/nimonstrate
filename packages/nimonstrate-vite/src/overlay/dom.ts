export interface Box {
  x: number
  y: number
  w: number
  h: number
}

export const HOST_ATTR = 'data-nimonstrate-overlay'

export const INTERACTIVE_ROLES = new Set([
  'button', 'link', 'checkbox', 'radio', 'switch', 'tab', 'menuitem', 'menuitemcheckbox', 'menuitemradio',
  'option', 'textbox', 'searchbox', 'combobox', 'listbox', 'slider', 'spinbutton', 'treeitem', 'gridcell', 'row',
])

const TEXT_INPUTS = new Set(['text', 'email', 'password', 'search', 'tel', 'url', 'number', 'date', 'time', 'datetime-local', 'month', 'week'])

export function box(el: Element): Box {
  const r = el.getBoundingClientRect()
  return { x: r.left, y: r.top, w: r.width, h: r.height }
}

export function inViewport(b: Box, margin = 0): boolean {
  const vw = window.innerWidth
  const vh = window.innerHeight
  return b.x <= vw + margin && b.y <= vh + margin && b.x + b.w >= -margin && b.y + b.h >= -margin
}

export function visible(el: Element): boolean {
  const html = el as HTMLElement
  if (typeof html.checkVisibility === 'function') return html.checkVisibility()
  return true
}

export function collapse(text: string | null | undefined): string {
  return (text ?? '').replace(/\s+/g, ' ').trim()
}

export function role(el: Element): string {
  const explicit = collapse(el.getAttribute('role')).split(' ')[0]
  if (explicit) return explicit
  const tag = el.tagName.toLowerCase()
  const type = (el.getAttribute('type') ?? 'text').toLowerCase()
  switch (tag) {
    case 'a':
    case 'area':
      return el.hasAttribute('href') ? 'link' : ''
    case 'button':
    case 'summary':
      return 'button'
    case 'input':
      if (type === 'checkbox') return 'checkbox'
      if (type === 'radio') return 'radio'
      if (type === 'range') return 'slider'
      if (type === 'number') return 'spinbutton'
      if (type === 'search') return 'searchbox'
      if (['button', 'submit', 'reset', 'image'].includes(type)) return 'button'
      if (TEXT_INPUTS.has(type)) return (el as HTMLInputElement).list ? 'combobox' : 'textbox'
      return ''
    case 'select':
      return (el as HTMLSelectElement).multiple || Number(el.getAttribute('size')) > 1 ? 'listbox' : 'combobox'
    case 'textarea':
      return 'textbox'
    case 'option':
      return 'option'
    case 'img':
      return 'img'
    case 'nav':
      return 'navigation'
    case 'main':
      return 'main'
    case 'form':
      return 'form'
    case 'table':
      return 'table'
    case 'ul':
    case 'ol':
      return 'list'
    case 'li':
      return 'listitem'
    case 'h1':
    case 'h2':
    case 'h3':
    case 'h4':
    case 'h5':
    case 'h6':
      return 'heading'
    case 'dialog':
      return 'dialog'
    default:
      return el.hasAttribute('contenteditable') ? 'textbox' : ''
  }
}

function byId(el: Element, id: string): Element | null {
  const root = el.getRootNode() as Document | ShadowRoot
  return typeof root.getElementById === 'function' ? root.getElementById(id) : null
}

export function labelsOf(el: Element): HTMLLabelElement[] {
  const out: HTMLLabelElement[] = []
  const id = el.getAttribute('id')
  const root = el.getRootNode() as Document | ShadowRoot
  if (id && typeof root.querySelectorAll === 'function') {
    for (const l of root.querySelectorAll('label[for]')) if (l.getAttribute('for') === id) out.push(l as HTMLLabelElement)
  }
  const wrap = el.closest('label')
  if (wrap && !out.includes(wrap)) out.push(wrap)
  return out
}

export function name(el: Element): string {
  const aria = collapse(el.getAttribute('aria-label'))
  if (aria) return aria
  const by = collapse(el.getAttribute('aria-labelledby'))
  if (by) {
    const text = by
      .split(' ')
      .map((id) => collapse(byId(el, id)?.textContent))
      .filter(Boolean)
      .join(' ')
    if (text) return text
  }
  for (const l of labelsOf(el)) {
    const text = collapse(l.textContent)
    if (text) return text
  }
  for (const attr of ['placeholder', 'title', 'alt']) {
    const v = collapse(el.getAttribute(attr))
    if (v) return v
  }
  const tag = el.tagName.toLowerCase()
  if (tag === 'input') {
    const type = (el.getAttribute('type') ?? '').toLowerCase()
    if (['button', 'submit', 'reset'].includes(type)) return collapse(el.getAttribute('value'))
  }
  return collapse(el.textContent)
}

export function text(el: Element): string {
  return collapse((el as HTMLElement).innerText ?? el.textContent)
}

export function cssEscape(value: string): string {
  return typeof CSS !== 'undefined' && typeof CSS.escape === 'function' ? CSS.escape(value) : value.replace(/([^\w-])/g, '\\$1')
}

export function uniqueSelector(el: Element): string {
  const parts: string[] = []
  let cur: Element | null = el
  while (cur && cur.nodeType === 1) {
    const id = cur.getAttribute('id')
    if (id) {
      parts.unshift(`#${cssEscape(id)}`)
      break
    }
    const tag = cur.tagName.toLowerCase()
    if (tag === 'html' || tag === 'body') {
      parts.unshift(tag)
      break
    }
    const parent: Element | null = cur.parentElement
    let nth = 1
    if (parent) {
      for (const sib of parent.children) {
        if (sib === cur) break
        if (sib.tagName === cur.tagName) nth++
      }
    }
    parts.unshift(`${tag}:nth-of-type(${nth})`)
    cur = parent
  }
  return parts.join(' > ')
}

export function roots(): (Document | ShadowRoot)[] {
  const out: (Document | ShadowRoot)[] = [document]
  for (let i = 0; i < out.length; i++) {
    for (const el of out[i].querySelectorAll('*')) {
      if (el.shadowRoot && !out.includes(el.shadowRoot)) out.push(el.shadowRoot)
    }
  }
  return out
}

export function queryAll(selector: string): Element[] {
  const out: Element[] = []
  for (const root of roots()) {
    try {
      for (const el of root.querySelectorAll(selector)) if (!el.closest(`[${HOST_ATTR}]`)) out.push(el)
    } catch {
      return out
    }
  }
  return out
}

export function queryOne(selector: string): Element | null {
  return queryAll(selector)[0] ?? null
}

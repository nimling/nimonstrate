import { HOST_ATTR, collapse, isElementVisible, uniqueSelector } from './dom'
import { classesOf, stableSelector } from './chart'

export interface Collection {
  name: string
  kind: 'table' | 'list' | 'pairs' | 'content'
  component: string
  selector: string
  region: string
  fields: string[]
  items: Record<string, string>[]
}

const LANDMARK = 'header, nav, main, aside, footer, [role="banner"], [role="navigation"], [role="main"], [role="complementary"], [role="contentinfo"], [role="region"][aria-label], section[aria-label], dialog, [role="dialog"]'
const MAX_COLLECTIONS = 40
const MAX_ITEMS = 300

function clipText(text: string): string {
  const t = collapse(text)
  return t.length > 200 ? t.slice(0, 199) + '…' : t
}

function regionOf(el: Element): string {
  const landmark = el.closest(LANDMARK)
  if (!landmark) return 'page'
  const role = landmark.getAttribute('role') || ({ HEADER: 'banner', NAV: 'navigation', MAIN: 'main', ASIDE: 'complementary', FOOTER: 'contentinfo', DIALOG: 'dialog', SECTION: 'region' } as Record<string, string>)[landmark.tagName] || 'region'
  const label = landmark.getAttribute('aria-label')
  return label ? `${role} "${label}"` : role
}

function nameOf(el: Element): string {
  const label = el.getAttribute('aria-label') || (el.querySelector('caption')?.textContent ?? '')
  if (collapse(label)) return clipText(label)
  let node: Element | null = el
  while (node && node !== document.body) {
    let prev = node.previousElementSibling
    while (prev) {
      const heading = /^H[1-6]$/.test(prev.tagName) ? prev : prev.querySelector('h1,h2,h3,h4,h5,h6')
      if (heading && collapse(heading.textContent)) return clipText(heading.textContent || '')
      prev = prev.previousElementSibling
    }
    node = node.parentElement
  }
  return ''
}

function selectorOf(el: Element): string {
  const stable = stableSelector(el)
  if (stable) return stable
  const classes = classesOf(el)
  if (classes.length) {
    const bySelector = el.tagName.toLowerCase() + '.' + classes.map((c) => CSS.escape(c)).join('.')
    try {
      if (document.querySelectorAll(bySelector).length === 1) return bySelector
    } catch {
      return uniqueSelector(el)
    }
  }
  return uniqueSelector(el)
}

function signature(el: Element): string {
  const classes = classesOf(el)
  return el.tagName.toLowerCase() + (classes.length ? '.' + classes.join('.') : '')
}

function shape(el: Element): string {
  return el.tagName + '|' + Array.from(el.classList).sort().join(' ')
}

const FIELD_BY_TAG: Record<string, string> = { b: 'title', strong: 'title', h1: 'heading', h2: 'heading', h3: 'heading', h4: 'heading', h5: 'heading', h6: 'heading', time: 'time', a: 'link', img: 'image', button: 'action', label: 'label', input: 'value', select: 'value', textarea: 'value', code: 'code', em: 'emphasis', small: 'note' }

function fieldName(el: Element): string {
  if (el.getAttribute('aria-label')) return 'label'
  for (const attr of Array.from(el.attributes)) {
    if (attr.name.startsWith('data-') && !attr.name.startsWith('data-v-') && attr.name !== HOST_ATTR) return attr.name.slice(5)
  }
  const semantic = classesOf(el)[0]
  if (semantic) return semantic
  return FIELD_BY_TAG[el.tagName.toLowerCase()] ?? 'text'
}

function cellText(el: Element): string {
  const parts: string[] = [collapse(el.textContent)]
  const link = el.querySelector('a[href]') as HTMLAnchorElement | null
  if (!parts[0] && link) parts[0] = link.href
  const img = el.querySelector('img') as HTMLImageElement | null
  if (!parts[0] && img) parts[0] = img.alt || img.src
  return clipText(parts[0])
}

function tables(): Collection[] {
  const out: Collection[] = []
  for (const table of document.querySelectorAll('table, [role="table"], [role="grid"]')) {
    if (table.closest(`[${HOST_ATTR}]`) || !isElementVisible(table)) continue
    const isTable = table.tagName === 'TABLE'
    const rows = Array.from(isTable ? (table as HTMLTableElement).rows : table.querySelectorAll('[role="row"]'))
    if (rows.length < 2) continue
    const cellsOf = (row: Element) => Array.from(isTable ? (row as HTMLTableRowElement).cells : row.querySelectorAll('[role="cell"], [role="gridcell"], [role="columnheader"], [role="rowheader"]'))
    const headRow = rows.find((r) => r.querySelector('th, [role="columnheader"]')) ?? rows[0]
    const fields = cellsOf(headRow).map((c, i) => cellText(c) || `column ${i + 1}`)
    const items: Record<string, string>[] = []
    for (const row of rows) {
      if (row === headRow || items.length >= MAX_ITEMS) continue
      const cells = cellsOf(row)
      if (!cells.length) continue
      const item: Record<string, string> = {}
      cells.forEach((cell, i) => (item[fields[i] ?? `column ${i + 1}`] = cellText(cell)))
      items.push(item)
    }
    if (items.length) out.push({ name: nameOf(table), kind: 'table', component: signature(table), selector: selectorOf(table), region: regionOf(table), fields, items })
  }
  return out
}

function pairs(): Collection[] {
  const out: Collection[] = []
  for (const dl of document.querySelectorAll('dl')) {
    if (dl.closest(`[${HOST_ATTR}]`) || !isElementVisible(dl)) continue
    const items: Record<string, string>[] = []
    let label = ''
    for (const child of Array.from(dl.children)) {
      if (child.tagName === 'DT') label = clipText(child.textContent || '')
      else if (child.tagName === 'DD' && label) items.push({ label, value: clipText(child.textContent || '') })
    }
    if (items.length) out.push({ name: nameOf(dl), kind: 'pairs', component: signature(dl), selector: selectorOf(dl), region: regionOf(dl), fields: ['label', 'value'], items })
  }
  return out
}

function leaves(member: Element): { key: string; value: string }[] {
  const out: { key: string; value: string }[] = []
  const counts: Record<string, number> = {}
  const walk = (el: Element) => {
    if (!isElementVisible(el)) return
    const own = Array.from(el.childNodes).filter((n) => n.nodeType === 3).map((n) => collapse(n.textContent)).join(' ').trim()
    const childEls = Array.from(el.children)
    let value = own
    if (el instanceof HTMLImageElement) value = el.alt
    if (el instanceof HTMLInputElement || el instanceof HTMLSelectElement || el instanceof HTMLTextAreaElement) value = (el as HTMLInputElement).value
    if (value) {
      const base = fieldName(el)
      counts[base] = (counts[base] ?? 0) + 1
      out.push({ key: counts[base] > 1 ? `${base} ${counts[base]}` : base, value: clipText(value) })
    }
    if (el instanceof HTMLAnchorElement && el.href && !el.href.startsWith('javascript:')) {
      counts.href = (counts.href ?? 0) + 1
      out.push({ key: counts.href > 1 ? `href ${counts.href}` : 'href', value: el.href })
    }
    for (const child of childEls) walk(child)
  }
  walk(member)
  return out
}

function repeated(taken: Set<Element>): Collection[] {
  const out: Collection[] = []
  const all = Array.from(document.querySelectorAll('body *')).filter((e) => !e.closest(`[${HOST_ATTR}]`) && e.children.length >= 3)
  for (const parent of all) {
    if (out.length >= MAX_COLLECTIONS) break
    if (Array.from(taken).some((t) => t.contains(parent))) continue
    if (parent.closest('nav, [role="navigation"], [role="tablist"], [role="menubar"], [role="menu"], select, svg, table, dl')) continue
    const groups = new Map<string, Element[]>()
    for (const child of Array.from(parent.children)) {
      if (!isElementVisible(child) || !collapse(child.textContent)) continue
      const sig = shape(child)
      if (!groups.has(sig)) groups.set(sig, [])
      groups.get(sig)!.push(child)
    }
    for (const [, members] of groups) {
      if (members.length < 3) continue
      const rows = members.slice(0, MAX_ITEMS).map(leaves)
      const multi = rows.filter((r) => r.filter((f) => f.key !== 'href').length >= 2).length
      if (multi < Math.ceil(members.length / 2)) continue
      const fields: string[] = []
      for (const row of rows) for (const f of row) if (!fields.includes(f.key)) fields.push(f.key)
      const items = rows.map((row) => Object.fromEntries(row.map((f) => [f.key, f.value])))
      const sig = signature(members[0])
      const first = rows.slice(0, 3).map((r) => r.find((f) => f.key !== 'href')?.value ?? '').filter(Boolean).join(', ')
      out.push({ name: nameOf(parent) || first.slice(0, 60), kind: 'list', component: sig, selector: selectorOf(parent), region: regionOf(parent), fields: fields.slice(0, 12), items })
      taken.add(parent)
    }
  }
  return out
}

const INTERACTIVE = 'a, button, input, select, textarea, [role="button"], [role="link"], [role="tab"], [role="menuitem"], nav, [role="navigation"], [role="tablist"]'

function content(taken: Set<Element>): Collection[] {
  const rows: Record<string, string>[] = []
  const seen = new Set<string>()
  const heads = Array.from(document.querySelectorAll('h1, h2, h3, h4, h5, h6, dt, label, caption, th, [class*="label" i], [class*="title" i]')).filter((e) => !e.closest(`[${HOST_ATTR}]`) && isElementVisible(e))
  const near = (el: Element): string => {
    for (const h of heads) {
      if (h.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING && (h.parentElement === el.parentElement || (h.parentElement && h.parentElement.contains(el)))) {
        const t = collapse(h.textContent)
        if (t && t.length < 60) return t
      }
    }
    const h = el.closest('section, article, [role="region"], [class*="card" i], [class*="panel" i], [class*="widget" i], li')
    const inner = h?.querySelector('h1, h2, h3, h4, h5, h6, [class*="label" i], [class*="title" i]')
    return inner ? collapse(inner.textContent).slice(0, 60) : ''
  }
  const candidates = Array.from(document.querySelectorAll('p, li, dd, span, td, h1, h2, h3, h4, h5, h6, blockquote, figcaption, [class*="value" i], [class*="stat" i], [class*="count" i], [class*="amount" i], [class*="date" i], [class*="status" i], [class*="desc" i], [class*="text" i]'))
  for (const el of candidates) {
    if (rows.length >= MAX_ITEMS) break
    if (el.closest(`[${HOST_ATTR}]`) || !isElementVisible(el)) continue
    if (el.closest(INTERACTIVE)) continue
    if (Array.from(taken).some((t) => t.contains(el))) continue
    if (el.querySelector(INTERACTIVE)) continue
    const own = Array.from(el.childNodes).filter((n) => n.nodeType === 3).map((n) => collapse(n.textContent)).join(' ').trim() || (el.children.length === 0 ? collapse(el.textContent) : '')
    if (!own || own.length < 2 || own.length > 600) continue
    if (/^[\s•·|›–—-]+$/.test(own) || seen.has(own)) continue
    seen.add(own)
    const section = near(el)
    rows.push(section && section !== own ? { section, text: own } : { text: own })
  }
  if (rows.length < 2) return []
  const fields = rows.some((r) => r.section) ? ['section', 'text'] : ['text']
  return [{ name: document.title || 'Page text', kind: 'content', component: 'text', selector: regionOf(document.body) === 'page' ? 'body' : 'main', region: 'page', fields, items: rows }]
}

export function collect(): Collection[] {
  const found = [...tables(), ...pairs()]
  const taken = new Set<Element>()
  for (const c of found) {
    try {
      const el = document.querySelector(c.selector)
      if (el) taken.add(el)
    } catch {
      continue
    }
  }
  const lists = repeated(taken)
  for (const c of lists) {
    try {
      const el = document.querySelector(c.selector)
      if (el) taken.add(el)
    } catch {
      continue
    }
  }
  return [...found, ...lists, ...content(taken)].slice(0, MAX_COLLECTIONS)
}

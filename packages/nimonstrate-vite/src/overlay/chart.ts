import { HOST_ATTR, collapse, isElementVisible, name, role, text } from './dom'

export interface ChartField {
  label: string
  type: string
  required: boolean
  options: string[]
}

export interface ChartForm {
  name: string
  fields: ChartField[]
  submit: string
}

export interface ChartControl {
  role: string
  name: string
  tag: string
  href: string | null
  selector: string
  classes: string[]
}

export interface ChartRegion {
  role: string
  name: string
  headings: string[]
  controls: ChartControl[]
  forms: ChartForm[]
  words: number
  signature: string
  selector: string
}

export interface ChartLink {
  text: string
  href: string
  internal: boolean
}

export interface ChartDesign {
  theme: 'light' | 'dark'
  fonts: string[]
  sizes: string[]
  text: string[]
  backgrounds: string[]
  accents: string[]
  radii: string[]
  shadows: boolean
  viewport: { w: number; h: number }
  page: { w: number; h: number }
  columns: string[]
}

export interface Chart {
  title: string
  url: string
  lang: string
  description: string
  headings: { level: number; text: string }[]
  regions: ChartRegion[]
  links: ChartLink[]
  images: { alt: string; named: boolean }[]
  design: ChartDesign
  counts: Record<string, number>
  fingerprint: string
  census: Record<string, Record<string, number>>
}

const LANDMARKS: Record<string, string> = {
  header: 'banner',
  nav: 'navigation',
  main: 'main',
  aside: 'complementary',
  footer: 'contentinfo',
  dialog: 'dialog',
  section: 'region',
}

const LANDMARK_ROLES = new Set(['banner', 'navigation', 'main', 'complementary', 'contentinfo', 'form', 'dialog', 'region', 'search', 'tablist', 'toolbar'])

function landmarkRole(el: Element): string {
  const explicit = collapse(el.getAttribute('role')).split(' ')[0]
  if (explicit && LANDMARK_ROLES.has(explicit)) return explicit
  const implicit = LANDMARKS[el.tagName.toLowerCase()]
  if (!implicit) return ''
  if (implicit === 'region' && !el.hasAttribute('aria-label') && !el.hasAttribute('aria-labelledby')) return ''
  return implicit
}

function regionName(el: Element): string {
  const label = collapse(el.getAttribute('aria-label'))
  if (label) return label
  const by = collapse(el.getAttribute('aria-labelledby'))
  if (by) {
    const parts = by.split(' ').map((id) => collapse((el.getRootNode() as Document | ShadowRoot).getElementById?.(id)?.textContent)).filter(Boolean)
    if (parts.length) return parts.join(' ')
  }
  return collapse(el.getAttribute('title'))
}

function landmarkOf(el: Element, landmarks: Element[]): Element | null {
  let cur: Element | null = el.parentElement
  while (cur) {
    if (landmarks.includes(cur)) return cur
    cur = cur.parentElement
  }
  return null
}

function pageElements(): Element[] {
  return Array.from(document.querySelectorAll('*')).filter((e) => !e.closest(`[${HOST_ATTR}]`))
}

function count(values: string[], ceiling: number): string[] {
  const tally = new Map<string, number>()
  for (const v of values) if (v) tally.set(v, (tally.get(v) ?? 0) + 1)
  return Array.from(tally.entries())
    .sort((a, b) => b[1] - a[1])
    .slice(0, ceiling)
    .map(([v, n]) => `${v} ×${n}`)
}

function opaque(color: string): boolean {
  return !!color && color !== 'transparent' && !/rgba\(\s*\d+,\s*\d+,\s*\d+,\s*0\)/.test(color)
}

function luminance(color: string): number {
  const m = color.match(/\d+(\.\d+)?/g)
  if (!m || m.length < 3) return 1
  const [r, g, b] = m.slice(0, 3).map((v) => Number(v) / 255)
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function family(value: string): string {
  return value.split(',')[0].replace(/["']/g, '').trim()
}

function design(all: Element[], controls: Element[]): ChartDesign {
  const bodyStyle = getComputedStyle(document.body)
  const fonts: string[] = []
  const sizes: string[] = []
  const texts: string[] = []
  const backgrounds: string[] = []
  const accents: string[] = []
  const radii: string[] = []
  let shadows = false
  let sampled = 0
  for (const el of all) {
    if (sampled > 600) break
    if (!isElementVisible(el)) continue
    const style = getComputedStyle(el)
    const own = Array.from(el.childNodes).some((n) => n.nodeType === 3 && collapse(n.textContent).length > 0)
    if (own) {
      sampled++
      fonts.push(family(style.fontFamily))
      sizes.push(style.fontSize + ' ' + style.fontWeight)
      texts.push(style.color)
    }
    if (opaque(style.backgroundColor) && el !== document.body) backgrounds.push(style.backgroundColor)
    if (style.boxShadow && style.boxShadow !== 'none') shadows = true
  }
  for (const el of controls) {
    const style = getComputedStyle(el)
    const tag = el.tagName.toLowerCase()
    if (tag === 'button' || el.getAttribute('role') === 'button' || tag === 'input') {
      if (opaque(style.backgroundColor)) accents.push(style.backgroundColor)
      if (style.borderRadius && style.borderRadius !== '0px') radii.push(style.borderRadius)
    }
    if (tag === 'a') accents.push(style.color)
  }
  const columns: string[] = []
  for (const el of Array.from(document.body.children)) {
    if (el.closest(`[${HOST_ATTR}]`)) continue
    const style = getComputedStyle(el)
    if (style.display === 'grid') columns.push(`${el.tagName.toLowerCase()} grid ${style.gridTemplateColumns}`)
    else if (style.display === 'flex') columns.push(`${el.tagName.toLowerCase()} flex ${style.flexDirection}`)
  }
  const bg = opaque(bodyStyle.backgroundColor) ? bodyStyle.backgroundColor : 'rgb(255, 255, 255)'
  return {
    theme: luminance(bg) < 0.5 ? 'dark' : 'light',
    fonts: count(fonts, 4),
    sizes: count(sizes, 8),
    text: count(texts, 5),
    backgrounds: count([bg, ...backgrounds], 6),
    accents: count(accents, 5),
    radii: count(radii, 4),
    shadows,
    viewport: { w: window.innerWidth, h: window.innerHeight },
    page: { w: document.documentElement.scrollWidth, h: document.documentElement.scrollHeight },
    columns,
  }
}

function fieldsOf(form: Element): ChartField[] {
  const out: ChartField[] = []
  for (const el of form.querySelectorAll('input, select, textarea')) {
    const input = el as HTMLInputElement
    const type = el.tagName === 'INPUT' ? input.type || 'text' : el.tagName.toLowerCase()
    if (type === 'hidden' || type === 'submit' || type === 'button') continue
    const options = el.tagName === 'SELECT' ? Array.from((el as HTMLSelectElement).options).slice(0, 8).map((o) => collapse(o.text)) : []
    let label = name(el)
    if (el.tagName === 'SELECT' && label === Array.from((el as HTMLSelectElement).options).map((o) => collapse(o.text)).join('')) label = ''
    out.push({ label, type, required: input.required === true, options })
  }
  return out
}

function submitOf(form: Element): string {
  const button = form.querySelector('button[type="submit"], input[type="submit"], button:not([type])')
  return button ? name(button) : ''
}

export function chartPage(controls: Element[]): Chart {
  const all = pageElements()
  const landmarks = all.filter((e) => landmarkRole(e) !== '' && isElementVisible(e))
  const regions = new Map<Element | null, ChartRegion>()
  const regionFor = (el: Element): ChartRegion => {
    const owner = landmarkOf(el, landmarks)
    let region = regions.get(owner)
    if (!region) {
      region = { role: owner ? landmarkRole(owner) : 'page', name: owner ? regionName(owner) : '', headings: [], controls: [], forms: [], words: 0, signature: '', selector: owner ? stableSelector(owner) || owner.tagName.toLowerCase() : 'body' }
      regions.set(owner, region)
    }
    return region
  }
  for (const owner of landmarks) regionFor(owner.firstElementChild ?? owner)
  const headings: { level: number; text: string }[] = []
  for (const h of all.filter((e) => /^H[1-6]$/.test(e.tagName) && isElementVisible(e))) {
    const label = text(h)
    if (!label) continue
    headings.push({ level: Number(h.tagName[1]), text: label })
    regionFor(h).headings.push(label)
  }
  const links: ChartLink[] = []
  const seen = new Set<string>()
  for (const el of controls) {
    if (!isElementVisible(el)) continue
    const region = regionFor(el)
    const href = el instanceof HTMLAnchorElement ? el.getAttribute('href') : null
    region.controls.push({ role: role(el), name: name(el), tag: el.tagName.toLowerCase(), href, selector: stableSelector(el), classes: classesOf(el) })
    if (el instanceof HTMLAnchorElement && href && !href.startsWith('#') && !href.startsWith('javascript:')) {
      let internal = false
      try {
        internal = new URL(el.href, location.href).origin === location.origin
      } catch {
        internal = false
      }
      const key = el.href.split('#')[0]
      if (!seen.has(key)) {
        seen.add(key)
        links.push({ text: name(el), href: internal ? new URL(el.href).pathname + new URL(el.href).search : el.href, internal })
      }
    }
  }
  for (const form of all.filter((e) => e.tagName === 'FORM' && isElementVisible(e))) {
    regionFor(form.firstElementChild ?? form).forms.push({ name: name(form), fields: fieldsOf(form), submit: submitOf(form) })
  }
  const loose = all.filter((e) => /^(INPUT|SELECT|TEXTAREA)$/.test(e.tagName) && !e.closest('form') && isElementVisible(e))
  if (loose.length) {
    const byRegion = new Map<ChartRegion, Element[]>()
    for (const el of loose) {
      const region = regionFor(el)
      byRegion.set(region, [...(byRegion.get(region) ?? []), el])
    }
    for (const [region, els] of byRegion) {
      region.forms.push({ name: '', fields: els.flatMap((el) => fieldsOf(wrap(el))), submit: '' })
    }
  }
  for (const el of all) {
    if (!isElementVisible(el)) continue
    const own = Array.from(el.childNodes).filter((n) => n.nodeType === 3).map((n) => collapse(n.textContent)).join(' ')
    if (own) regionFor(el).words += own.split(' ').length
  }
  const images = all.filter((e) => e.tagName === 'IMG' && isElementVisible(e)).map((img) => ({ alt: collapse(img.getAttribute('alt')), named: !!collapse(img.getAttribute('alt')) }))
  for (const region of regions.values()) {
    region.signature = fnv(region.role + '|' + region.controls.map((c) => c.role + ':' + c.name).join(',') + '|' + region.forms.map((f) => f.fields.map((x) => x.label + ':' + x.type).join(',')).join(';'))
  }
  const fingerprint = fnv(Array.from(regions.values()).map((r) => r.signature).join('+') + '|' + headings.map((h) => h.level + h.text).join('/'))
  const meta = document.querySelector('meta[name="description"]')
  const counts: Record<string, number> = {
    headings: headings.length,
    links: links.length,
    buttons: controls.filter((e) => role(e) === 'button').length,
    fields: all.filter((e) => /^(INPUT|SELECT|TEXTAREA)$/.test(e.tagName)).length,
    images: images.length,
    regions: regions.size,
  }
  return {
    title: document.title,
    url: location.href,
    lang: document.documentElement.lang,
    description: collapse(meta?.getAttribute('content')),
    headings,
    regions: Array.from(regions.values()),
    links,
    images,
    design: design(all, controls),
    counts,
    fingerprint,
    census: census(controls, all),
  }
}

function wrap(el: Element): Element {
  const holder = { querySelectorAll: () => [el] } as unknown as Element
  return holder
}

export function fnv(text: string): string {
  let h = 0x811c9dc5
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i)
    h = Math.imul(h, 0x01000193) >>> 0
  }
  return h.toString(16).padStart(8, '0')
}

const TEST_ATTRS = ['data-testid', 'data-test', 'data-cy', 'data-qa', 'data-nim-name']

export function stableSelector(el: Element): string {
  for (const attr of TEST_ATTRS) {
    const v = el.getAttribute(attr)
    if (v) return `[${attr}="${v.replace(/"/g, '\\"')}"]`
  }
  if (el.id && !/\d{3,}|[0-9a-f]{8}-/.test(el.id)) return `#${CSS.escape(el.id)}`
  const label = el.getAttribute('aria-label')
  if (label) return `${el.tagName.toLowerCase()}[aria-label="${label.replace(/"/g, '\\"')}"]`
  const name = el.getAttribute('name')
  if (name && /^(INPUT|SELECT|TEXTAREA|BUTTON)$/.test(el.tagName)) return `${el.tagName.toLowerCase()}[name="${name}"]`
  const href = el.getAttribute('href')
  if (href && el.tagName === 'A' && !/^(#|javascript:)/.test(href)) return `a[href="${href.replace(/"/g, '\\"')}"]`
  return ''
}

const UTILITY = /^(?:[a-z0-9]+:)*-?(?:m[trblxy]?|p[trblxy]?|text|bg|border|rounded|flex|grid|gap|space|w|h|size|min|max|font|leading|tracking|items|justify|self|place|col|row|order|shadow|opacity|z|top|left|right|bottom|inset|overflow|truncate|whitespace|break|cursor|transition|duration|ease|delay|animate|ring|outline|fill|stroke|object|aspect|block|inline|hidden|absolute|relative|fixed|sticky|static|container|sr|underline|uppercase|lowercase|capitalize|italic|antialiased|select|pointer|divide|backdrop|blur|from|via|to|translate|scale|rotate|origin|line|list|decoration|basis|grow|shrink|table|content|visible|invisible|dark|group|peer|prose|tabular|not|isolate|clear|float|columns|indent|align|resize|appearance|will|accent|caret|scroll|snap|touch|filter|drop|mix|sm|md|lg|xl|2xl)(?:-|$|\[|\/)/

export function isUtility(c: string): boolean {
  return UTILITY.test(c) || /[[\]:/]/.test(c)
}

export function classesOf(el: Element): string[] {
  return Array.from(el.classList)
    .filter((c) => !isUtility(c))
    .filter((c) => !/^(is-|has-|js-|active|open|focus|hover|selected|disabled|hidden|visible)/.test(c) && !/\d{3,}|[0-9a-f]{6,}/.test(c) && !/^(svelte|css|sc|jsx|emotion|chakra|mui|styled)-/.test(c) && !/_[A-Za-z0-9]{5,}$/.test(c))
    .slice(0, 4)
}

export function census(controls: Element[], all: Element[]): Record<string, Record<string, number>> {
  const out: Record<string, Record<string, number>> = { button: {}, field: {}, link: {}, item: {}, heading: {} }
  const tally = (kind: string, el: Element) => {
    for (const c of classesOf(el)) out[kind][c] = (out[kind][c] ?? 0) + 1
  }
  for (const el of controls) {
    const tag = el.tagName.toLowerCase()
    const r = el.getAttribute('role')
    if (tag === 'button' || r === 'button' || (tag === 'input' && /^(button|submit)$/.test((el as HTMLInputElement).type))) tally('button', el)
    else if (/^(input|select|textarea)$/.test(tag) || r === 'textbox' || r === 'combobox') tally('field', el)
    else if (tag === 'a' || r === 'link') tally('link', el)
  }
  let items = 0
  for (const el of all) {
    const tag = el.tagName.toLowerCase()
    if ((tag === 'li' || tag === 'tr' || tag === 'article') && items++ < 400) tally('item', el)
    else if (/^h[1-6]$/.test(tag)) tally('heading', el)
  }
  for (const kind of Object.keys(out)) {
    const sorted = Object.entries(out[kind]).sort((a, b) => b[1] - a[1]).slice(0, 8)
    out[kind] = Object.fromEntries(sorted)
  }
  return out
}

import {
  type Box,
  HOST_ATTR,
  INTERACTIVE_ROLES,
  beginAriaCaches,
  box,
  collapse,
  contentOrigin,
  createTextMatcher,
  elementMatchesText,
  elementText,
  enclosingShadowRootOrDocument,
  endAriaCaches,
  frameOffset,
  frameOrigin,
  getAriaChecked,
  getChecked,
  getElementAccessibleDescription,
  getElementAccessibleName,
  getAriaDisabled,
  getAriaExpanded,
  getAriaLevel,
  getAriaPressed,
  getAriaRole,
  getAriaSelected,
  getElementLabels,
  getReadonly,
  inViewport,
  isElementHiddenForAria,
  isElementVisible,
  isInsideScope,
  kAriaCheckedRoles,
  kAriaExpandedRoles,
  kAriaLevelRoles,
  kAriaPressedRoles,
  kAriaSelectedRoles,
  labelsOf,
  name,
  normalizeWhiteSpace,
  parentElementOrShadowHost,
  queryAll,
  queryOne,
  role,
  roots,
  text,
  uniqueSelector,
} from './dom'
import { styles } from './styles'
import { type Clause, type Expect, parseTags } from './tags'
import { type Chart, chartPage } from './chart'
import { collect } from './collect'
import { audit } from './audit'
import { style, styleAt } from './design'
import { codegen as listen, codegenWanted } from './codegen'
import { describe, sourceOf, targets } from './source'
import { generateAriaTree, matchesAriaTemplate, renderAriaTree } from './aria'

export interface Options {
  cursorSize: number
  cursorStyle: 'arrow' | 'dot' | 'ring'
  cursorColor: string
  click: 'ripple' | 'pulse' | 'none'
  burst: 'none' | 'confetti' | 'emoji'
  burstWhen: string
  burstEmoji: string
  keysShow: boolean
  keysPosition: 'top' | 'bottom'
  captionPosition: 'top' | 'bottom'
  spotlightDim: number
  spotlightPad: number
  spotlightRadius: number
  tagPrefix: string
}

export interface Hit {
  box: Box
  cx: number
  cy: number
  role: string
  name: string
  tag: string
  href: string
}

export interface Mark extends Hit {
  ref: number
}

export interface Step {
  order: number
  action: string | null
  arg: string | null
  expect: Expect | null
  label: string | null
  handle: string | null
  css: string
}

export interface Test {
  id: string
  start: string | null
  steps: Step[]
}

export interface State extends Hit {
  visible: boolean
  stable: boolean
  enabled: boolean
  editable: boolean
  receives: boolean
  covered: string
}

export interface Probe {
  found: boolean
  value: unknown
}

export interface A11y {
  role: string
  name: string
  box: Box
  named: boolean
}

const options: Options = {
  cursorSize: 24,
  cursorStyle: 'arrow',
  cursorColor: '#111111',
  click: 'ripple',
  burst: 'none',
  burstWhen: 'click',
  burstEmoji: '🎉✨⭐💥🚀',
  keysShow: true,
  keysPosition: 'bottom',
  captionPosition: 'bottom',
  spotlightDim: 0.6,
  spotlightPad: 12,
  spotlightRadius: 8,
  tagPrefix: 'data-nim',
}

const SVG = 'http://www.w3.org/2000/svg'
const g = globalThis as { __nimonstrateVisible?: boolean }

let shown = g.__nimonstrateVisible === true
let hidden = false
let host: HTMLDivElement | null = null
let root: HTMLDivElement
let spot: SVGSVGElement
let hole: SVGRectElement
let dim: SVGRectElement
let cursorEl: HTMLDivElement
let keys: HTMLDivElement
let captionEl: HTMLDivElement
let marks: HTMLDivElement
let masks: HTMLDivElement
let captionTimer = 0
let pointX = 0
let pointY = 0
let lastSnapshot: Element[] = []
let spotlightBox: Box | null = null
let spotlightFrame = 0

function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls: string, parent?: Node): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag)
  e.className = cls
  parent?.appendChild(e)
  return e
}

function svg<K extends keyof SVGElementTagNameMap>(tag: K, attrs: Record<string, string>, parent?: Node): SVGElementTagNameMap[K] {
  const e = document.createElementNS(SVG, tag)
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v)
  parent?.appendChild(e)
  return e
}

function popover(action: 'showPopover' | 'hidePopover') {
  const h = host as unknown as Record<string, unknown> | null
  if (!h || typeof h[action] !== 'function') return
  try {
    ;(h[action] as () => void).call(host)
  } catch {
    return
  }
}

function attach(): boolean {
  if (host) return true
  const parent = document.documentElement
  if (!parent) return false
  host = document.createElement('div')
  host.setAttribute(HOST_ATTR, '')
  host.setAttribute('popover', 'manual')
  host.setAttribute(options.tagPrefix + '-ignore', '')
  host.style.cssText = 'pointer-events:none;position:fixed;inset:0;margin:0;border:0;padding:0;background:transparent;width:100vw;height:100vh;overflow:visible;'
  const shadow = host.attachShadow({ mode: 'closed' })
  const style = document.createElement('style')
  style.textContent = styles
  shadow.appendChild(style)
  root = el('div', 'root', shadow)
  spot = svg('svg', { class: 'spot', width: '100%', height: '100%' }, root)
  const defs = svg('defs', {}, spot)
  const mask = svg('mask', { id: 'hole', maskUnits: 'userSpaceOnUse', x: '0', y: '0', width: '100%', height: '100%' }, defs)
  svg('rect', { x: '0', y: '0', width: '100%', height: '100%', fill: '#fff' }, mask)
  hole = svg('rect', { class: 'hole', x: '0', y: '0', width: '0', height: '0', rx: '0', ry: '0', fill: '#000' }, mask)
  dim = svg('rect', { class: 'dim', x: '0', y: '0', width: '100%', height: '100%', mask: 'url(#hole)' }, spot)
  marks = el('div', 'marks', root)
  masks = el('div', 'masks', shadow)
  cursorEl = el('div', 'cursor', root)
  keys = el('div', 'keys', root)
  captionEl = el('div', 'caption', root)
  parent.appendChild(host)
  popover('showPopover')
  applyOptions()
  render()
  return true
}

function render() {
  root.classList.toggle('off', !shown)
  root.classList.toggle('hidden', hidden)
}

function applyOptions() {
  root.style.setProperty('--dim', String(options.spotlightDim))
  keys.className = `keys ${options.keysPosition}${options.keysShow ? '' : ' off'}`
  captionEl.className = `caption ${options.captionPosition}${captionEl.classList.contains('on') ? ' on' : ''}`
  drawCursorShape()
}

function drawCursorShape() {
  const size = options.cursorSize
  const color = options.cursorColor
  cursorEl.className = `cursor ${options.cursorStyle}${cursorEl.classList.contains('pressed') ? ' pressed' : ''}`
  cursorEl.replaceChildren()
  if (options.cursorStyle === 'arrow') {
    const s = svg('svg', { class: 'shape', viewBox: '-2 -2 20 26', width: String(size), height: String((size * 26) / 20) }, cursorEl)
    svg('path', { d: 'M0 0 L0 17 L4.5 13 L7.5 20 L10.5 18.5 L7.5 11.5 L13 11.5 Z', fill: color, stroke: '#fff', 'stroke-width': '1.5', 'stroke-linejoin': 'round' }, s)
    cursorEl.style.marginLeft = `${(-2 * size) / 20}px`
    cursorEl.style.marginTop = `${(-2 * size) / 20}px`
    return
  }
  const s = svg('svg', { class: 'shape', viewBox: '0 0 24 24', width: String(size), height: String(size) }, cursorEl)
  if (options.cursorStyle === 'dot') svg('circle', { cx: '12', cy: '12', r: '10', fill: color, stroke: '#fff', 'stroke-width': '2' }, s)
  else svg('circle', { cx: '12', cy: '12', r: '9.5', fill: 'none', stroke: color, 'stroke-width': '3' }, s)
  cursorEl.style.marginLeft = `${-size / 2}px`
  cursorEl.style.marginTop = `${-size / 2}px`
}

function configure(next: Partial<Options>): Options {
  Object.assign(options, next)
  if (attach()) applyOptions()
  return { ...options }
}

function show(visibleNow: boolean): boolean {
  shown = visibleNow
  g.__nimonstrateVisible = shown
  if (attach()) render()
  return shown
}

function hide(hiddenNow: boolean): boolean {
  hidden = hiddenNow
  if (attach()) render()
  return hidden
}

function raise(): boolean {
  if (!attach()) return false
  popover('hidePopover')
  popover('showPopover')
  return true
}

function cursor(x: number, y: number): void {
  if (!attach()) return
  pointX = x
  pointY = y
  cursorEl.style.transform = `translate(${x}px, ${y}px)`
}

function press(x: number, y: number): void {
  if (!attach()) return
  cursor(x, y)
  cursorEl.classList.add('pressed')
  if (bursts('click')) burst(x, y, 24)
  if (options.click === 'none') return
  const size = Math.max(options.cursorSize * 2, 36)
  const r = el('div', `ripple ${options.click}`, root)
  r.style.width = `${size}px`
  r.style.height = `${size}px`
  r.style.left = `${x}px`
  r.style.top = `${y}px`
  r.style.background = options.click === 'ripple' ? options.cursorColor : 'transparent'
  r.style.border = options.click === 'pulse' ? `3px solid ${options.cursorColor}` : '0'
  r.addEventListener('animationend', () => r.remove())
  setTimeout(() => r.remove(), 800)
}

function release(): void {
  if (!attach()) return
  cursorEl.classList.remove('pressed')
}

const CONFETTI = ['#f43f5e', '#f59e0b', '#22c55e', '#3b82f6', '#a855f7', '#ec4899', '#facc15']

function bursts(on: 'click' | 'keys'): boolean {
  return options.burst !== 'none' && options.burstWhen.split(',').some((w) => w.trim() === on)
}

function graphemes(value: string): string[] {
  return Array.from(new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(value), (s) => s.segment).filter((s) => s.trim())
}

function burst(x: number, y: number, count: number): void {
  if (!attach() || options.burst === 'none') return
  const emoji = options.burst === 'emoji' ? graphemes(options.burstEmoji) : []
  if (options.burst === 'emoji' && !emoji.length) return
  const layer = el('div', 'burst', root)
  layer.style.left = `${x}px`
  layer.style.top = `${y}px`
  for (let i = 0; i < count; i++) {
    const bit = el('span', `bit ${options.burst}`, layer)
    const angle = -Math.PI / 2 + (Math.random() - 0.5) * (options.burst === 'emoji' ? 1.4 : 2.2)
    const reach = 60 + Math.random() * 120
    const dx = Math.cos(angle) * reach
    const dy = Math.sin(angle) * reach
    const spin = (Math.random() - 0.5) * 900
    if (options.burst === 'emoji') {
      bit.textContent = emoji[Math.floor(Math.random() * emoji.length)]
      bit.style.fontSize = `${18 + Math.random() * 14}px`
    } else {
      bit.style.background = CONFETTI[i % CONFETTI.length]
      bit.style.width = `${5 + Math.random() * 5}px`
      bit.style.height = `${8 + Math.random() * 6}px`
    }
    if (typeof bit.animate !== 'function') continue
    const frames =
      options.burst === 'emoji'
        ? [
            { transform: 'translate(-50%, -50%) scale(.4)', opacity: 1 },
            { transform: `translate(calc(-50% + ${dx * 0.6}px), calc(-50% + ${dy * 0.8}px)) scale(1.1)`, opacity: 1, offset: 0.5 },
            { transform: `translate(calc(-50% + ${dx}px), calc(-50% + ${dy * 1.6}px)) scale(.9)`, opacity: 0 },
          ]
        : [
            { transform: 'translate(-50%, -50%) rotate(0deg)', opacity: 1 },
            { transform: `translate(calc(-50% + ${dx * 0.8}px), calc(-50% + ${dy}px)) rotate(${spin / 2}deg)`, opacity: 1, offset: 0.45 },
            { transform: `translate(calc(-50% + ${dx}px), calc(-50% + ${dy + 160}px)) rotate(${spin}deg)`, opacity: 0 },
          ]
    bit.animate(frames, { duration: 900 + Math.random() * 500, easing: 'cubic-bezier(.2,.7,.4,1)', fill: 'forwards' })
  }
  setTimeout(() => layer.remove(), 1500)
}

function keyBurst(count: number) {
  if (!bursts('keys')) return
  const b = options.keysShow ? keys.getBoundingClientRect() : null
  if (b && b.width > 0) burst(b.left + b.width / 2, b.top, count)
  else burst(pointX, pointY, count)
}

function cap(label: string, ms: number) {
  if (!options.keysShow) return
  const c = el('span', 'cap', keys)
  c.textContent = label
  requestAnimationFrame(() => c.classList.add('on'))
  setTimeout(() => {
    c.classList.add('fade')
    setTimeout(() => c.remove(), 300)
  }, ms)
}

function key(label: string): void {
  if (!attach()) return
  for (const part of collapse(label).split(' ')) if (part) cap(part, 1200)
  keyBurst(16)
}

function typed(char: string): void {
  if (!attach()) return
  cap(char === ' ' ? '␣' : char, 600)
  keyBurst(6)
}

function caption(value: string, ms: number): void {
  if (!attach()) return
  clearTimeout(captionTimer)
  if (!value) {
    captionEl.classList.remove('on')
    return
  }
  captionEl.textContent = value
  captionEl.classList.add('on')
  if (ms > 0) captionTimer = window.setTimeout(() => captionEl.classList.remove('on'), ms)
}

function setHole(b: Box, radius: number) {
  hole.setAttribute('x', String(b.x))
  hole.setAttribute('y', String(b.y))
  hole.setAttribute('width', String(b.w))
  hole.setAttribute('height', String(b.h))
  hole.setAttribute('rx', String(radius))
  hole.setAttribute('ry', String(radius))
}

function geometryTransitions(): boolean {
  return typeof CSS !== 'undefined' && typeof CSS.supports === 'function' && CSS.supports('x', '1px')
}

function setHoleStyle(b: Box, radius: number) {
  hole.style.setProperty('x', `${b.x}px`)
  hole.style.setProperty('y', `${b.y}px`)
  hole.style.setProperty('width', `${b.w}px`)
  hole.style.setProperty('height', `${b.h}px`)
  hole.style.setProperty('rx', `${radius}px`)
  hole.style.setProperty('ry', `${radius}px`)
}

function spotlight(target: Box | null, opts: Partial<{ pad: number; radius: number; dim: number }> = {}): void {
  if (!attach()) return
  cancelAnimationFrame(spotlightFrame)
  spot.style.setProperty('--dim', String(opts.dim ?? options.spotlightDim))
  if (!target) {
    spot.classList.remove('on')
    spotlightBox = null
    return
  }
  const pad = opts.pad ?? options.spotlightPad
  const radius = opts.radius ?? options.spotlightRadius
  const to = { x: target.x - pad, y: target.y - pad, w: target.w + pad * 2, h: target.h + pad * 2 }
  const from = spot.classList.contains('on') ? spotlightBox : null
  spot.classList.add('on')
  spotlightBox = to
  if (geometryTransitions()) {
    if (from) {
      setHoleStyle(to, radius)
      return
    }
    hole.style.transition = 'none'
    setHoleStyle(to, radius)
    getComputedStyle(hole).getPropertyValue('x')
    hole.style.transition = ''
    return
  }
  if (!from) {
    setHole(to, radius)
    return
  }
  const started = performance.now()
  const tick = (now: number) => {
    const t = Math.min(1, (now - started) / 300)
    const e = 1 - Math.pow(1 - t, 3)
    setHole({ x: from.x + (to.x - from.x) * e, y: from.y + (to.y - from.y) * e, w: from.w + (to.w - from.w) * e, h: from.h + (to.h - from.h) * e }, radius)
    if (t < 1) spotlightFrame = requestAnimationFrame(tick)
  }
  spotlightFrame = requestAnimationFrame(tick)
}

let dirty = true
let indexed: Element[] = []
let observed = new WeakSet<Node>()
const observer = typeof MutationObserver === 'function' ? new MutationObserver(() => (dirty = true)) : null

function selector(): string {
  return `a[href],button,input,select,textarea,summary,[role],[tabindex],[contenteditable],[${options.tagPrefix}-click]`
}

function observe(node: Node) {
  if (!observer || observed.has(node)) return
  observed.add(node)
  observer.observe(node, { childList: true, subtree: true, attributes: true, attributeFilter: ['role', 'tabindex', 'href', 'contenteditable', 'hidden', 'style', 'class', options.tagPrefix, `${options.tagPrefix}-click`, `${options.tagPrefix}-ignore`] })
}

function indexable(e: Element): boolean {
  if (e.closest(`[${HOST_ATTR}],[${options.tagPrefix}-ignore]`)) return false
  const tag = e.tagName.toLowerCase()
  if (tag === 'input' && (e.getAttribute('type') ?? '').toLowerCase() === 'hidden') return false
  if (e.hasAttribute('role') && !INTERACTIVE_ROLES.has(role(e))) {
    return e.hasAttribute('tabindex') || e.hasAttribute('contenteditable') || e.hasAttribute(`${options.tagPrefix}-click`) || e.matches('a[href],button,input,select,textarea,summary')
  }
  return true
}

function rebuild() {
  observe(document)
  const sel = selector()
  indexed = []
  for (const r of roots()) {
    observe(r)
    for (const e of r.querySelectorAll(sel)) if (indexable(e)) indexed.push(e)
  }
  dirty = false
}

function pointerElements(doc: Document): Element[] {
  const sel = selector()
  const out: Element[] = []
  const margin = Math.max(window.innerWidth, window.innerHeight)
  for (const r of roots(doc)) {
    for (const e of r.querySelectorAll('*')) {
      if (e.matches(sel) || e.closest(sel) || !indexable(e)) continue
      if (!inViewport(box(e), margin)) continue
      if (getComputedStyle(e).cursor !== 'pointer') continue
      const parent = e.parentElement
      if (parent && getComputedStyle(parent).cursor === 'pointer') continue
      out.push(e)
    }
  }
  return out
}

function clickables(doc: Document = document): Element[] {
  if (doc === document && dirty) rebuild()
  beginAriaCaches()
  try {
    const listed = doc === document ? indexed : roots(doc).flatMap((r) => [...r.querySelectorAll(selector())].filter(indexable))
    const seen = new Set<Element>(listed)
    const out = listed.filter(isElementVisible)
    for (const e of pointerElements(doc)) if (!seen.has(e) && isElementVisible(e)) out.push(e)
    return out
  } finally {
    endAriaCaches()
  }
}

function hit(e: Element): Hit {
  const b = box(e)
  return { box: b, cx: b.x + b.w / 2, cy: b.y + b.h / 2, role: role(e) || 'generic', name: name(e), tag: e.tagName.toLowerCase(), href: e instanceof HTMLAnchorElement ? e.href : '' }
}

function scrollTo(e: Element) {
  if (typeof e.scrollIntoView !== 'function') return
  const b = box(e)
  if (b.w > 0 && b.h > 0 && b.x >= 0 && b.y >= 0 && b.x + b.w <= window.innerWidth && b.y + b.h <= window.innerHeight) return
  try {
    e.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' })
  } catch {
    return
  }
}

function unquote(value: string): string {
  const q = value[0]
  return (q === '"' || q === "'") && value.endsWith(q) && value.length >= 2 ? value.slice(1, -1) : value
}

type Scope = Element[] | null

function docOf(scope: Scope): Document {
  return scope?.[0]?.ownerDocument ?? document
}

function uniq(list: Element[]): Element[] {
  return [...new Set(list)]
}

function within(list: Element[], scope: Scope): Element[] {
  return scope ? list.filter((e) => scope.some((s) => s !== e && isInsideScope(s, e))) : list
}

function byName(candidates: Element[], wanted: string | null, exact: boolean, includeHidden = false): Element[] {
  if (wanted === null) return candidates
  const sought = normalizeWhiteSpace(wanted)
  const named = (e: Element) => normalizeWhiteSpace(name(e, includeHidden))
  const same = candidates.filter((e) => named(e) === sought)
  if (exact) return same
  const lower = sought.toLowerCase()
  return uniq([...same, ...candidates.filter((e) => named(e).toLowerCase().includes(lower))])
}

function matching(candidates: Element[], read: (e: Element) => string, wanted: string): Element[] {
  const lower = wanted.toLowerCase()
  return uniq([...candidates.filter((e) => read(e) === wanted), ...candidates.filter((e) => read(e).toLowerCase().includes(lower))])
}

function byText(wanted: string, scope: Scope): Element[] {
  const matcher = createTextMatcher(wanted)
  const all = within(queryAll('*', docOf(scope)), scope)
  const listed = within(clickables(docOf(scope)), scope)
  return uniq(
    matcher.tiers.flatMap((tier) => [
      ...all.filter((e) => isElementVisible(e) && elementMatchesText(e, tier) === 'self'),
      ...listed.filter((e) => {
        const n = normalizeWhiteSpace(name(e))
        return tier({ full: n, normalized: n, immediate: [n] })
      }),
    ]),
  )
}

function byLabel(wanted: string, scope: Scope): Element[] {
  const matcher = createTextMatcher(wanted)
  const all = within(queryAll('*', docOf(scope)), scope)
  return uniq(matcher.tiers.flatMap((tier) => all.filter((e) => getElementLabels(e).some(tier))))
}

function byAttribute(attr: string, wanted: string, scope: Scope): Element[] {
  return within(matching(queryAll(`[${attr}]`, docOf(scope)), (e) => collapse(e.getAttribute(attr)), wanted), scope)
}

interface RoleQuery {
  role: string
  name: string | null
  exact: boolean
  checked?: boolean | 'mixed'
  pressed?: boolean | 'mixed'
  selected?: boolean
  expanded?: boolean
  level?: number
  disabled?: boolean
  includeHidden: boolean
}

const roleAttributes = ['checked', 'disabled', 'exact', 'expanded', 'include-hidden', 'level', 'name', 'pressed', 'selected']

function roleOnly(attribute: string, roles: string[], role: string) {
  if (!roles.includes(role)) throw new Error(`"${attribute}" attribute is only supported for roles: ${roles.slice().sort().map((r) => `"${r}"`).join(', ')}`)
}

function roleFlag(attribute: string, value: string, allowed: (boolean | 'mixed')[]): boolean | 'mixed' {
  const parsed = value === 'mixed' ? 'mixed' : value === 'true' ? true : value === 'false' ? false : undefined
  if (parsed === undefined || !allowed.includes(parsed)) throw new Error(`"${attribute}" must be one of ${allowed.map((v) => JSON.stringify(v)).join(', ')}`)
  return parsed
}

function roleQuery(role: string, attrs: Map<string, string>): RoleQuery {
  const query: RoleQuery = { role: role.toLowerCase(), name: attrs.get('name') ?? null, exact: attrs.get('exact') === 'true', includeHidden: false }
  for (const [attribute, value] of attrs) {
    switch (attribute) {
      case 'checked':
        roleOnly(attribute, kAriaCheckedRoles, query.role)
        query.checked = roleFlag(attribute, value, [true, false, 'mixed'])
        break
      case 'pressed':
        roleOnly(attribute, kAriaPressedRoles, query.role)
        query.pressed = roleFlag(attribute, value, [true, false, 'mixed'])
        break
      case 'selected':
        roleOnly(attribute, kAriaSelectedRoles, query.role)
        query.selected = roleFlag(attribute, value, [true, false]) as boolean
        break
      case 'expanded':
        roleOnly(attribute, kAriaExpandedRoles, query.role)
        query.expanded = roleFlag(attribute, value, [true, false]) as boolean
        break
      case 'level':
        roleOnly(attribute, kAriaLevelRoles, query.role)
        if (value === '' || Number.isNaN(Number(value))) throw new Error('"level" attribute must be compared to a number')
        query.level = Number(value)
        break
      case 'disabled':
        query.disabled = roleFlag(attribute, value, [true, false]) as boolean
        break
      case 'include-hidden':
        query.includeHidden = roleFlag(attribute, value, [true, false]) as boolean
        break
      case 'name':
      case 'exact':
        break
      default:
        throw new Error(`Unknown attribute "${attribute}", must be one of ${roleAttributes.map((a) => `"${a}"`).join(', ')}.`)
    }
  }
  return query
}

function hasRole(e: Element, q: RoleQuery): boolean {
  if ((getAriaRole(e) || 'generic') !== q.role) return false
  if (q.selected !== undefined && getAriaSelected(e) !== q.selected) return false
  if (q.checked !== undefined && getAriaChecked(e) !== q.checked) return false
  if (q.pressed !== undefined && getAriaPressed(e) !== q.pressed) return false
  if (q.expanded !== undefined && getAriaExpanded(e) !== q.expanded) return false
  if (q.level !== undefined && getAriaLevel(e) !== q.level) return false
  if (q.disabled !== undefined && getAriaDisabled(e) !== q.disabled) return false
  return q.includeHidden || !isElementHiddenForAria(e)
}

function byRole(spec: string, scope: Scope): Element[] {
  const m = /^([\w-]+)\s*((?:\[[^\]]*\]\s*)*)$/.exec(spec.trim())
  if (!m) return []
  const attrs = new Map<string, string>()
  for (const a of m[2].matchAll(/\[\s*([\w-]+)\s*(?:=\s*("[^"]*"|'[^']*'|[^\]]*?))?\s*\]/g)) attrs.set(a[1], a[2] === undefined ? 'true' : unquote(a[2].trim()))
  const query = roleQuery(m[1], attrs)
  const named = (list: Element[]) => byName(list, query.name, query.exact, query.includeHidden)
  const listed = named(within(clickables(docOf(scope)).filter((e) => hasRole(e, query)), scope))
  if (query.role === 'generic') return listed
  return uniq([...listed, ...named(within(queryAll('*', docOf(scope)).filter((e) => hasRole(e, query)), scope))])
}

function byStep(spec: string): Element[] {
  const hash = spec.lastIndexOf('#')
  if (hash < 0) return []
  const id = spec.slice(0, hash)
  const n = Number(spec.slice(hash + 1))
  const all = tests()
  const test = all.find((t) => t.id === id) ?? all.find((t) => t.id.endsWith(`/${id}`))
  const step = test?.steps.find((s) => s.order === n)
  const found = step ? queryOne(step.css) : null
  return found ? [found] : []
}

function byXPath(expression: string, scope: Scope): Element[] {
  const out: Element[] = []
  try {
    const doc = docOf(scope)
    const result = doc.evaluate(expression, doc, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null)
    for (let i = 0; i < result.snapshotLength; i++) {
      const node = result.snapshotItem(i)
      if (node instanceof Element) out.push(node)
    }
  } catch {
    return []
  }
  return within(out, scope)
}

function split(target: string): string[] {
  const parts: string[] = []
  let quote = ''
  let depth = 0
  let start = 0
  for (let i = 0; i < target.length; i++) {
    const c = target[i]
    if (quote) {
      if (c === quote) quote = ''
    } else if (c === '"' || c === "'") {
      quote = c
    } else if (c === '[') {
      depth++
    } else if (c === ']') {
      depth--
    } else if (depth === 0 && target.startsWith('>>', i)) {
      parts.push(target.slice(start, i).trim())
      start = i + 2
      i++
    }
  }
  parts.push(target.slice(start).trim())
  return parts.filter(Boolean)
}

function narrow(part: string, list: Element[]): Element[] | null {
  const eq = part.indexOf('=')
  const kind = (eq < 0 ? part : part.slice(0, eq)).trim()
  const value = eq < 0 ? '' : unquote(part.slice(eq + 1).trim())
  switch (kind) {
    case 'first':
      return list.slice(0, 1)
    case 'last':
      return list.slice(-1)
    case 'nth': {
      const n = Number(value)
      const picked = n < 0 ? list[list.length + n] : list[n]
      return picked ? [picked] : []
    }
    case 'visible':
      return list.filter((e) => isElementVisible(e) === (value !== 'false'))
    case 'has-text': {
      const { match } = createTextMatcher(part.slice(eq + 1).trim())
      return list.filter((e) => match(elementText(e)))
    }
    case 'has-not-text': {
      const { match } = createTextMatcher(part.slice(eq + 1).trim())
      return list.filter((e) => !match(elementText(e)))
    }
    case 'has':
      return list.filter((e) => locate(part.slice(eq + 1).trim(), [e]).length > 0)
    case 'has-not':
      return list.filter((e) => locate(part.slice(eq + 1).trim(), [e]).length === 0)
  }
  return null
}

function search(part: string, scope: Scope): Element[] {
  const eq = part.indexOf('=')
  if (eq < 0) return byText(part, scope)
  const kind = part.slice(0, eq).trim()
  const value = part.slice(eq + 1).trim()
  switch (kind) {
    case 'nim':
      return within(queryAll(`[${options.tagPrefix}-name]`, docOf(scope)).filter((e) => e.getAttribute(`${options.tagPrefix}-name`) === unquote(value)), scope)
    case 'testid':
      return within(queryAll('[data-testid]', docOf(scope)).filter((e) => e.getAttribute('data-testid') === unquote(value)), scope)
    case 'step':
      return byStep(value)
    case 'role':
      return byRole(value, scope)
    case 'text':
      return byText(value, scope)
    case 'label':
      return byLabel(value, scope)
    case 'placeholder':
      return byAttribute('placeholder', unquote(value), scope)
    case 'alt':
      return byAttribute('alt', unquote(value), scope)
    case 'title':
      return byAttribute('title', unquote(value), scope)
    case 'css':
      return within(queryAll(value, docOf(scope)), scope)
    case 'xpath':
      return byXPath(value, scope)
    case 'ref': {
      const n = Number(value) - 1
      const kept = lastSnapshot[n]
      const found = kept?.isConnected ? kept : (ordered()[n]?.e ?? null)
      return found ? within([found], scope) : []
    }
    default:
      return byText(part, scope)
  }
}

export interface Crossing {
  owner: string
  rest: string
  x: number
  y: number
}

const framed = new WeakSet<Window>()

function listenFrame(view: Window | null) {
  if (!view || framed.has(view)) return
  framed.add(view)
  for (const type of interceptedEvents) view.addEventListener(type, intercept, { capture: true, passive: false })
}

function walk(target: string, scope: Scope): { found: Element[]; crossing: Crossing | null } {
  beginAriaCaches()
  try {
    const parts = split(target)
    let current = scope
    let entered = false
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i]
      if (part === 'enter-frame') {
        const owner = current?.[0]
        if (!owner) return { found: [], crossing: null }
        if (owner.nodeName !== 'IFRAME' && owner.nodeName !== 'FRAME') throw new Error(`${parts.slice(0, i).join(' >> ')} resolved to <${owner.nodeName.toLowerCase()}>, <iframe> was expected`)
        const inner = (owner as HTMLIFrameElement).contentDocument
        if (!inner?.documentElement) {
          const at = contentOrigin(owner)
          return { found: [], crossing: { owner: parts.slice(0, i).join(' >> '), rest: parts.slice(i + 1).join(' >> '), x: at.x, y: at.y } }
        }
        listenFrame(inner.defaultView)
        current = [inner.documentElement]
        entered = true
        continue
      }
      const narrowed = current && !entered ? narrow(part, current) : null
      current = narrowed ?? search(part, current)
      entered = false
      if (!current.length) return { found: [], crossing: null }
    }
    return { found: entered ? [] : (current ?? []), crossing: null }
  } finally {
    endAriaCaches()
  }
}

function locate(target: string, scope: Scope = null): Element[] {
  return walk(target, scope).found
}

function crossing(target: string): Crossing | null {
  attach()
  return walk(target.trim(), null).crossing
}

function offset(x: number, y: number): void {
  frameOffset.x = x
  frameOffset.y = y
}

function find(target: string): Element | null {
  return locate(target.trim())[0] ?? null
}

function resolve(target: string): Hit | null {
  attach()
  const e = find(target)
  if (!e) return null
  scrollTo(e)
  return hit(e)
}

function count(target: string): number {
  attach()
  return locate(target.trim()).length
}

function element(target: string): Element | null {
  attach()
  const point = /^@\s*(-?[\d.]+)\s*,\s*(-?[\d.]+)\s*$/.exec(target.trim())
  if (!point) return find(target)
  return document.elementsFromPoint(Number(point[1]), Number(point[2])).find((e) => !e.closest(`[${HOST_ATTR}]`)) ?? null
}

function enabled(e: Element): boolean {
  return !e.matches(':disabled') && !e.closest('[aria-disabled="true"]')
}

function editable(e: Element): boolean {
  if (!enabled(e)) return false
  const readonly = getReadonly(e)
  return readonly !== 'error' && !readonly
}

function retarget(e: Element): Element {
  if (e.matches('input, textarea, select') || (e as HTMLElement).isContentEditable) return e
  return e.closest('button, [role=button], a, [role=link]') ?? e
}

function expectHitTarget(x: number, y: number, target: Element): Element | null {
  const chain: (Document | ShadowRoot)[] = []
  let parentElement: Element | undefined = target
  while (parentElement) {
    const root = enclosingShadowRootOrDocument(parentElement)
    if (!root) break
    chain.push(root)
    if (root.nodeType === 9) break
    parentElement = (root as ShadowRoot).host
  }
  let hitElement: Element | undefined
  for (let index = chain.length - 1; index >= 0; index--) {
    const root = chain[index]
    const elements = root.elementsFromPoint(x, y)
    const singleElement = root.elementFromPoint(x, y)
    if (singleElement && elements[0] && parentElementOrShadowHost(singleElement) === elements[0] && getComputedStyle(singleElement).display === 'contents') elements.unshift(singleElement)
    if (elements[0] && elements[0].shadowRoot === root && elements[1] === singleElement) elements.shift()
    const innerElement = elements[0]
    if (!innerElement) break
    hitElement = innerElement
    if (index && innerElement !== (chain[index - 1] as ShadowRoot).host) break
  }
  const hitParents: Element[] = []
  while (hitElement && hitElement !== target) {
    hitParents.push(hitElement)
    hitElement = hitElement.assignedSlot ?? parentElementOrShadowHost(hitElement)
  }
  if (hitElement === target) return null
  return hitParents[0] ?? target.ownerDocument.documentElement
}

function covering(e: Element, x: number, y: number): Element | null {
  let target = retarget(e)
  for (let first = true; ; first = false) {
    const at = frameOrigin(target.ownerDocument)
    const miss = expectHitTarget(x - at.x, y - at.y, target)
    if (miss) {
      const label = first ? (miss.closest('label') as HTMLLabelElement | null) : null
      return label !== null && (label.control === e || label.contains(e)) ? null : miss
    }
    const owner = target.ownerDocument !== document ? target.ownerDocument.defaultView?.frameElement : null
    if (!owner) return null
    target = owner
  }
}

function nextFrame(callback: () => void) {
  if (document.hidden) setTimeout(callback, 16)
  else requestAnimationFrame(callback)
}

function stable(e: Element): Promise<boolean> {
  return new Promise((resolve) => {
    const timer = setTimeout(() => resolve(false), 1000)
    let last: Box | null = null
    const frame = () => {
      const b = box(e)
      if (last) {
        clearTimeout(timer)
        resolve(last.x === b.x && last.y === b.y && last.w === b.w && last.h === b.h)
        return
      }
      last = b
      nextFrame(frame)
    }
    nextFrame(frame)
  })
}

async function state(target: string): Promise<State | null> {
  attach()
  const e = find(target)
  if (!e) return null
  scrollTo(e)
  const steady = await stable(e)
  const h = hit(e)
  const shown = isElementVisible(e) && h.box.w > 0 && h.box.h > 0
  const miss = shown ? covering(e, h.cx, h.cy) : null
  return { ...h, visible: shown, stable: steady, enabled: enabled(e), editable: editable(e), receives: shown && !miss, covered: miss ? uniqueSelector(miss) : '' }
}

interface Interception {
  element: Element
  seen: boolean
  covered: string
}

const interceptedEvents = ['mousedown', 'mouseup', 'pointerdown', 'pointerup', 'click', 'auxclick', 'dblclick', 'contextmenu']

let interception: Interception | null = null

function intercept(event: Event) {
  if (!interception || !event.isTrusted) return
  if (!interception.seen) {
    const point = event as MouseEvent
    const at = frameOrigin((event.target as Node | null)?.ownerDocument ?? document)
    const miss = covering(interception.element, point.clientX + at.x, point.clientY + at.y)
    interception.seen = true
    interception.covered = miss ? uniqueSelector(miss) : ''
  }
  if (!interception.covered) return
  event.preventDefault()
  event.stopPropagation()
  event.stopImmediatePropagation()
}

function setupHitTargetInterceptor(target: string, x: number, y: number): string {
  attach()
  const e = find(target)
  if (!e) return 'it is gone'
  const miss = covering(e, x, y)
  if (miss) return `another element, ${uniqueSelector(miss)}, would receive the click`
  interception = { element: e, seen: false, covered: '' }
  return ''
}

function stopHitTargetInterceptor(): string {
  const covered = interception?.covered ?? ''
  interception = null
  return covered ? `another element, ${covered}, received the click` : ''
}

function followLabel(e: Element): Element {
  if (e.matches('a, input, textarea, button, select, [role=link], [role=button], [role=checkbox], [role=switch], [role=radio]') || (e as HTMLElement).isContentEditable) return e
  return (e.closest('label') as HTMLLabelElement | null)?.control ?? e
}

function viewportRatio(e: Element): Promise<number> {
  return new Promise((resolve) => {
    const observer = new IntersectionObserver((entries) => {
      resolve(entries[0].intersectionRatio)
      observer.disconnect()
    })
    observer.observe(e)
  })
}

function property(e: Element, path: string): unknown {
  let current: unknown = e
  const keys = path.split('.')
  for (const key of keys.slice(0, -1)) {
    if (typeof current !== 'object' || current === null || !(key in current)) return undefined
    current = (current as Record<string, unknown>)[key]
  }
  const value = (current as Record<string, unknown> | null)?.[keys[keys.length - 1]]
  try {
    return value === undefined ? undefined : JSON.parse(JSON.stringify(value))
  } catch {
    return String(value)
  }
}

function texts(target: string, inner: boolean): string[] {
  attach()
  return locate(target.trim()).map((e) => (inner ? (e as HTMLElement).innerText : elementText(e).full))
}

function classes(target: string): string[] {
  attach()
  return locate(target.trim()).map((e) => e.classList.toString())
}

async function probe(target: string, what: string, arg: string): Promise<Probe> {
  attach()
  const e = find(target)
  if (!e) return { found: false, value: null }
  const input = e as HTMLInputElement
  switch (what) {
    case 'text':
      return { found: true, value: arg === 'inner' ? (e as HTMLElement).innerText : elementText(e).full }
    case 'value': {
      const field = followLabel(e) as HTMLInputElement
      if (!['INPUT', 'TEXTAREA', 'SELECT'].includes(field.nodeName)) throw new Error('Not an input element')
      return { found: true, value: field.value }
    }
    case 'values': {
      const field = followLabel(e) as HTMLSelectElement
      if (field.nodeName !== 'SELECT' || !field.multiple) throw new Error('Not a select element with a multiple attribute')
      return { found: true, value: [...field.selectedOptions].map((option) => option.value) }
    }
    case 'id':
      return { found: true, value: e.id }
    case 'role':
      return { found: true, value: getAriaRole(e) || '' }
    case 'accessible-name':
      return { found: true, value: getElementAccessibleName(e, false) }
    case 'accessible-description':
      return { found: true, value: getElementAccessibleDescription(e, false) }
    case 'js-property':
      return { found: true, value: property(e, arg) ?? null }
    case 'empty':
      if (e.nodeName === 'INPUT' || e.nodeName === 'TEXTAREA') return { found: true, value: !input.value }
      return { found: true, value: !e.textContent?.trim() }
    case 'in-viewport':
      return { found: true, value: await viewportRatio(e) }
    case 'indeterminate': {
      const checked = getChecked(followLabel(e), true)
      if (checked === 'error') throw new Error('Not a checkbox or radio button')
      return { found: true, value: checked === 'mixed' }
    }
    case 'attr':
      return { found: true, value: e.getAttribute(arg) }
    case 'class':
      return { found: true, value: e.getAttribute('class') ?? '' }
    case 'css':
      return { found: true, value: getComputedStyle(e).getPropertyValue(arg).trim() }
    case 'checked': {
      const checked = getChecked(followLabel(e), false)
      return { found: true, value: checked === 'error' ? 'error' : checked }
    }
    case 'visible':
      return { found: true, value: isElementVisible(e) }
    case 'enabled':
      return { found: true, value: enabled(e) }
    case 'editable':
      return { found: true, value: editable(e) }
    case 'focused': {
      const active = (e.getRootNode() as Document | ShadowRoot).activeElement
      return { found: true, value: active === e || e.contains(active) }
    }
  }
  return { found: true, value: null }
}

function aria(target: string): string | null {
  attach()
  const e = target === '' || target === 'page' ? document.body : find(target)
  return e ? renderAriaTree(generateAriaTree(e)) : null
}

function matchAria(target: string, expected: string): { found: boolean; matches: boolean; received: string } {
  attach()
  const e = target === '' || target === 'page' ? document.body : find(target)
  if (!e) return { found: false, matches: false, received: '' }
  return { found: true, ...matchesAriaTemplate(e, expected) }
}

function mask(targets: string[], color: string): number {
  if (!attach()) return 0
  masks.replaceChildren()
  let drawn = 0
  for (const target of targets) {
    for (const e of locate(target.trim())) {
      const b = box(e)
      const one = el('div', 'mask', masks)
      one.style.cssText = `left:${b.x}px;top:${b.y}px;width:${b.w}px;height:${b.h}px;background:${color}`
      drawn++
    }
  }
  return drawn
}

let screenshotCleanup: (() => void)[] = []

function prepareForScreenshots(disableAnimations: boolean, hideCaret: boolean): void {
  cleanupScreenshots()
  const all = roots()
  if (hideCaret) {
    const kept = new Map<HTMLElement, { value: string; priority: string }>()
    for (const r of all) {
      for (const e of r.querySelectorAll<HTMLElement>('input,textarea,[contenteditable]')) {
        kept.set(e, { value: e.style.getPropertyValue('caret-color'), priority: e.style.getPropertyPriority('caret-color') })
        e.style.setProperty('caret-color', 'transparent', 'important')
      }
    }
    screenshotCleanup.push(() => {
      for (const [e, value] of kept) e.style.setProperty('caret-color', value.value, value.priority)
    })
  }
  if (!disableAnimations) return
  const resume = new Set<Animation>()
  const handle = (r: Document | ShadowRoot) => {
    if (typeof r.getAnimations !== 'function') return
    for (const animation of r.getAnimations()) {
      if (!animation.effect || animation.playbackRate === 0 || resume.has(animation)) continue
      if (Number.isFinite(animation.effect.getComputedTiming().endTime)) {
        try {
          animation.finish()
        } catch {
          continue
        }
      } else {
        try {
          animation.cancel()
          resume.add(animation)
        } catch {
          continue
        }
      }
    }
  }
  for (const r of all) {
    const onRoot = () => handle(r)
    onRoot()
    r.addEventListener('transitionrun', onRoot)
    r.addEventListener('animationstart', onRoot)
    screenshotCleanup.push(() => {
      r.removeEventListener('transitionrun', onRoot)
      r.removeEventListener('animationstart', onRoot)
    })
  }
  screenshotCleanup.push(() => {
    for (const animation of resume) {
      try {
        animation.play()
      } catch {
        continue
      }
    }
  })
}

function cleanupScreenshots(): void {
  for (const cleanup of screenshotCleanup) cleanup()
  screenshotCleanup = []
}

function locator(e: Element): string {
  const quote = (value: string) => JSON.stringify(value)
  const first = (target: string) => find(target) === e
  const testid = e.getAttribute('data-testid')
  if (testid && first(`testid=${quote(testid)}`)) return `testid=${quote(testid)}`
  const handle = e.getAttribute(`${options.tagPrefix}-name`)
  if (handle && first(`nim=${quote(handle)}`)) return `nim=${quote(handle)}`
  const r = role(e)
  const n = name(e)
  if (r && n && n.length <= 60 && first(`role=${r}[name=${quote(n)}]`)) return `role=${r}[name=${quote(n)}]`
  for (const l of labelsOf(e)) {
    const t = collapse(l.textContent)
    if (t && t.length <= 60 && first(`label=${quote(t)}`)) return `label=${quote(t)}`
  }
  const placeholder = collapse(e.getAttribute('placeholder'))
  if (placeholder && first(`placeholder=${quote(placeholder)}`)) return `placeholder=${quote(placeholder)}`
  const t = text(e)
  if (t && t.length <= 40 && first(`text=${quote(t)}`)) return `text=${quote(t)}`
  return `css=${uniqueSelector(e)}`
}

function codegen(on: boolean): boolean {
  return listen(on, locator, options.tagPrefix)
}

function ordered(): { e: Element; h: Hit }[] {
  beginAriaCaches()
  try {
    return clickables()
      .map((e) => ({ e, h: hit(e) }))
      .filter(({ h }) => inViewport(h.box))
      .sort((a, b) => Math.round(a.h.box.y / 4) - Math.round(b.h.box.y / 4) || a.h.box.x - b.h.box.x)
  } finally {
    endAriaCaches()
  }
}

function snapshot(opts: Partial<{ marks: boolean }> = {}): Mark[] {
  if (!attach()) return []
  clear()
  const entries = ordered()
  lastSnapshot = entries.map(({ e }) => e)
  const out = entries.map(({ h }, i) => ({ ref: i + 1, ...h }))
  if (opts.marks) {
    for (const m of out) {
      const frame = el('div', 'mark-box', marks)
      frame.style.transform = `translate(${m.box.x}px, ${m.box.y}px)`
      frame.style.width = `${m.box.w}px`
      frame.style.height = `${m.box.h}px`
      const badge = el('div', 'mark', marks)
      badge.textContent = String(m.ref)
      badge.style.transform = `translate(${m.box.x - 2}px, ${m.box.y - 2}px)`
    }
  }
  return out
}

function clear(): void {
  if (!attach()) return
  marks.replaceChildren()
}

function tests(): Test[] {
  const prefix = options.tagPrefix
  const byId = new Map<string, { start: string | null; steps: Step[]; seq: number[] }>()
  for (const e of queryAll(`[${prefix}]`)) {
    const clauses: Clause[] = parseTags(e.getAttribute(prefix) ?? '')
    const label = e.getAttribute(`${prefix}-label`)
    const handle = e.getAttribute(`${prefix}-name`)
    const start = e.getAttribute(`${prefix}-start`)
    const css = uniqueSelector(e)
    for (const c of clauses) {
      let t = byId.get(c.test)
      if (!t) {
        t = { start: null, steps: [], seq: [] }
        byId.set(c.test, t)
      }
      if (start && !t.start) t.start = start
      t.steps.push({ order: c.order ?? Number.NaN, action: c.action, arg: c.arg, expect: c.expect, label, handle, css })
      t.seq.push(t.steps.length - 1)
    }
  }
  const out: Test[] = []
  for (const [id, t] of byId) {
    const explicit = t.steps.filter((s) => !Number.isNaN(s.order)).sort((a, b) => a.order - b.order)
    let next = explicit.length ? explicit[explicit.length - 1].order + 1 : 1
    const implicit = t.steps.filter((s) => Number.isNaN(s.order)).map((s) => ({ ...s, order: next++ }))
    out.push({ id, start: t.start, steps: [...explicit, ...implicit] })
  }
  return out.sort((a, b) => a.id.localeCompare(b.id))
}

function a11y(): A11y[] {
  attach()
  beginAriaCaches()
  try {
    return clickables().map((e) => {
      const n = name(e)
      return { role: role(e), name: n, box: box(e), named: n !== '' }
    })
  } finally {
    endAriaCaches()
  }
}

function rects(selectors: string[]): Box[] {
  const out: Box[] = []
  for (const s of selectors) for (const e of queryAll(s)) out.push(box(e))
  return out
}

function chart(): Chart {
  return chartPage(clickables())
}

const api = {
  version: __VERSION__,
  configure,
  show,
  cursor,
  press,
  release,
  burst,
  key,
  typed,
  caption,
  spotlight,
  resolve,
  count,
  state,
  probe,
  texts,
  classes,
  crossing,
  offset,
  aria,
  matchAria,
  mask,
  prepareForScreenshots,
  cleanupScreenshots,
  setupHitTargetInterceptor,
  stopHitTargetInterceptor,
  element,
  locator,
  codegen,
  snapshot,
  clear,
  tests,
  a11y,
  rects,
  hide,
  raise,
  chart,
  collect,
  audit,
  style,
  styleAt,
  describe: (target: string) => describe(element(target), options.tagPrefix),
  sourceOf: (target: string) => sourceOf(element(target), options.tagPrefix),
  targets: () => targets(options.tagPrefix),
}

export type Api = typeof api

;(globalThis as unknown as { __nimonstrate: Api }).__nimonstrate = api

if (!attach() && typeof document !== 'undefined') document.addEventListener('DOMContentLoaded', () => attach(), { once: true })
if (typeof document !== 'undefined' && codegenWanted()) codegen(true)
if (typeof window !== 'undefined') for (const type of interceptedEvents) window.addEventListener(type, intercept, { capture: true, passive: false })

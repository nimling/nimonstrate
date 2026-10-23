import { type Box, HOST_ATTR, INTERACTIVE_ROLES, box, collapse, inViewport, name, queryAll, queryOne, role, roots, text, uniqueSelector, visible } from './dom'
import { styles } from './styles'
import { type Clause, type Expect, parseTags } from './tags'
import { type Chart, chartPage } from './chart'
import { collect } from './collect'
import { audit } from './audit'
import { style, styleAt } from './design'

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
  focusDim: number
  focusPad: number
  focusRadius: number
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
  focusDim: 0.6,
  focusPad: 12,
  focusRadius: 8,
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
let captionTimer = 0
let pointX = 0
let pointY = 0
let lastSnapshot: Element[] = []
let focusBox: Box | null = null
let focusFrame = 0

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
  root.style.setProperty('--dim', String(options.focusDim))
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

function focus(target: Box | null, opts: Partial<{ pad: number; radius: number; dim: number }> = {}): void {
  if (!attach()) return
  cancelAnimationFrame(focusFrame)
  spot.style.setProperty('--dim', String(opts.dim ?? options.focusDim))
  if (!target) {
    spot.classList.remove('on')
    focusBox = null
    return
  }
  const pad = opts.pad ?? options.focusPad
  const radius = opts.radius ?? options.focusRadius
  const to = { x: target.x - pad, y: target.y - pad, w: target.w + pad * 2, h: target.h + pad * 2 }
  const from = spot.classList.contains('on') ? focusBox : null
  spot.classList.add('on')
  focusBox = to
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
    if (t < 1) focusFrame = requestAnimationFrame(tick)
  }
  focusFrame = requestAnimationFrame(tick)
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

function pointerElements(): Element[] {
  const sel = selector()
  const out: Element[] = []
  const margin = Math.max(window.innerWidth, window.innerHeight)
  for (const r of roots()) {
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

function clickables(): Element[] {
  if (dirty) rebuild()
  const seen = new Set<Element>(indexed)
  const out = indexed.filter(visible)
  for (const e of pointerElements()) if (!seen.has(e) && visible(e)) out.push(e)
  return out
}

function hit(e: Element): Hit {
  const b = box(e)
  return { box: b, cx: b.x + b.w / 2, cy: b.y + b.h / 2, role: role(e) || 'generic', name: name(e), tag: e.tagName.toLowerCase(), href: e instanceof HTMLAnchorElement ? e.href : '' }
}

function scrollTo(e: Element) {
  if (typeof e.scrollIntoView !== 'function') return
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

function byName(candidates: Element[], wanted: string | null): Element | null {
  if (wanted === null) return candidates[0] ?? null
  const exact = candidates.find((e) => name(e) === wanted)
  if (exact) return exact
  const lower = wanted.toLowerCase()
  return candidates.find((e) => name(e).toLowerCase().includes(lower)) ?? null
}

function innermost(candidates: Element[]): Element | null {
  return candidates.find((e) => !candidates.some((o) => o !== e && e.contains(o))) ?? null
}

function byText(wanted: string): Element | null {
  const all = queryAll('*').filter((e) => !['script', 'style', 'template'].includes(e.tagName.toLowerCase()) && !e.closest('head'))
  const listed = clickables()
  const found = innermost(all.filter((e) => text(e) === wanted && visible(e))) ?? listed.find((e) => name(e) === wanted)
  if (found) return found
  const lower = wanted.toLowerCase()
  return innermost(all.filter((e) => text(e).toLowerCase().includes(lower) && visible(e))) ?? listed.find((e) => name(e).toLowerCase().includes(lower)) ?? null
}

function byLabel(wanted: string): Element | null {
  const lower = wanted.toLowerCase()
  const labels = queryAll('label')
  const pick = (match: (t: string) => boolean) => {
    for (const l of labels) {
      if (!match(collapse(l.textContent))) continue
      const control = (l as HTMLLabelElement).control ?? (l.hasAttribute('for') ? (l.getRootNode() as Document).getElementById?.(l.getAttribute('for')!) : l.querySelector('input,select,textarea,button'))
      if (control) return control
    }
    for (const e of queryAll('[aria-labelledby]')) if (match(name(e))) return e
    for (const e of queryAll('[aria-label]')) if (match(collapse(e.getAttribute('aria-label')))) return e
    for (const e of queryAll('[placeholder]')) if (match(collapse(e.getAttribute('placeholder')))) return e
    return null
  }
  return pick((t) => t === wanted) ?? pick((t) => t.toLowerCase().includes(lower))
}

function byRole(spec: string): Element | null {
  const m = /^([\w-]+)(?:\[\s*name\s*=\s*("[^"]*"|'[^']*'|[^\]]*)\s*\])?$/.exec(spec.trim())
  if (!m) return null
  const wanted = m[2] === undefined ? null : unquote(m[2].trim())
  const listed = byName(clickables().filter((e) => (role(e) || 'generic') === m[1]), wanted)
  if (listed || m[1] === 'generic') return listed
  return byName(queryAll('*').filter((e) => role(e) === m[1] && visible(e)), wanted)
}

function byStep(spec: string): Element | null {
  const hash = spec.lastIndexOf('#')
  if (hash < 0) return null
  const id = spec.slice(0, hash)
  const n = Number(spec.slice(hash + 1))
  const all = tests()
  const test = all.find((t) => t.id === id) ?? all.find((t) => t.id.endsWith(`/${id}`))
  const step = test?.steps.find((s) => s.order === n)
  return step ? queryOne(step.css) : null
}

function find(target: string): Element | null {
  const eq = target.indexOf('=')
  if (eq < 0) return byText(unquote(target.trim()))
  const kind = target.slice(0, eq).trim()
  const value = target.slice(eq + 1).trim()
  switch (kind) {
    case 'nim':
      return queryOne(`[${options.tagPrefix}-name="${unquote(value)}"]`)
    case 'step':
      return byStep(value)
    case 'role':
      return byRole(value)
    case 'text':
      return byText(unquote(value))
    case 'label':
      return byLabel(unquote(value))
    case 'css':
      return queryOne(value)
    case 'ref': {
      const n = Number(value) - 1
      const kept = lastSnapshot[n]
      return kept?.isConnected ? kept : (ordered()[n]?.e ?? null)
    }
    default:
      return byText(unquote(target.trim()))
  }
}

function resolve(target: string): Hit | null {
  attach()
  const e = find(target)
  if (!e) return null
  scrollTo(e)
  return hit(e)
}

function ordered(): { e: Element; h: Hit }[] {
  return clickables()
    .map((e) => ({ e, h: hit(e) }))
    .filter(({ h }) => inViewport(h.box))
    .sort((a, b) => Math.round(a.h.box.y / 4) - Math.round(b.h.box.y / 4) || a.h.box.x - b.h.box.x)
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
  return clickables().map((e) => {
    const n = name(e)
    return { role: role(e), name: n, box: box(e), named: n !== '' }
  })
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
  focus,
  resolve,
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
}

export type Api = typeof api

;(globalThis as unknown as { __nimonstrate: Api }).__nimonstrate = api

if (!attach() && typeof document !== 'undefined') document.addEventListener('DOMContentLoaded', () => attach(), { once: true })

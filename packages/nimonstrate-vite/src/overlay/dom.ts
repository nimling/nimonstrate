export interface Box {
  x: number
  y: number
  w: number
  h: number
}

export interface ElementText {
  full: string
  normalized: string
  immediate: string[]
}

export type TextMatch = (text: ElementText) => boolean

export interface TextMatcher {
  match: TextMatch
  tiers: TextMatch[]
}

export const HOST_ATTR = 'data-nimonstrate-overlay'

export const INTERACTIVE_ROLES = new Set([
  'button', 'link', 'checkbox', 'radio', 'switch', 'tab', 'menuitem', 'menuitemcheckbox', 'menuitemradio',
  'option', 'textbox', 'searchbox', 'combobox', 'listbox', 'slider', 'spinbutton', 'treeitem', 'gridcell', 'row',
])

export function box(el: Element): Box {
  const r = el.getBoundingClientRect()
  const o = frameOrigin(el.ownerDocument)
  return { x: r.left + o.x, y: r.top + o.y, w: r.width, h: r.height }
}

export const frameOffset = { x: 0, y: 0 }

function px(value: string | undefined): number {
  return Number.parseFloat(value ?? '') || 0
}

export function contentOrigin(owner: Element): { x: number; y: number } {
  const b = box(owner)
  const style = owner.ownerDocument.defaultView?.getComputedStyle(owner)
  return { x: b.x + px(style?.borderLeftWidth) + px(style?.paddingLeft), y: b.y + px(style?.borderTopWidth) + px(style?.paddingTop) }
}

export function frameOrigin(doc: Document | null): { x: number; y: number } {
  const owner = doc && doc !== document ? doc.defaultView?.frameElement : null
  return owner ? contentOrigin(owner) : { x: frameOffset.x, y: frameOffset.y }
}

export function inViewport(b: Box, margin = 0): boolean {
  const vw = window.innerWidth
  const vh = window.innerHeight
  return b.x <= vw + margin && b.y <= vh + margin && b.x + b.w >= -margin && b.y + b.h >= -margin
}

export function collapse(text: string | null | undefined): string {
  return (text ?? '').replace(/\s+/g, ' ').trim()
}

type Style = CSSStyleDeclaration | undefined

interface Caches {
  style: Map<Element, Style>
  styleBefore: Map<Element, Style>
  styleAfter: Map<Element, Style>
  visibility: Map<Element, boolean>
  role: Map<Element, string | null>
  disabled: Map<Element, boolean>
  name: Map<Element, string>
  nameHidden: Map<Element, string>
  hidden: Map<Element, boolean>
  content: Map<Element, string | undefined>
  contentBefore: Map<Element, string | undefined>
  contentAfter: Map<Element, string | undefined>
  text: Map<Node, ElementText>
}

let caches: Caches | undefined
let cachesCounter = 0

export function beginAriaCaches() {
  ++cachesCounter
  caches ??= {
    style: new Map(),
    styleBefore: new Map(),
    styleAfter: new Map(),
    visibility: new Map(),
    role: new Map(),
    disabled: new Map(),
    name: new Map(),
    nameHidden: new Map(),
    hidden: new Map(),
    content: new Map(),
    contentBefore: new Map(),
    contentAfter: new Map(),
    text: new Map(),
  }
}

export function endAriaCaches() {
  if (!--cachesCounter) caches = undefined
}

function remember<K, V>(pick: (c: Caches) => Map<K, V>, key: K, compute: () => V): V {
  const cache = caches ? pick(caches) : undefined
  if (cache?.has(key)) return cache.get(key) as V
  const value = compute()
  cache?.set(key, value)
  return value
}

export function parentElementOrShadowHost(element: Element): Element | undefined {
  if (element.parentElement) return element.parentElement
  if (!element.parentNode) return undefined
  if (element.parentNode.nodeType === 11 && (element.parentNode as ShadowRoot).host) return (element.parentNode as ShadowRoot).host
  return undefined
}

export function enclosingShadowRootOrDocument(element: Element): Document | ShadowRoot | undefined {
  let node: Node = element
  while (node.parentNode) node = node.parentNode
  if (node.nodeType === 11 || node.nodeType === 9) return node as Document | ShadowRoot
  return undefined
}

export function enclosingShadowHost(element: Element): Element | undefined {
  let current = element
  while (current.parentElement) current = current.parentElement
  return parentElementOrShadowHost(current)
}

export function isInsideScope(scope: Node, element: Element | undefined): boolean {
  let current = element
  while (current) {
    if (scope.contains(current)) return true
    current = enclosingShadowHost(current)
  }
  return false
}

export function closestCrossShadow(element: Element | undefined, css: string): Element | undefined {
  let current = element
  while (current) {
    const closest = current.closest(css)
    if (closest) return closest
    current = enclosingShadowHost(current)
  }
  return undefined
}

export function getElementComputedStyle(element: Element, pseudo?: string): Style {
  const pick = pseudo === '::before' ? (c: Caches) => c.styleBefore : pseudo === '::after' ? (c: Caches) => c.styleAfter : (c: Caches) => c.style
  return remember(pick, element, () => element.ownerDocument?.defaultView?.getComputedStyle(element, pseudo))
}

export function isElementStyleVisibilityVisible(element: Element, style?: Style): boolean {
  return remember(
    (c) => c.visibility,
    element,
    () => {
      const computed = style ?? getElementComputedStyle(element)
      if (!computed) return true
      if (typeof (element as HTMLElement).checkVisibility === 'function') {
        if (!(element as HTMLElement).checkVisibility()) return false
      } else {
        const detailsOrSummary = element.closest('details,summary')
        if (detailsOrSummary !== element && detailsOrSummary?.nodeName === 'DETAILS' && !(detailsOrSummary as HTMLDetailsElement).open) return false
      }
      return computed.visibility === 'visible'
    },
  )
}

export function isVisibleTextNode(node: Node): boolean {
  const range = (node.ownerDocument as Document).createRange()
  range.selectNode(node)
  const rect = range.getBoundingClientRect()
  return rect.width > 0 && rect.height > 0
}

export function isElementVisible(element: Element): boolean {
  const style = getElementComputedStyle(element)
  if (!style) return true
  if (style.display === 'contents') {
    for (let child = element.firstChild; child; child = child.nextSibling) {
      if (child.nodeType === 1 && isElementVisible(child as Element)) return true
      if (child.nodeType === 3 && isVisibleTextNode(child)) return true
    }
    return false
  }
  if (!isElementStyleVisibilityVisible(element, style)) return false
  const rect = element.getBoundingClientRect()
  return rect.width > 0 && rect.height > 0
}

function elementSafeTagName(element: Element): string {
  const tagName = element.tagName
  if (typeof tagName === 'string') {
    const firstCharCode = tagName.charCodeAt(0)
    if (firstCharCode >= 97 && firstCharCode <= 122) return tagName.toUpperCase()
    return tagName
  }
  return String((element as Element).nodeName).toUpperCase()
}

function hasExplicitAccessibleName(e: Element): boolean {
  return e.hasAttribute('aria-label') || e.hasAttribute('aria-labelledby')
}

const kAncestorPreventingLandmark = 'article:not([role]), aside:not([role]), main:not([role]), nav:not([role]), section:not([role]), [role=article], [role=complementary], [role=main], [role=navigation], [role=region]'

const kGlobalAriaAttributes: [string, string[] | undefined][] = [
  ['aria-atomic', undefined],
  ['aria-busy', undefined],
  ['aria-controls', undefined],
  ['aria-current', undefined],
  ['aria-describedby', undefined],
  ['aria-details', undefined],
  ['aria-dropeffect', undefined],
  ['aria-flowto', undefined],
  ['aria-grabbed', undefined],
  ['aria-hidden', undefined],
  ['aria-keyshortcuts', undefined],
  ['aria-label', ['caption', 'code', 'deletion', 'emphasis', 'generic', 'insertion', 'paragraph', 'presentation', 'strong', 'subscript', 'superscript']],
  ['aria-labelledby', ['caption', 'code', 'deletion', 'emphasis', 'generic', 'insertion', 'paragraph', 'presentation', 'strong', 'subscript', 'superscript']],
  ['aria-live', undefined],
  ['aria-owns', undefined],
  ['aria-relevant', undefined],
  ['aria-roledescription', ['generic']],
]

function hasGlobalAriaAttribute(element: Element, forRole?: string | null): boolean {
  return kGlobalAriaAttributes.some(([attr, prohibited]) => !prohibited?.includes(forRole || '') && element.hasAttribute(attr))
}

function hasTabIndex(element: Element): boolean {
  return !Number.isNaN(Number(String(element.getAttribute('tabindex'))))
}

function isFocusable(element: Element): boolean {
  return !isNativelyDisabled(element) && (isNativelyFocusable(element) || hasTabIndex(element))
}

function isNativelyFocusable(element: Element): boolean {
  const tagName = elementSafeTagName(element)
  if (['BUTTON', 'DETAILS', 'SELECT', 'TEXTAREA'].includes(tagName)) return true
  if (tagName === 'A' || tagName === 'AREA') return element.hasAttribute('href')
  if (tagName === 'INPUT') return !(element as HTMLElement).hidden
  return false
}

const inputTypeToRole: Record<string, string> = {
  button: 'button',
  checkbox: 'checkbox',
  image: 'button',
  number: 'spinbutton',
  radio: 'radio',
  range: 'slider',
  reset: 'button',
  submit: 'button',
}

function isHeaderCell(element: Element | null): boolean {
  return !!element && elementSafeTagName(element) === 'TH'
}

function isNonEmptyDataCell(element: Element | null): boolean {
  if (!element || elementSafeTagName(element) !== 'TD') return false
  return !!(element.textContent?.trim() || element.children.length > 0)
}

const kImplicitRoleByTagName: Record<string, (e: Element) => string | null> = {
  A: (e) => (e.hasAttribute('href') ? 'link' : null),
  AREA: (e) => (e.hasAttribute('href') ? 'link' : null),
  ARTICLE: () => 'article',
  ASIDE: () => 'complementary',
  BLOCKQUOTE: () => 'blockquote',
  BUTTON: () => 'button',
  CAPTION: () => 'caption',
  CODE: () => 'code',
  DATALIST: () => 'listbox',
  DD: () => 'definition',
  DEL: () => 'deletion',
  DETAILS: () => 'group',
  DFN: () => 'term',
  DIALOG: () => 'dialog',
  DT: () => 'term',
  EM: () => 'emphasis',
  FIELDSET: () => 'group',
  FIGURE: () => 'figure',
  FOOTER: (e) => (closestCrossShadow(e, kAncestorPreventingLandmark) ? null : 'contentinfo'),
  FORM: (e) => (hasExplicitAccessibleName(e) ? 'form' : null),
  H1: () => 'heading',
  H2: () => 'heading',
  H3: () => 'heading',
  H4: () => 'heading',
  H5: () => 'heading',
  H6: () => 'heading',
  HEADER: (e) => (closestCrossShadow(e, kAncestorPreventingLandmark) ? null : 'banner'),
  HR: () => 'separator',
  HTML: () => 'document',
  IMG: (e) => (e.getAttribute('alt') === '' && !e.getAttribute('title') && !hasGlobalAriaAttribute(e) && !hasTabIndex(e) ? 'presentation' : 'img'),
  INPUT: (e) => {
    const type = (e as HTMLInputElement).type.toLowerCase()
    if (['email', 'search', 'tel', 'text', 'url', ''].includes(type)) {
      const list = getIdRefs(e, e.getAttribute('list'))[0]
      if (list && elementSafeTagName(list) === 'DATALIST') return 'combobox'
      return type === 'search' ? 'searchbox' : 'textbox'
    }
    if (type === 'hidden') return null
    if (type === 'file') return 'button'
    return inputTypeToRole[type] || 'textbox'
  },
  INS: () => 'insertion',
  LI: () => 'listitem',
  MAIN: () => 'main',
  MARK: () => 'mark',
  MATH: () => 'math',
  MENU: () => 'list',
  METER: () => 'meter',
  NAV: () => 'navigation',
  OL: () => 'list',
  OPTGROUP: () => 'group',
  OPTION: () => 'option',
  OUTPUT: () => 'status',
  P: () => 'paragraph',
  PROGRESS: () => 'progressbar',
  SEARCH: () => 'search',
  SECTION: (e) => (hasExplicitAccessibleName(e) ? 'region' : null),
  SELECT: (e) => (e.hasAttribute('multiple') || (e as HTMLSelectElement).size > 1 ? 'listbox' : 'combobox'),
  STRONG: () => 'strong',
  SUB: () => 'subscript',
  SUP: () => 'superscript',
  SVG: () => 'img',
  TABLE: () => 'table',
  TBODY: () => 'rowgroup',
  TD: (e) => {
    const table = closestCrossShadow(e, 'table')
    const role = table ? getExplicitAriaRole(table) : ''
    return role === 'grid' || role === 'treegrid' ? 'gridcell' : 'cell'
  },
  TEXTAREA: () => 'textbox',
  TFOOT: () => 'rowgroup',
  TH: (e) => {
    const scope = e.getAttribute('scope')
    if (scope === 'col' || scope === 'colgroup') return 'columnheader'
    if (scope === 'row' || scope === 'rowgroup') return 'rowheader'
    const nextSibling = e.nextElementSibling
    const prevSibling = e.previousElementSibling
    const row = !!e.parentElement && elementSafeTagName(e.parentElement) === 'TR' ? e.parentElement : undefined
    if (!nextSibling && !prevSibling) {
      if (row) {
        const table = closestCrossShadow(row, 'table') as HTMLTableElement | undefined
        if (table && table.rows.length <= 1) return null
      }
      return 'columnheader'
    }
    if (isHeaderCell(nextSibling) && isHeaderCell(prevSibling)) return 'columnheader'
    if (isNonEmptyDataCell(nextSibling) || isNonEmptyDataCell(prevSibling)) return 'rowheader'
    return 'columnheader'
  },
  THEAD: () => 'rowgroup',
  TIME: () => 'time',
  TR: () => 'row',
  UL: () => 'list',
}

const kPresentationInheritanceParents: Record<string, string[]> = {
  DD: ['DL', 'DIV'],
  DIV: ['DL'],
  DT: ['DL', 'DIV'],
  LI: ['OL', 'UL'],
  TBODY: ['TABLE'],
  TD: ['TR'],
  TFOOT: ['TABLE'],
  TH: ['TR'],
  THEAD: ['TABLE'],
  TR: ['THEAD', 'TBODY', 'TFOOT', 'TABLE'],
}

function getImplicitAriaRole(element: Element): string | null {
  const implicitRole = kImplicitRoleByTagName[elementSafeTagName(element)]?.(element) || ''
  if (!implicitRole) return null
  let ancestor: Element | undefined = element
  while (ancestor) {
    const parent = parentElementOrShadowHost(ancestor)
    const parents = kPresentationInheritanceParents[elementSafeTagName(ancestor)]
    if (!parents || !parent || !parents.includes(elementSafeTagName(parent))) break
    const parentExplicitRole = getExplicitAriaRole(parent)
    if ((parentExplicitRole === 'none' || parentExplicitRole === 'presentation') && !hasPresentationConflictResolution(parent, parentExplicitRole)) return parentExplicitRole
    ancestor = parent
  }
  return implicitRole
}

const validRoles = [
  'alert', 'alertdialog', 'application', 'article', 'banner', 'blockquote', 'button', 'caption', 'cell', 'checkbox', 'code', 'columnheader',
  'combobox', 'complementary', 'contentinfo', 'definition', 'deletion', 'dialog', 'directory', 'document', 'emphasis', 'feed', 'figure', 'form',
  'generic', 'grid', 'gridcell', 'group', 'heading', 'img', 'insertion', 'link', 'list', 'listbox', 'listitem', 'log', 'main', 'mark', 'marquee',
  'math', 'meter', 'menu', 'menubar', 'menuitem', 'menuitemcheckbox', 'menuitemradio', 'navigation', 'none', 'note', 'option', 'paragraph',
  'presentation', 'progressbar', 'radio', 'radiogroup', 'region', 'row', 'rowgroup', 'rowheader', 'scrollbar', 'search', 'searchbox', 'separator',
  'slider', 'spinbutton', 'status', 'strong', 'subscript', 'superscript', 'switch', 'tab', 'table', 'tablist', 'tabpanel', 'term', 'textbox',
  'time', 'timer', 'toolbar', 'tooltip', 'tree', 'treegrid', 'treeitem',
]

function getExplicitAriaRole(element: Element): string | null {
  const roles = (element.getAttribute('role') || '').split(' ').map((role) => role.trim())
  return roles.find((role) => validRoles.includes(role)) || null
}

function hasPresentationConflictResolution(element: Element, role: string | null): boolean {
  return hasGlobalAriaAttribute(element, role) || isFocusable(element)
}

export function getAriaRole(element: Element): string | null {
  return remember(
    (c) => c.role,
    element,
    () => {
      const explicitRole = getExplicitAriaRole(element)
      if (!explicitRole) return getImplicitAriaRole(element)
      if (explicitRole === 'none' || explicitRole === 'presentation') {
        const implicitRole = getImplicitAriaRole(element)
        if (hasPresentationConflictResolution(element, implicitRole)) return implicitRole
      }
      return explicitRole
    },
  )
}

function getAriaBoolean(attr: string | null): boolean | undefined {
  return attr === null ? undefined : attr.toLowerCase() === 'true'
}

function isElementIgnoredForAria(element: Element): boolean {
  return ['STYLE', 'SCRIPT', 'NOSCRIPT', 'TEMPLATE'].includes(elementSafeTagName(element))
}

export function isElementHiddenForAria(element: Element): boolean {
  if (isElementIgnoredForAria(element)) return true
  const style = getElementComputedStyle(element)
  const isSlot = element.nodeName === 'SLOT'
  if (style?.display === 'contents' && !isSlot) {
    for (let child = element.firstChild; child; child = child.nextSibling) {
      if (child.nodeType === 1 && !isElementHiddenForAria(child as Element)) return false
      if (child.nodeType === 3 && isVisibleTextNode(child)) return false
    }
    return true
  }
  const isOptionInsideSelect = element.nodeName === 'OPTION' && !!element.closest('select')
  if (!isOptionInsideSelect && !isSlot && !isElementStyleVisibilityVisible(element, style)) return true
  return belongsToDisplayNoneOrAriaHiddenOrNonSlotted(element)
}

function belongsToDisplayNoneOrAriaHiddenOrNonSlotted(element: Element): boolean {
  return remember(
    (c) => c.hidden,
    element,
    () => {
      let hidden = false
      if (element.parentElement && element.parentElement.shadowRoot && !element.assignedSlot) hidden = true
      if (!hidden) {
        const style = getElementComputedStyle(element)
        hidden = !style || style.display === 'none' || getAriaBoolean(element.getAttribute('aria-hidden')) === true
      }
      if (!hidden) {
        const parent = parentElementOrShadowHost(element)
        if (parent) hidden = belongsToDisplayNoneOrAriaHiddenOrNonSlotted(parent)
      }
      return hidden
    },
  )
}

function getIdRefs(element: Element, ref: string | null): Element[] {
  if (!ref) return []
  const root = enclosingShadowRootOrDocument(element)
  if (!root) return []
  try {
    const ids = ref.split(' ').filter((id) => !!id)
    const result: Element[] = []
    for (const id of ids) {
      const firstElement = root.querySelector('#' + cssEscape(id))
      if (firstElement && !result.includes(firstElement)) result.push(firstElement)
    }
    return result
  } catch {
    return []
  }
}

function trimFlatString(s: string): string {
  return s.trim()
}

function asFlatString(s: string): string {
  return s
    .split('\u00a0')
    .map((chunk) => chunk.replace(/\r\n/g, '\n').replace(/[\u200b\u00ad]/g, '').replace(/\s\s*/g, ' '))
    .join('\u00a0')
    .trim()
}

function queryInAriaOwned(element: Element, selector: string): Element[] {
  const result = [...element.querySelectorAll(selector)]
  for (const owned of getIdRefs(element, element.getAttribute('aria-owns'))) {
    if (owned.matches(selector)) result.push(owned)
    result.push(...owned.querySelectorAll(selector))
  }
  return result
}

function unescapeCSSString(body: string): string {
  return body.replace(/\\(?:([0-9a-fA-F]{1,6})[ \t\n\f\r]?|(\r\n|[\n\r\f])|(.))/g, (_, hex?: string, newline?: string, char?: string) => {
    if (hex) return String.fromCodePoint(Number.parseInt(hex, 16))
    if (newline) return ''
    return char ?? ''
  })
}

function parseCSSContentPropertyAsString(element: Element, content: string, isPseudo: boolean): string | undefined {
  const parts: { kind: 'string' | 'attr' | 'slash'; value: string }[] = []
  let index = 0
  while (index < content.length) {
    const char = content[index]
    if (/\s/.test(char)) {
      index++
    } else if (char === '"' || char === "'") {
      let end = index + 1
      while (end < content.length && content[end] !== char) end += content[end] === '\\' ? 2 : 1
      if (end >= content.length) return undefined
      parts.push({ kind: 'string', value: unescapeCSSString(content.slice(index + 1, end)) })
      index = end + 1
    } else if (char === '/') {
      parts.push({ kind: 'slash', value: '' })
      index++
    } else {
      const attr = /^attr\(\s*([^\s)]+)\s*\)/.exec(content.slice(index))
      if (!attr) return undefined
      parts.push({ kind: 'attr', value: attr[1] })
      index += attr[0].length
    }
  }
  const slash = parts.findIndex((part) => part.kind === 'slash')
  if (slash === -1 && !isPseudo) return undefined
  const used = slash === -1 ? parts : parts.slice(slash + 1)
  if (used.some((part) => part.kind === 'slash')) return undefined
  return used.map((part) => (part.kind === 'attr' ? element.getAttribute(part.value) || '' : part.value)).join('')
}

export function getCSSContent(element: Element, pseudo?: '::before' | '::after'): string | undefined {
  const pick = pseudo === '::before' ? (c: Caches) => c.contentBefore : pseudo === '::after' ? (c: Caches) => c.contentAfter : (c: Caches) => c.content
  return remember(pick, element, () => {
    const style = getElementComputedStyle(element, pseudo)
    let content: string | undefined
    if (style) {
      const contentValue = style.content
      if (contentValue && contentValue !== 'none' && contentValue !== 'normal') {
        if (style.display !== 'none' && style.visibility !== 'hidden') content = parseCSSContentPropertyAsString(element, contentValue, !!pseudo)
      }
    }
    if (pseudo && content !== undefined) {
      const display = style?.display || 'inline'
      if (display !== 'inline') content = ' ' + content + ' '
    }
    return content
  })
}

function getAriaLabelledByElements(element: Element): Element[] | null {
  const ref = element.getAttribute('aria-labelledby')
  if (ref === null) return null
  const refs = getIdRefs(element, ref)
  return refs.length ? refs : null
}

function allowsNameFromContent(role: string, targetDescendant: boolean): boolean {
  const alwaysAllowsNameFromContent = ['button', 'cell', 'checkbox', 'columnheader', 'gridcell', 'heading', 'link', 'menuitem', 'menuitemcheckbox', 'menuitemradio', 'option', 'radio', 'row', 'rowheader', 'switch', 'tab', 'tooltip', 'treeitem'].includes(role)
  const descendantAllowsNameFromContent = targetDescendant && ['', 'caption', 'code', 'contentinfo', 'definition', 'deletion', 'emphasis', 'insertion', 'list', 'listitem', 'mark', 'none', 'paragraph', 'presentation', 'region', 'row', 'rowgroup', 'section', 'strong', 'subscript', 'superscript', 'table', 'term', 'time'].includes(role)
  return alwaysAllowsNameFromContent || descendantAllowsNameFromContent
}

interface Embedded {
  element: Element
  hidden: boolean
}

interface NameOptions {
  includeHidden: boolean
  visitedElements: Set<Element>
  embeddedInLabelledBy?: Embedded
  embeddedInLabel?: Embedded
  embeddedInNativeTextAlternative?: Embedded
  embeddedInTargetElement?: 'self' | 'descendant'
}

export function getElementAccessibleName(element: Element, includeHidden: boolean): string {
  return remember(
    (c) => (includeHidden ? c.nameHidden : c.name),
    element,
    () => {
      const elementProhibitsNaming = ['caption', 'code', 'definition', 'deletion', 'emphasis', 'generic', 'insertion', 'mark', 'paragraph', 'presentation', 'strong', 'subscript', 'suggestion', 'superscript', 'term', 'time'].includes(getAriaRole(element) || '')
      if (elementProhibitsNaming) return ''
      return asFlatString(getTextAlternativeInternal(element, { includeHidden, visitedElements: new Set(), embeddedInTargetElement: 'self' }))
    },
  )
}

function labelsOfControl(element: Element): HTMLLabelElement[] {
  return [...((element as HTMLInputElement).labels ?? [])] as HTMLLabelElement[]
}

function getAccessibleNameFromAssociatedLabels(labels: HTMLLabelElement[], options: NameOptions): string {
  return labels
    .map((label) =>
      getTextAlternativeInternal(label, {
        ...options,
        embeddedInLabel: { element: label, hidden: isElementHiddenForAria(label) },
        embeddedInNativeTextAlternative: undefined,
        embeddedInLabelledBy: undefined,
        embeddedInTargetElement: undefined,
      }),
    )
    .filter((accessibleName) => !!accessibleName)
    .join(' ')
}

function getTextAlternativeInternal(element: Element, options: NameOptions): string {
  if (options.visitedElements.has(element)) return ''
  const childOptions: NameOptions = { ...options, embeddedInTargetElement: options.embeddedInTargetElement === 'self' ? 'descendant' : options.embeddedInTargetElement }
  if (!options.includeHidden) {
    const isEmbeddedInHiddenReferenceTraversal = !!options.embeddedInLabelledBy?.hidden || !!options.embeddedInNativeTextAlternative?.hidden || !!options.embeddedInLabel?.hidden
    if (isElementIgnoredForAria(element) || (!isEmbeddedInHiddenReferenceTraversal && isElementHiddenForAria(element))) {
      options.visitedElements.add(element)
      return ''
    }
  }
  const labelledBy = getAriaLabelledByElements(element)
  if (!options.embeddedInLabelledBy) {
    const accessibleName = (labelledBy || [])
      .map((ref) =>
        getTextAlternativeInternal(ref, {
          ...options,
          embeddedInLabelledBy: { element: ref, hidden: isElementHiddenForAria(ref) },
          embeddedInTargetElement: undefined,
          embeddedInLabel: undefined,
          embeddedInNativeTextAlternative: undefined,
        }),
      )
      .join(' ')
    if (accessibleName) return accessibleName
  }
  const role = getAriaRole(element) || ''
  const tagName = elementSafeTagName(element)
  const input = element as HTMLInputElement
  if (!!options.embeddedInLabel || !!options.embeddedInLabelledBy || options.embeddedInTargetElement === 'descendant') {
    const isOwnLabel = labelsOfControl(element).includes(element as HTMLLabelElement)
    const isOwnLabelledBy = (labelledBy || []).includes(element)
    if (!isOwnLabel && !isOwnLabelledBy) {
      if (role === 'textbox') {
        options.visitedElements.add(element)
        if (tagName === 'INPUT' || tagName === 'TEXTAREA') return input.value
        return element.textContent || ''
      }
      if (['combobox', 'listbox'].includes(role)) {
        options.visitedElements.add(element)
        let selectedOptions: Element[]
        if (tagName === 'SELECT') {
          const select = element as HTMLSelectElement
          selectedOptions = [...select.selectedOptions]
          if (!selectedOptions.length && select.options.length) selectedOptions.push(select.options[0])
        } else {
          const listbox = role === 'combobox' ? queryInAriaOwned(element, '*').find((e) => getAriaRole(e) === 'listbox') : element
          selectedOptions = listbox ? queryInAriaOwned(listbox, '[aria-selected="true"]').filter((e) => getAriaRole(e) === 'option') : []
        }
        if (!selectedOptions.length && tagName === 'INPUT') return input.value
        return selectedOptions.map((option) => getTextAlternativeInternal(option, childOptions)).join(' ')
      }
      if (['progressbar', 'scrollbar', 'slider', 'spinbutton', 'meter'].includes(role)) {
        options.visitedElements.add(element)
        if (element.hasAttribute('aria-valuetext')) return element.getAttribute('aria-valuetext') || ''
        if (element.hasAttribute('aria-valuenow')) return element.getAttribute('aria-valuenow') || ''
        return element.getAttribute('value') || ''
      }
      if (['menu'].includes(role)) {
        options.visitedElements.add(element)
        return ''
      }
    }
  }
  const ariaLabel = element.getAttribute('aria-label') || ''
  if (trimFlatString(ariaLabel)) {
    options.visitedElements.add(element)
    return ariaLabel
  }
  if (!['presentation', 'none'].includes(role)) {
    if (tagName === 'INPUT' && ['button', 'submit', 'reset'].includes(input.type)) {
      options.visitedElements.add(element)
      const value = input.value || ''
      if (trimFlatString(value)) return value
      if (input.type === 'submit') return 'Submit'
      if (input.type === 'reset') return 'Reset'
      return element.getAttribute('title') || ''
    }
    if (tagName === 'INPUT' && input.type === 'file') {
      options.visitedElements.add(element)
      const labels = labelsOfControl(element)
      if (labels.length && !options.embeddedInLabelledBy) return getAccessibleNameFromAssociatedLabels(labels, options)
      return 'Choose File'
    }
    if (tagName === 'INPUT' && input.type === 'image') {
      options.visitedElements.add(element)
      const labels = labelsOfControl(element)
      if (labels.length && !options.embeddedInLabelledBy) return getAccessibleNameFromAssociatedLabels(labels, options)
      const alt = element.getAttribute('alt') || ''
      if (trimFlatString(alt)) return alt
      const title = element.getAttribute('title') || ''
      if (trimFlatString(title)) return title
      return 'Submit'
    }
    if (!labelledBy && tagName === 'BUTTON') {
      options.visitedElements.add(element)
      const labels = labelsOfControl(element)
      if (labels.length) return getAccessibleNameFromAssociatedLabels(labels, options)
    }
    if (!labelledBy && tagName === 'OUTPUT') {
      options.visitedElements.add(element)
      const labels = labelsOfControl(element)
      if (labels.length) return getAccessibleNameFromAssociatedLabels(labels, options)
      return element.getAttribute('title') || ''
    }
    if (!labelledBy && (tagName === 'TEXTAREA' || tagName === 'SELECT' || tagName === 'INPUT' || tagName === 'METER' || tagName === 'PROGRESS')) {
      options.visitedElements.add(element)
      const labels = labelsOfControl(element)
      if (labels.length) return getAccessibleNameFromAssociatedLabels(labels, options)
      const usePlaceholder = (tagName === 'INPUT' && ['text', 'password', 'number', 'search', 'tel', 'email', 'url'].includes(input.type)) || tagName === 'TEXTAREA'
      const placeholder = element.getAttribute('placeholder') || ''
      const title = element.getAttribute('title') || ''
      if (!usePlaceholder || title) return title
      return placeholder
    }
    if (!labelledBy && tagName === 'FIELDSET') {
      options.visitedElements.add(element)
      for (let child = element.firstElementChild; child; child = child.nextElementSibling) {
        if (elementSafeTagName(child) === 'LEGEND') return getTextAlternativeInternal(child, { ...childOptions, embeddedInNativeTextAlternative: { element: child, hidden: isElementHiddenForAria(child) } })
      }
      return element.getAttribute('title') || ''
    }
    if (!labelledBy && tagName === 'FIGURE') {
      options.visitedElements.add(element)
      for (let child = element.firstElementChild; child; child = child.nextElementSibling) {
        if (elementSafeTagName(child) === 'FIGCAPTION') return getTextAlternativeInternal(child, { ...childOptions, embeddedInNativeTextAlternative: { element: child, hidden: isElementHiddenForAria(child) } })
      }
      return element.getAttribute('title') || ''
    }
    if (tagName === 'IMG') {
      options.visitedElements.add(element)
      const alt = element.getAttribute('alt') || ''
      if (trimFlatString(alt)) return alt
      return element.getAttribute('title') || ''
    }
    if (tagName === 'TABLE') {
      options.visitedElements.add(element)
      for (let child = element.firstElementChild; child; child = child.nextElementSibling) {
        if (elementSafeTagName(child) === 'CAPTION') return getTextAlternativeInternal(child, { ...childOptions, embeddedInNativeTextAlternative: { element: child, hidden: isElementHiddenForAria(child) } })
      }
      const summary = element.getAttribute('summary') || ''
      if (summary) return summary
    }
    if (tagName === 'AREA') {
      options.visitedElements.add(element)
      const alt = element.getAttribute('alt') || ''
      if (trimFlatString(alt)) return alt
      return element.getAttribute('title') || ''
    }
    if (tagName === 'SVG' || (element as SVGElement).ownerSVGElement) {
      options.visitedElements.add(element)
      for (let child = element.firstElementChild; child; child = child.nextElementSibling) {
        if (elementSafeTagName(child) === 'TITLE' && (child as SVGElement).ownerSVGElement) return getTextAlternativeInternal(child, { ...childOptions, embeddedInLabelledBy: { element: child, hidden: isElementHiddenForAria(child) } })
      }
    }
    if ((element as SVGElement).ownerSVGElement && tagName === 'A') {
      const title = element.getAttribute('xlink:title') || ''
      if (trimFlatString(title)) {
        options.visitedElements.add(element)
        return title
      }
    }
  }
  const shouldNameFromContentForSummary = tagName === 'SUMMARY' && !['presentation', 'none'].includes(role)
  if (allowsNameFromContent(role, options.embeddedInTargetElement === 'descendant') || shouldNameFromContentForSummary || !!options.embeddedInLabelledBy || !!options.embeddedInLabel || !!options.embeddedInNativeTextAlternative) {
    options.visitedElements.add(element)
    const accessibleName = innerAccumulatedElementText(element, childOptions)
    const maybeTrimmedAccessibleName = options.embeddedInTargetElement === 'self' ? trimFlatString(accessibleName) : accessibleName
    if (maybeTrimmedAccessibleName) return accessibleName
  }
  if (!['presentation', 'none'].includes(role) || tagName === 'IFRAME' || tagName === 'FRAME') {
    options.visitedElements.add(element)
    const title = element.getAttribute('title') || ''
    if (trimFlatString(title)) return title
  }
  options.visitedElements.add(element)
  return ''
}

function innerAccumulatedElementText(element: Element, options: NameOptions): string {
  const tokens: string[] = []
  const visit = (node: Node, skipSlotted: boolean) => {
    if (skipSlotted && (node as Element).assignedSlot) return
    if (node.nodeType === 1) {
      const child = node as Element
      const display = getElementComputedStyle(child)?.display || 'inline'
      let token = getTextAlternativeInternal(child, options)
      if (display !== 'inline' || child.nodeName === 'BR') token = ' ' + token + ' '
      tokens.push(token)
    } else if (node.nodeType === 3) {
      tokens.push(node.textContent || '')
    }
  }
  tokens.push(getCSSContent(element, '::before') || '')
  const content = getCSSContent(element)
  if (content !== undefined) {
    tokens.push(content)
  } else {
    const assignedNodes = element.nodeName === 'SLOT' ? (element as HTMLSlotElement).assignedNodes() : []
    if (assignedNodes.length) {
      for (const child of assignedNodes) visit(child, false)
    } else {
      for (let child = element.firstChild; child; child = child.nextSibling) visit(child, true)
      if (element.shadowRoot) {
        for (let child = element.shadowRoot.firstChild; child; child = child.nextSibling) visit(child, true)
      }
      for (const owned of getIdRefs(element, element.getAttribute('aria-owns'))) visit(owned, true)
    }
  }
  tokens.push(getCSSContent(element, '::after') || '')
  return tokens.join('')
}

export const kAriaSelectedRoles = ['gridcell', 'option', 'row', 'tab', 'rowheader', 'columnheader', 'treeitem']

export function getAriaSelected(element: Element): boolean {
  if (elementSafeTagName(element) === 'OPTION') return (element as HTMLOptionElement).selected
  if (kAriaSelectedRoles.includes(getAriaRole(element) || '')) return getAriaBoolean(element.getAttribute('aria-selected')) === true
  return false
}

export const kAriaCheckedRoles = ['checkbox', 'menuitemcheckbox', 'option', 'radio', 'switch', 'menuitemradio', 'treeitem']

export function getChecked(element: Element, allowMixed: boolean): boolean | 'mixed' | 'error' {
  const tagName = elementSafeTagName(element)
  if (allowMixed && tagName === 'INPUT' && (element as HTMLInputElement).indeterminate) return 'mixed'
  if (tagName === 'INPUT' && ['checkbox', 'radio'].includes((element as HTMLInputElement).type)) return (element as HTMLInputElement).checked
  if (kAriaCheckedRoles.includes(getAriaRole(element) || '')) {
    const checked = element.getAttribute('aria-checked')
    if (checked === 'true') return true
    if (allowMixed && checked === 'mixed') return 'mixed'
    return false
  }
  return 'error'
}

export function getAriaChecked(element: Element): boolean | 'mixed' {
  const result = getChecked(element, true)
  return result === 'error' ? false : result
}

export const kAriaInvalidRoles = ['application', 'checkbox', 'columnheader', 'combobox', 'gridcell', 'listbox', 'radiogroup', 'rowheader', 'searchbox', 'slider', 'spinbutton', 'switch', 'textbox', 'tree']

export function getAriaInvalid(element: Element): 'false' | 'true' | 'grammar' | 'spelling' {
  const ariaInvalid = element.getAttribute('aria-invalid')
  if (!ariaInvalid || ariaInvalid.trim() === '' || ariaInvalid.toLocaleLowerCase() === 'false') return 'false'
  if (ariaInvalid === 'true' || ariaInvalid === 'grammar' || ariaInvalid === 'spelling') return ariaInvalid
  return 'true'
}

export function getElementAccessibleDescription(element: Element, includeHidden: boolean): string {
  if (element.hasAttribute('aria-describedby')) {
    const describedBy = getIdRefs(element, element.getAttribute('aria-describedby'))
    return asFlatString(describedBy.map((ref) => getTextAlternativeInternal(ref, { includeHidden, visitedElements: new Set(), embeddedInLabelledBy: { element: ref, hidden: isElementHiddenForAria(ref) } })).join(' '))
  }
  if (element.hasAttribute('aria-description')) return asFlatString(element.getAttribute('aria-description') || '')
  return asFlatString(element.getAttribute('title') || '')
}

const kAriaReadonlyRoles = ['checkbox', 'combobox', 'grid', 'gridcell', 'listbox', 'radiogroup', 'slider', 'spinbutton', 'textbox', 'columnheader', 'rowheader', 'searchbox', 'switch', 'treegrid']

export function getReadonly(element: Element): boolean | 'error' {
  const tagName = elementSafeTagName(element)
  if (['INPUT', 'TEXTAREA', 'SELECT'].includes(tagName)) return element.hasAttribute('readonly')
  if (kAriaReadonlyRoles.includes(getAriaRole(element) || '')) return element.getAttribute('aria-readonly') === 'true'
  if ((element as HTMLElement).isContentEditable) return false
  return 'error'
}

export const kAriaPressedRoles = ['button']

export function getAriaPressed(element: Element): boolean | 'mixed' {
  if (kAriaPressedRoles.includes(getAriaRole(element) || '')) {
    const pressed = element.getAttribute('aria-pressed')
    if (pressed === 'true') return true
    if (pressed === 'mixed') return 'mixed'
  }
  return false
}

export const kAriaExpandedRoles = ['application', 'button', 'checkbox', 'combobox', 'gridcell', 'link', 'listbox', 'menuitem', 'row', 'rowheader', 'tab', 'treeitem', 'columnheader', 'menuitemcheckbox', 'menuitemradio', 'rowheader', 'switch']

export function getAriaExpanded(element: Element): boolean | undefined {
  if (elementSafeTagName(element) === 'DETAILS') return (element as HTMLDetailsElement).open
  if (kAriaExpandedRoles.includes(getAriaRole(element) || '')) {
    const expanded = element.getAttribute('aria-expanded')
    if (expanded === null) return undefined
    return expanded === 'true'
  }
  return undefined
}

export const kAriaLevelRoles = ['heading', 'listitem', 'row', 'treeitem']

export function getAriaLevel(element: Element): number {
  const native = ({ H1: 1, H2: 2, H3: 3, H4: 4, H5: 5, H6: 6 } as Record<string, number>)[elementSafeTagName(element)]
  if (native) return native
  if (kAriaLevelRoles.includes(getAriaRole(element) || '')) {
    const attr = element.getAttribute('aria-level')
    const value = attr === null ? Number.NaN : Number(attr)
    if (Number.isInteger(value) && value >= 1) return value
  }
  return 0
}

export const kAriaDisabledRoles = ['application', 'button', 'composite', 'gridcell', 'group', 'input', 'link', 'menuitem', 'scrollbar', 'separator', 'tab', 'checkbox', 'columnheader', 'combobox', 'grid', 'listbox', 'menu', 'menubar', 'menuitemcheckbox', 'menuitemradio', 'option', 'radio', 'radiogroup', 'row', 'rowheader', 'searchbox', 'select', 'slider', 'spinbutton', 'switch', 'tablist', 'textbox', 'toolbar', 'tree', 'treegrid', 'treeitem']

export function getAriaDisabled(element: Element): boolean {
  return isNativelyDisabled(element) || hasExplicitAriaDisabled(element)
}

function isNativelyDisabled(element: Element): boolean {
  const isNativeFormControl = ['BUTTON', 'INPUT', 'SELECT', 'TEXTAREA', 'OPTION', 'OPTGROUP'].includes(elementSafeTagName(element))
  return isNativeFormControl && (element.hasAttribute('disabled') || belongsToDisabledOptGroup(element) || belongsToDisabledFieldSet(element))
}

function belongsToDisabledOptGroup(element: Element): boolean {
  return elementSafeTagName(element) === 'OPTION' && !!element.closest('OPTGROUP[DISABLED]')
}

function belongsToDisabledFieldSet(element: Element): boolean {
  const fieldSetElement = element.closest('FIELDSET[DISABLED]')
  if (!fieldSetElement) return false
  const legendElement = fieldSetElement.querySelector(':scope > LEGEND')
  return !legendElement || !legendElement.contains(element)
}

function hasExplicitAriaDisabled(element: Element): boolean {
  if (!kAriaDisabledRoles.includes(getAriaRole(element) || '')) return false
  return hasAriaDisabledInChain(element)
}

function hasAriaDisabledInChain(element: Element): boolean {
  return remember(
    (c) => c.disabled,
    element,
    () => {
      const attribute = (element.getAttribute('aria-disabled') || '').toLowerCase()
      if (attribute === 'true') return true
      if (attribute === 'false') return false
      const parent = parentElementOrShadowHost(element)
      return parent ? hasAriaDisabledInChain(parent) : false
    },
  )
}

export function normalizeWhiteSpace(text: string): string {
  return text.replace(/[\u200b\u00ad]/g, '').trim().replace(/\s+/g, ' ')
}

function shouldSkipForTextMatching(element: Element | ShadowRoot): boolean {
  const document = element.ownerDocument
  return element.nodeName === 'SCRIPT' || element.nodeName === 'NOSCRIPT' || element.nodeName === 'STYLE' || !!(document?.head && document.head.contains(element))
}

export function elementText(root: Element | ShadowRoot): ElementText {
  return remember(
    (c) => c.text,
    root as Node,
    () => {
      let value: ElementText = { full: '', normalized: '', immediate: [] }
      if (shouldSkipForTextMatching(root)) return value
      let currentImmediate = ''
      const input = root as HTMLInputElement
      if (root.nodeName === 'INPUT' && (input.type === 'submit' || input.type === 'button' || input.type === 'reset')) {
        value = { full: input.value, normalized: normalizeWhiteSpace(input.value), immediate: [input.value] }
      } else {
        for (let child = root.firstChild; child; child = child.nextSibling) {
          if (child.nodeType === 3) {
            value.full += child.nodeValue || ''
            currentImmediate += child.nodeValue || ''
          } else if (child.nodeType === 8) {
            continue
          } else {
            if (currentImmediate) value.immediate.push(currentImmediate)
            currentImmediate = ''
            if (child.nodeType === 1) value.full += elementText(child as Element).full
          }
        }
        if (currentImmediate) value.immediate.push(currentImmediate)
        if ((root as Element).shadowRoot) value.full += elementText((root as Element).shadowRoot as ShadowRoot).full
        if (value.full) value.normalized = normalizeWhiteSpace(value.full)
      }
      return value
    },
  )
}

export function elementMatchesText(element: Element, matcher: TextMatch): 'none' | 'self' | 'selfAndChildren' {
  if (shouldSkipForTextMatching(element)) return 'none'
  if (!matcher(elementText(element))) return 'none'
  for (let child = element.firstChild; child; child = child.nextSibling) {
    if (child.nodeType === 1 && matcher(elementText(child as Element))) return 'selfAndChildren'
  }
  if (element.shadowRoot && matcher(elementText(element.shadowRoot))) return 'selfAndChildren'
  return 'self'
}

export function getElementLabels(element: Element): ElementText[] {
  const labels = getAriaLabelledByElements(element)
  if (labels) return labels.map((label) => elementText(label))
  const ariaLabel = element.getAttribute('aria-label')
  if (ariaLabel !== null && !!ariaLabel.trim()) return [{ full: ariaLabel, normalized: normalizeWhiteSpace(ariaLabel), immediate: [ariaLabel] }]
  const isNonHiddenInput = element.nodeName === 'INPUT' && (element as HTMLInputElement).type !== 'hidden'
  if (['BUTTON', 'METER', 'OUTPUT', 'PROGRESS', 'SELECT', 'TEXTAREA'].includes(element.nodeName) || isNonHiddenInput) return labelsOfControl(element).map((label) => elementText(label))
  return []
}

export function createTextMatcher(selector: string): TextMatcher {
  const slash = selector.lastIndexOf('/')
  if (selector[0] === '/' && slash > 0 && /^[dgimsuvy]*$/.test(selector.slice(slash + 1))) {
    const re = new RegExp(selector.slice(1, slash), selector.slice(slash + 1))
    const match: TextMatch = (text) => {
      re.lastIndex = 0
      return re.test(text.full)
    }
    return { match, tiers: [match] }
  }
  const quote = selector[0]
  const last = selector[selector.length - 1]
  let strict = false
  if (selector.length > 1 && (quote === '"' || quote === "'")) {
    if (last === quote) {
      selector = selector.slice(1, -1)
      strict = true
    } else if (selector.length > 2 && (last === 'i' || last === 's') && selector[selector.length - 2] === quote) {
      selector = selector.slice(1, -2)
      strict = last === 's'
    }
  }
  selector = normalizeWhiteSpace(selector)
  const exact: TextMatch = (text) => text.normalized === selector
  if (strict) return { match: exact, tiers: [exact] }
  const lower = selector.toLowerCase()
  const lax: TextMatch = (text) => text.normalized.toLowerCase().includes(lower)
  return { match: lax, tiers: [exact, lax] }
}

export function role(el: Element): string {
  return getAriaRole(el) ?? ''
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

export function name(el: Element, includeHidden = false): string {
  return getElementAccessibleName(el, includeHidden) || (getAriaRole(el) ? '' : text(el))
}

export function text(el: Element): string {
  return collapse((el as HTMLElement).innerText || el.textContent)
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

export function roots(doc: Document = document): (Document | ShadowRoot)[] {
  const out: (Document | ShadowRoot)[] = [doc]
  for (let i = 0; i < out.length; i++) {
    for (const el of out[i].querySelectorAll('*')) {
      if (el.shadowRoot && !out.includes(el.shadowRoot)) out.push(el.shadowRoot)
    }
  }
  return out
}

export function queryAll(selector: string, doc: Document = document): Element[] {
  const out: Element[] = []
  for (const root of roots(doc)) {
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

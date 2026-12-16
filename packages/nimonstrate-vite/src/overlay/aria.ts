import {
  beginAriaCaches,
  endAriaCaches,
  getAriaChecked,
  getAriaDisabled,
  getAriaExpanded,
  getAriaInvalid,
  getAriaLevel,
  getAriaPressed,
  getAriaRole,
  getAriaSelected,
  getCSSContent,
  getElementAccessibleName,
  getElementComputedStyle,
  isElementHiddenForAria,
  isElementStyleVisibilityVisible,
  isElementVisible,
  isVisibleTextNode,
  kAriaCheckedRoles,
  kAriaDisabledRoles,
  kAriaExpandedRoles,
  kAriaInvalidRoles,
  kAriaLevelRoles,
  kAriaPressedRoles,
  kAriaSelectedRoles,
  normalizeWhiteSpace,
} from './dom'

export interface AriaNode {
  role: string
  name: string
  children: (AriaNode | string)[]
  props: Record<string, string>
  checked?: boolean | 'mixed'
  disabled?: boolean
  expanded?: boolean
  invalid?: boolean | 'grammar' | 'spelling'
  level?: number
  pressed?: boolean | 'mixed'
  selected?: boolean
}

interface TextValue {
  raw: string
  normalized: string
}

interface RegexValue {
  pattern: string
}

export interface AriaTemplateText {
  kind: 'text'
  text: TextValue
}

export interface AriaTemplateRole {
  kind: 'role'
  role: string
  name?: string | RegexValue
  children?: AriaTemplateNode[]
  props?: Record<string, TextValue>
  containerMode?: 'contain' | 'equal' | 'deep-equal'
  checked?: boolean | 'mixed'
  disabled?: boolean
  expanded?: boolean
  invalid?: boolean | 'grammar' | 'spelling'
  level?: number
  pressed?: boolean | 'mixed'
  selected?: boolean
}

export type AriaTemplateNode = AriaTemplateText | AriaTemplateRole

function isInline(element: Element): boolean {
  const style = getElementComputedStyle(element)
  if (!style) return false
  if (style.display === 'contents') {
    for (let child = element.firstChild; child; child = child.nextSibling) {
      if (child.nodeType === 1 && isElementVisible(child as Element)) return false
      if (child.nodeType === 3 && isVisibleTextNode(child)) return true
    }
    return false
  }
  if (!isElementStyleVisibilityVisible(element, style)) return false
  return style.display === 'inline'
}

function truncateDataUrl(url: string): string {
  if (!url.startsWith('data:')) return url
  const comma = url.indexOf(',')
  if (comma === -1) return url
  return url.slice(0, comma + 1) + '…'
}

function toAriaNode(element: Element): AriaNode | null {
  if (element.nodeName === 'IFRAME' || element.nodeName === 'FRAME') return { role: 'iframe', name: '', children: [], props: {} }
  const role = getAriaRole(element)
  if (!role || role === 'presentation' || role === 'none') return null
  const name = getElementAccessibleName(element, false)
  if (role === 'generic' && isInline(element) && element.childNodes.length === 1 && element.childNodes[0].nodeType === 3) return null
  const result: AriaNode = { role, name: normalizeWhiteSpace(name), children: [], props: {} }
  if (kAriaCheckedRoles.includes(role)) result.checked = getAriaChecked(element)
  if (kAriaDisabledRoles.includes(role)) result.disabled = getAriaDisabled(element)
  if (kAriaExpandedRoles.includes(role)) result.expanded = getAriaExpanded(element)
  if (kAriaInvalidRoles.includes(role)) {
    const invalid = getAriaInvalid(element)
    result.invalid = invalid === 'false' ? false : invalid === 'true' ? true : invalid
  }
  if (kAriaLevelRoles.includes(role)) result.level = getAriaLevel(element)
  if (kAriaPressedRoles.includes(role)) result.pressed = getAriaPressed(element)
  if (kAriaSelectedRoles.includes(role)) result.selected = getAriaSelected(element)
  if (element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) {
    if (element.type !== 'checkbox' && element.type !== 'radio' && element.type !== 'file') result.children = [element.value]
  }
  return result
}

function mergeStringChildren(node: AriaNode) {
  const children: (AriaNode | string)[] = []
  const buffer: string[] = []
  const flush = () => {
    if (!buffer.length) return
    const text = normalizeWhiteSpace(buffer.join(''))
    if (text) children.push(text)
    buffer.length = 0
  }
  for (const child of node.children) {
    if (typeof child === 'string') {
      buffer.push(child)
    } else {
      flush()
      children.push(child)
    }
  }
  flush()
  node.children = children
  if (node.children.length === 1 && node.children[0] === node.name) node.children = []
}

function distill(node: AriaNode) {
  const children: (AriaNode | string)[] = []
  const visit = (child: AriaNode | string) => {
    if (typeof child === 'string') {
      children.push(child)
      return
    }
    distill(child)
    if (child.role === 'generic' && !child.name && !child.children.length) return
    children.push(child)
  }
  node.children.forEach(visit)
  node.children = children
  mergeStringChildren(node)
}

export function generateAriaTree(rootElement: Element): AriaNode {
  const visited = new Set<Node>()
  const root: AriaNode = { role: 'fragment', name: '', children: [], props: {} }
  const visit = (ariaNode: AriaNode, node: Node, parentElementVisible: boolean) => {
    if (visited.has(node)) return
    visited.add(node)
    if (node.nodeType === 3 && node.nodeValue) {
      if (!parentElementVisible) return
      if (ariaNode.role !== 'textbox') ariaNode.children.push(node.nodeValue)
      return
    }
    if (node.nodeType !== 1) return
    const element = node as Element
    const visible = !isElementHiddenForAria(element)
    if (!visible) return
    const ariaChildren: Element[] = []
    if (element.hasAttribute('aria-owns')) {
      for (const id of (element.getAttribute('aria-owns') ?? '').split(/\s+/)) {
        const owned = rootElement.ownerDocument.getElementById(id)
        if (owned) ariaChildren.push(owned)
      }
    }
    const childAriaNode = toAriaNode(element)
    if (childAriaNode) ariaNode.children.push(childAriaNode)
    processElement(childAriaNode || ariaNode, element, ariaChildren, visible)
  }
  const processElement = (ariaNode: AriaNode, element: Element, ariaChildren: Element[], parentElementVisible: boolean) => {
    const display = getElementComputedStyle(element)?.display || 'inline'
    const treatAsBlock = display !== 'inline' || element.nodeName === 'BR' ? ' ' : ''
    if (treatAsBlock) ariaNode.children.push(treatAsBlock)
    ariaNode.children.push(getCSSContent(element, '::before') || '')
    const assignedNodes = element.nodeName === 'SLOT' ? (element as HTMLSlotElement).assignedNodes() : []
    if (assignedNodes.length) {
      for (const child of assignedNodes) visit(ariaNode, child, parentElementVisible)
    } else {
      for (let child = element.firstChild; child; child = child.nextSibling) {
        if (!(child as Element).assignedSlot) visit(ariaNode, child, parentElementVisible)
      }
      if (element.shadowRoot) {
        for (let child = element.shadowRoot.firstChild; child; child = child.nextSibling) visit(ariaNode, child, parentElementVisible)
      }
    }
    for (const child of ariaChildren) visit(ariaNode, child, parentElementVisible)
    ariaNode.children.push(getCSSContent(element, '::after') || '')
    if (treatAsBlock) ariaNode.children.push(treatAsBlock)
    if (ariaNode.children.length === 1 && ariaNode.name === ariaNode.children[0]) ariaNode.children = []
    if (ariaNode.role === 'link' && element.hasAttribute('href')) ariaNode.props.url = truncateDataUrl(element.getAttribute('href') ?? '')
    if (ariaNode.role === 'textbox' && element.hasAttribute('placeholder') && element.getAttribute('placeholder') !== ariaNode.name) ariaNode.props.placeholder = element.getAttribute('placeholder') ?? ''
  }
  beginAriaCaches()
  try {
    visit(root, rootElement, true)
  } finally {
    endAriaCaches()
  }
  distill(root)
  return root
}

function yamlStringNeedsQuotes(str: string): boolean {
  if (str.length === 0) return true
  if (/^\s|\s$/.test(str)) return true
  if (/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f]/.test(str)) return true
  if (/^-/.test(str)) return true
  if (/[\n:](\s|$)/.test(str)) return true
  if (/\s#/.test(str)) return true
  if (/[\n\r]/.test(str)) return true
  if (/^[&*\],?!>|@"'#%]/.test(str)) return true
  if (/[{}`]/.test(str)) return true
  if (/^\[/.test(str)) return true
  if (!Number.isNaN(Number(str)) || ['y', 'n', 'yes', 'no', 'true', 'false', 'on', 'off', 'null'].includes(str.toLowerCase())) return true
  return false
}

function yamlEscapeKeyIfNeeded(str: string): string {
  if (!yamlStringNeedsQuotes(str)) return str
  return `'` + str.replace(/'/g, `''`) + `'`
}

function yamlEscapeValueIfNeeded(str: string): string {
  if (!yamlStringNeedsQuotes(str)) return str
  const escapes: Record<string, string> = { '\\': '\\\\', '"': '\\"', '\b': '\\b', '\f': '\\f', '\n': '\\n', '\r': '\\r', '\t': '\\t' }
  return '"' + str.replace(/[\\"\x00-\x1f\x7f-\x9f]/g, (c) => escapes[c] ?? '\\x' + c.charCodeAt(0).toString(16).padStart(2, '0')) + '"'
}

export function renderAriaTree(root: AriaNode): string {
  const lines: string[] = []
  const indent = (depth: number) => '  '.repeat(depth)
  const visitText = (text: string, depth: number) => {
    const escaped = yamlEscapeValueIfNeeded(text)
    if (escaped) lines.push(indent(depth) + '- text: ' + escaped)
  }
  const createKey = (node: AriaNode) => {
    let key = node.role
    if (node.name && node.name.length <= 900) key += ' ' + JSON.stringify(node.name)
    if (node.checked === 'mixed') key += ' [checked=mixed]'
    if (node.checked === true) key += ' [checked]'
    if (node.disabled) key += ' [disabled]'
    if (node.expanded) key += ' [expanded]'
    if (node.invalid === 'grammar' || node.invalid === 'spelling') key += ` [invalid=${node.invalid}]`
    if (node.invalid === true) key += ' [invalid]'
    if (node.level) key += ` [level=${node.level}]`
    if (node.pressed === 'mixed') key += ' [pressed=mixed]'
    if (node.pressed === true) key += ' [pressed]'
    if (node.selected === true) key += ' [selected]'
    return key
  }
  const visit = (node: AriaNode, depth: number) => {
    const escapedKey = indent(depth) + '- ' + yamlEscapeKeyIfNeeded(createKey(node))
    const single = node.children.length === 1 && typeof node.children[0] === 'string' && !Object.keys(node.props).length ? (node.children[0] as string) : undefined
    if (single === undefined && !node.children.length && !Object.keys(node.props).length) {
      lines.push(escapedKey)
    } else if (single !== undefined) {
      lines.push(escapedKey + ': ' + yamlEscapeValueIfNeeded(single))
    } else {
      lines.push(escapedKey + ':')
      for (const [name, value] of Object.entries(node.props)) lines.push(indent(depth + 1) + '- /' + name + ': ' + yamlEscapeValueIfNeeded(value))
      for (const child of node.children) {
        if (typeof child === 'string') visitText(child, depth + 1)
        else visit(child, depth + 1)
      }
    }
  }
  for (const node of root.role === 'fragment' ? root.children : [root]) {
    if (typeof node === 'string') visitText(node, 0)
    else visit(node, 0)
  }
  return lines.join('\n')
}

type Yaml = { kind: 'seq'; items: Yaml[] } | { kind: 'map'; entries: { key: Yaml; value: Yaml | null }[] } | { kind: 'scalar'; value: string | number | boolean | null }

interface Line {
  indent: number
  text: string
  number: number
}

function quoted(text: string): { value: string; rest: string } | null {
  const quote = text[0]
  if (quote !== '"' && quote !== "'") return null
  let value = ''
  for (let i = 1; i < text.length; i++) {
    const c = text[i]
    if (quote === "'" && c === "'") {
      if (text[i + 1] === "'") {
        value += "'"
        i++
        continue
      }
      return { value, rest: text.slice(i + 1) }
    }
    if (quote === '"' && c === '\\') {
      const next = text[++i]
      const simple: Record<string, string> = { n: '\n', t: '\t', r: '\r', b: '\b', f: '\f', '0': '\0', '"': '"', '\\': '\\', '/': '/', ' ': ' ' }
      if (next === 'x' || next === 'u') {
        const size = next === 'x' ? 2 : 4
        value += String.fromCharCode(Number.parseInt(text.slice(i + 1, i + 1 + size), 16))
        i += size
      } else {
        value += simple[next] ?? next
      }
      continue
    }
    if (quote === '"' && c === '"') return { value, rest: text.slice(i + 1) }
    value += c
  }
  throw new Error(`Unterminated string ${text}`)
}

function plain(text: string): Yaml {
  const value = text.trim()
  if (value === 'true' || value === 'false') return { kind: 'scalar', value: value === 'true' }
  if (value === 'null' || value === '~') return { kind: 'scalar', value: null }
  if (value !== '' && !Number.isNaN(Number(value))) return { kind: 'scalar', value: Number(value) }
  return { kind: 'scalar', value }
}

function stripComment(text: string): string {
  const hash = text.search(/(^|\s)#/)
  return hash < 0 ? text : text.slice(0, hash).trimEnd()
}

function scalar(text: string): Yaml {
  const q = quoted(text)
  if (!q) return plain(stripComment(text))
  if (stripComment(q.rest).trim()) throw new Error(`Unexpected text after a quoted string: ${text}`)
  return { kind: 'scalar', value: q.value }
}

function entry(text: string): { key: Yaml; value: string } | null {
  const q = quoted(text)
  if (q) {
    const rest = q.rest.trimStart()
    if (!rest.startsWith(':')) return null
    return { key: { kind: 'scalar', value: q.value }, value: rest.slice(1) }
  }
  const match = /:(\s|$)/.exec(text)
  if (!match) return null
  return { key: { kind: 'scalar', value: text.slice(0, match.index).trim() }, value: text.slice(match.index + 1) }
}

function parseYaml(source: string): Yaml | null {
  const lines: Line[] = []
  source.split('\n').forEach((raw, index) => {
    const text = raw.replace(/\s+$/, '')
    if (!text.trim() || /^\s*#/.test(text)) return
    if (/^\s*\t/.test(text)) throw new Error(`Tabs are not allowed for indentation, line ${index + 1}`)
    lines.push({ indent: text.length - text.trimStart().length, text: text.trimStart(), number: index + 1 })
  })
  let at = 0
  const block = (indent: number): Yaml => {
    const items: Yaml[] = []
    while (at < lines.length && lines[at].indent === indent && (lines[at].text === '-' || lines[at].text.startsWith('- '))) {
      const line = lines[at++]
      const content = line.text.slice(1).trim()
      const nested = () => (at < lines.length && lines[at].indent > indent ? block(lines[at].indent) : null)
      if (!content) {
        items.push(nested() ?? { kind: 'scalar', value: null })
        continue
      }
      const pair = entry(content)
      if (!pair) {
        items.push(scalar(content))
        continue
      }
      const value = pair.value.trim() ? scalar(pair.value.trim()) : nested()
      items.push({ kind: 'map', entries: [{ key: pair.key, value }] })
    }
    if (at < lines.length && lines[at].indent >= indent && items.length) throw new Error(`Unexpected indentation at line ${lines[at].number}`)
    if (!items.length) {
      if (at < lines.length) throw new Error(`Aria snapshot must be a YAML sequence, elements starting with " -", line ${lines[at].number}`)
      return { kind: 'seq', items }
    }
    return { kind: 'seq', items }
  }
  if (!lines.length) return null
  const result = block(lines[0].indent)
  if (at < lines.length) throw new Error(`Unexpected indentation at line ${lines[at].number}`)
  return result
}

function textValue(value: string): TextValue {
  return { raw: value, normalized: value.replace(/[\u200b\u00ad]/g, '').replace(/[\r\n\s\t]+/g, ' ').trim() }
}

class KeyParser {
  private pos = 0

  constructor(private input: string) {}

  static parse(text: string): AriaTemplateRole {
    try {
      return new KeyParser(text).parse()
    } catch (error) {
      const at = (error as { pos?: number }).pos
      if (at === undefined) throw error
      throw new Error(`${(error as Error).message}:\n\n${text}\n${' '.repeat(at)}^\n`)
    }
  }

  private peek(): string {
    return this.input[this.pos] || ''
  }
  private next(): string | null {
    return this.pos < this.input.length ? this.input[this.pos++] : null
  }
  private eof(): boolean {
    return this.pos >= this.input.length
  }
  private isWhitespace(): boolean {
    return !this.eof() && /\s/.test(this.peek())
  }
  private skipWhitespace() {
    while (this.isWhitespace()) this.pos++
  }
  private fail(message: string, offset = 0): never {
    throw Object.assign(new Error(message), { pos: offset || this.pos })
  }
  private identifier(type: string): string {
    if (this.eof()) this.fail(`Unexpected end of input when expecting ${type}`)
    const start = this.pos
    while (!this.eof() && /[a-zA-Z]/.test(this.peek())) this.pos++
    return this.input.slice(start, this.pos)
  }
  private string(): string {
    let result = ''
    let escaped = false
    while (!this.eof()) {
      const ch = this.next() as string
      if (escaped) {
        result += ch
        escaped = false
      } else if (ch === '\\') {
        escaped = true
      } else if (ch === '"') {
        return result
      } else {
        result += ch
      }
    }
    return this.fail('Unterminated string')
  }
  private regex(): RegexValue {
    let result = ''
    let escaped = false
    let insideClass = false
    while (!this.eof()) {
      const ch = this.next() as string
      if (escaped) {
        result += ch
        escaped = false
      } else if (ch === '\\') {
        escaped = true
        result += ch
      } else if (ch === '/' && !insideClass) {
        return { pattern: result }
      } else if (ch === '[') {
        insideClass = true
        result += ch
      } else if (ch === ']' && insideClass) {
        result += ch
        insideClass = false
      } else {
        result += ch
      }
    }
    return this.fail('Unterminated regex')
  }
  private stringOrRegex(): string | RegexValue | null {
    const ch = this.peek()
    if (ch === '"') {
      this.next()
      return normalizeWhiteSpace(this.string())
    }
    if (ch === '/') {
      this.next()
      return this.regex()
    }
    return null
  }
  private attributes(result: AriaTemplateRole) {
    let errorPos = this.pos
    for (;;) {
      this.skipWhitespace()
      if (this.peek() !== '[') break
      this.next()
      this.skipWhitespace()
      errorPos = this.pos
      const flagName = this.identifier('attribute')
      this.skipWhitespace()
      let flagValue = ''
      if (this.peek() === '=') {
        this.next()
        this.skipWhitespace()
        errorPos = this.pos
        while (this.peek() !== ']' && !this.isWhitespace() && !this.eof()) flagValue += this.next()
      }
      this.skipWhitespace()
      if (this.peek() !== ']') this.fail('Expected ]')
      this.next()
      this.apply(result, flagName, flagValue || 'true', errorPos)
    }
  }
  private parse(): AriaTemplateRole {
    this.skipWhitespace()
    const role = this.identifier('role')
    this.skipWhitespace()
    const name = this.stringOrRegex() || ''
    const result: AriaTemplateRole = { kind: 'role', role, name }
    this.attributes(result)
    this.skipWhitespace()
    if (!this.eof()) this.fail('Unexpected input')
    return result
  }
  private check(value: boolean, message: string, at: number) {
    if (!value) this.fail(message, at)
  }
  private apply(node: AriaTemplateRole, key: string, value: string, at: number) {
    const bool = value === 'true' || value === 'false'
    switch (key) {
      case 'checked':
        this.check(bool || value === 'mixed', 'Value of "checked" attribute must be a boolean or "mixed"', at)
        node.checked = value === 'mixed' ? 'mixed' : value === 'true'
        return
      case 'disabled':
        this.check(bool, 'Value of "disabled" attribute must be a boolean', at)
        node.disabled = value === 'true'
        return
      case 'expanded':
        this.check(bool, 'Value of "expanded" attribute must be a boolean', at)
        node.expanded = value === 'true'
        return
      case 'active':
        this.check(bool, 'Value of "active" attribute must be a boolean', at)
        return
      case 'invalid':
        this.check(bool || value === 'grammar' || value === 'spelling', 'Value of "invalid" attribute must be a boolean, "grammar" or "spelling"', at)
        node.invalid = bool ? value === 'true' : (value as 'grammar' | 'spelling')
        return
      case 'level':
        this.check(!Number.isNaN(Number(value)), 'Value of "level" attribute must be a number', at)
        node.level = Number(value)
        return
      case 'pressed':
        this.check(bool || value === 'mixed', 'Value of "pressed" attribute must be a boolean or "mixed"', at)
        node.pressed = value === 'mixed' ? 'mixed' : value === 'true'
        return
      case 'selected':
        this.check(bool, 'Value of "selected" attribute must be a boolean', at)
        node.selected = value === 'true'
        return
    }
    this.fail(`Unsupported attribute [${key}]`, at)
  }
}

function unshift(snapshot: string): string {
  const lines = snapshot.split('\n')
  let prefix = 100
  for (const line of lines) {
    if (!line.trim()) continue
    const match = /^(\s*)/.exec(line)
    if (match && match[1].length < prefix) prefix = match[1].length
  }
  return lines
    .filter((line) => line.trim())
    .map((line) => line.substring(prefix))
    .join('\n')
}

export function parseAriaSnapshot(text: string): AriaTemplateNode {
  const document = parseYaml(unshift(text))
  const fragment: AriaTemplateRole = { kind: 'role', role: 'fragment' }
  const convertSeq = (container: AriaTemplateRole, seq: Yaml) => {
    if (seq.kind !== 'seq') throw new Error('Aria snapshot must be a YAML sequence, elements starting with " -"')
    for (const item of seq.items) {
      if (item.kind === 'scalar' && typeof item.value === 'string') {
        container.children = container.children || []
        container.children.push(KeyParser.parse(item.value))
      } else if (item.kind === 'map') {
        convertMap(container, item)
      } else {
        throw new Error('Sequence items should be strings or maps')
      }
    }
  }
  const convertMap = (container: AriaTemplateRole, map: Extract<Yaml, { kind: 'map' }>) => {
    for (const { key, value } of map.entries) {
      container.children = container.children || []
      if (key.kind !== 'scalar' || typeof key.value !== 'string') throw new Error('Only string keys are supported')
      const name = key.value
      const text = value?.kind === 'scalar' && typeof value.value === 'string' ? value.value : undefined
      if (name === 'text') {
        if (text === undefined) throw new Error('Text value should be a string')
        container.children.push({ kind: 'text', text: textValue(text) })
        continue
      }
      if (name === '/children') {
        if (text !== 'contain' && text !== 'equal' && text !== 'deep-equal') throw new Error('Strict value should be "contain", "equal" or "deep-equal"')
        container.containerMode = text
        continue
      }
      if (name.startsWith('/')) {
        if (text === undefined) throw new Error('Property value should be a string')
        container.props = container.props ?? {}
        container.props[name.slice(1)] = textValue(text)
        continue
      }
      const childNode = KeyParser.parse(name)
      if (value?.kind === 'scalar') {
        if (value.value === null) throw new Error('Node value should be a string or a sequence')
        container.children.push({ ...childNode, children: [{ kind: 'text', text: textValue(String(value.value)) }] })
        continue
      }
      if (value?.kind === 'seq') {
        container.children.push(childNode)
        convertSeq(childNode, value)
        continue
      }
      throw new Error('Map values should be strings or sequences')
    }
  }
  if (!document) throw new Error('Aria snapshot must be a YAML sequence, elements starting with " -"')
  convertSeq(fragment, document)
  if (fragment.children?.length === 1 && (!fragment.containerMode || fragment.containerMode === 'contain')) return fragment.children[0]
  return fragment
}

function matchesStringOrRegex(text: string, template: string | RegexValue | undefined): boolean {
  if (!template) return true
  if (!text) return false
  if (typeof template === 'string') return text === template
  return !!text.match(new RegExp(template.pattern))
}

function matchesTextValue(text: string | undefined, template: TextValue | undefined): boolean {
  if (!template?.normalized) return true
  if (!text) return false
  if (text === template.normalized || text === template.raw) return true
  const raw = template.raw
  if (raw.startsWith('/') && raw.endsWith('/') && raw.length > 1) {
    try {
      return !!text.match(new RegExp(raw.slice(1, -1)))
    } catch {
      return false
    }
  }
  return false
}

function matchesNode(node: AriaNode | string, template: AriaTemplateNode, isDeepEqual: boolean): boolean {
  if (typeof node === 'string' && template.kind === 'text') return matchesTextValue(node, template.text)
  if (node === null || typeof node !== 'object' || template.kind !== 'role') return false
  if (template.role !== 'fragment' && template.role !== node.role) return false
  if (template.checked !== undefined && template.checked !== node.checked) return false
  if (template.disabled !== undefined && template.disabled !== node.disabled) return false
  if (template.expanded !== undefined && template.expanded !== node.expanded) return false
  if (template.invalid !== undefined && template.invalid !== node.invalid) return false
  if (template.level !== undefined && template.level !== node.level) return false
  if (template.pressed !== undefined && template.pressed !== node.pressed) return false
  if (template.selected !== undefined && template.selected !== node.selected) return false
  if (!matchesStringOrRegex(node.name, template.name)) return false
  if (!matchesTextValue(node.props.url, template.props?.url)) return false
  if (template.containerMode === 'contain') return containsList(node.children || [], template.children || [])
  if (template.containerMode === 'equal') return listEqual(node.children || [], template.children || [], false)
  if (template.containerMode === 'deep-equal' || isDeepEqual) return listEqual(node.children || [], template.children || [], true)
  return containsList(node.children || [], template.children || [])
}

function listEqual(children: (AriaNode | string)[], template: AriaTemplateNode[], isDeepEqual: boolean): boolean {
  if (template.length !== children.length) return false
  return template.every((one, i) => matchesNode(children[i], one, isDeepEqual))
}

function containsList(children: (AriaNode | string)[], template: AriaTemplateNode[]): boolean {
  if (template.length > children.length) return false
  const cc = children.slice()
  for (const t of template) {
    let c = cc.shift()
    while (c !== undefined) {
      if (matchesNode(c, t, false)) break
      c = cc.shift()
    }
    if (c === undefined) return false
  }
  return true
}

function matchesNodeDeep(root: AriaNode, template: AriaTemplateNode): boolean {
  const visit = (node: AriaNode | string): boolean => {
    if (matchesNode(node, template, false)) return true
    if (typeof node === 'string') return false
    return node.children.some(visit)
  }
  return visit(root)
}

export function matchesAriaTemplate(rootElement: Element, text: string): { matches: boolean; received: string } {
  const template = parseAriaSnapshot(text)
  const root = generateAriaTree(rootElement)
  return { matches: matchesNodeDeep(root, template), received: renderAriaTree(root) }
}

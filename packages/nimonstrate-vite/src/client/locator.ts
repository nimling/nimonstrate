import { call, ms, unsupported } from './rpc'

export type Pattern = string | RegExp

export type FileInput = string | { name: string; mimeType: string; buffer: Uint8Array }

export interface Timeout {
  timeout?: number
}

export type Modifier = 'Alt' | 'Control' | 'ControlOrMeta' | 'Meta' | 'Shift'

export interface ActionOptions extends Timeout {
  modifiers?: Modifier[]
  position?: { x: number; y: number }
  force?: boolean
  trial?: boolean
  noWaitAfter?: boolean
}

export interface ClickOptions extends ActionOptions {
  button?: 'left' | 'right' | 'middle'
  clickCount?: number
  delay?: number
}

export type SelectOption = string | { value?: string; label?: string; index?: number }

export interface RoleOptions {
  name?: Pattern
  exact?: boolean
  level?: number
  checked?: boolean
  pressed?: boolean
  expanded?: boolean
  selected?: boolean
  disabled?: boolean
  includeHidden?: boolean
}

export interface FilterOptions {
  hasText?: Pattern
  hasNotText?: Pattern
  has?: Locator
  hasNot?: Locator
  visible?: boolean
}

const roleOrder = ['name', 'exact', 'level', 'checked', 'pressed', 'expanded', 'selected', 'disabled', 'includeHidden'] as const
const roleFlags: Record<string, string> = { includeHidden: 'include-hidden' }
const prefixed = /^(text|role|label|placeholder|testid|alt|title|nim|ref|step|css|xpath)=/

export const regex = (pattern: RegExp): string => `/${pattern.source}/${pattern.flags.replace('g', '')}`
export const quote = (text: string): string => (text.includes('"') ? `'${text}'` : `"${text}"`)

export function allow(what: string, options: object | undefined, keys: string[]): void {
  for (const key of Object.keys(options ?? {})) if (!keys.includes(key)) unsupported(`${what} option ${key}`)
}

export function selector(text: string): string {
  return text
    .split(' >> ')
    .map((part) => {
      if (part === 'enter-frame' || part === 'internal:control=enter-frame') return 'enter-frame'
      if (part.startsWith('//') || part.startsWith('xpath=')) return `xpath=${part.replace(/^xpath=/, '')}`
      return prefixed.test(part) ? part : `css=${part}`
    })
    .join(' >> ')
}

function text(prefix: string, value: Pattern, exact?: boolean): string {
  if (value instanceof RegExp) {
    if (prefix !== 'text' && prefix !== 'label') unsupported(`${prefix} as a RegExp`)
    return `${prefix}=${regex(value)}`
  }
  return `${prefix}=${quote(value)}${(prefix === 'text' || prefix === 'label') && !exact ? 'i' : ''}`
}

function roleSpec(role: string, options: RoleOptions = {}): string {
  allow('getByRole', options, [...roleOrder])
  let spec = `role=${role}`
  for (const key of roleOrder) {
    const value = options[key]
    if (value === undefined) continue
    if (key === 'name') {
      const plain = value instanceof RegExp ? (/^[\w\s]+$/.test(value.source) ? value.source : unsupported('getByRole name as a RegExp')) : (value as string)
      spec += `[name=${quote(plain)}]`
    } else if (key === 'exact') {
      if (value) spec += '[exact]'
    } else spec += `[${roleFlags[key] ?? key}=${value}]`
  }
  return spec
}

export class FrameLocator {
  constructor(readonly frame: string) {}

  private inside(): Locator {
    return new Locator(`${this.frame} >> enter-frame`)
  }
  locator(query: string | Locator, options?: FilterOptions): Locator {
    return this.inside().locator(query, options)
  }
  getByRole(role: string, options?: RoleOptions): Locator {
    return this.inside().getByRole(role, options)
  }
  getByText(value: Pattern, options?: { exact?: boolean }): Locator {
    return this.inside().getByText(value, options)
  }
  getByLabel(value: Pattern, options?: { exact?: boolean }): Locator {
    return this.inside().getByLabel(value, options)
  }
  getByPlaceholder(value: Pattern): Locator {
    return this.inside().getByPlaceholder(value)
  }
  getByTestId(value: string): Locator {
    return this.inside().getByTestId(value)
  }
  getByAltText(value: Pattern): Locator {
    return this.inside().getByAltText(value)
  }
  getByTitle(value: Pattern): Locator {
    return this.inside().getByTitle(value)
  }
  frameLocator(query: string): FrameLocator {
    return this.inside().frameLocator(query)
  }
  first(): FrameLocator {
    return new FrameLocator(`${this.frame} >> first`)
  }
  last(): FrameLocator {
    return new FrameLocator(`${this.frame} >> last`)
  }
  nth(index: number): FrameLocator {
    return new FrameLocator(`${this.frame} >> nth=${index}`)
  }
  owner(): Locator {
    return new Locator(this.frame)
  }
}

function actionParams(what: string, target: string, options: ClickOptions, keys: string[]): Record<string, unknown> {
  allow(what, options, ['timeout', 'modifiers', 'position', 'force', 'trial', 'noWaitAfter', ...keys])
  return { target, modifiers: options.modifiers, position: options.position, force: options.force, trial: options.trial, timeout: ms(options.timeout) }
}

export class Locator {
  constructor(readonly target: string) {}

  private part(next: string): Locator {
    return new Locator(this.target ? `${this.target} >> ${next}` : next)
  }

  locator(query: string | Locator, options?: FilterOptions): Locator {
    const next = query instanceof Locator ? query.target : selector(query)
    const chained = this.part(next)
    return options ? chained.filter(options) : chained
  }
  getByRole(role: string, options?: RoleOptions): Locator {
    return this.part(roleSpec(role, options))
  }
  getByText(value: Pattern, options?: { exact?: boolean }): Locator {
    return this.part(text('text', value, options?.exact))
  }
  getByLabel(value: Pattern, options?: { exact?: boolean }): Locator {
    return this.part(text('label', value, options?.exact))
  }
  getByPlaceholder(value: Pattern): Locator {
    return this.part(text('placeholder', value))
  }
  getByTestId(value: string): Locator {
    return this.part(text('testid', value))
  }
  getByAltText(value: Pattern): Locator {
    return this.part(text('alt', value))
  }
  getByTitle(value: Pattern): Locator {
    return this.part(text('title', value))
  }
  frameLocator(query: string): FrameLocator {
    return this.locator(query).contentFrame()
  }
  contentFrame(): FrameLocator {
    return new FrameLocator(this.target)
  }
  first(): Locator {
    return this.part('first')
  }
  last(): Locator {
    return this.part('last')
  }
  nth(index: number): Locator {
    return this.part(`nth=${index}`)
  }
  and(_other: Locator): Locator {
    return unsupported('locator.and')
  }
  or(_other: Locator): Locator {
    return unsupported('locator.or')
  }
  filter(options: FilterOptions): Locator {
    allow('filter', options, ['hasText', 'hasNotText', 'has', 'hasNot', 'visible'])
    let next: Locator = this
    const add = (key: string, value: unknown) => {
      if (value !== undefined) next = next.part(`${key}${value}`)
    }
    const value = (pattern?: Pattern) => (pattern instanceof RegExp ? regex(pattern) : pattern)
    add('has-text=', value(options.hasText))
    add('has-not-text=', value(options.hasNotText))
    add('has=', options.has?.target)
    add('has-not=', options.hasNot?.target)
    add('visible=', options.visible)
    return next
  }

  async click(options: ClickOptions = {}): Promise<void> {
    const params = actionParams('click', this.target, options, ['button', 'clickCount', 'delay'])
    await call('click', { ...params, button: options.button, count: options.clickCount, delay: options.delay === undefined ? undefined : ms(options.delay) })
  }
  async dblclick(options: Omit<ClickOptions, 'clickCount'> = {}): Promise<void> {
    const params = actionParams('dblclick', this.target, options, ['button', 'delay'])
    await call('click', { ...params, button: options.button, count: 2, delay: options.delay === undefined ? undefined : ms(options.delay) })
  }
  async tap(options: ActionOptions = {}): Promise<void> {
    await call('tap', actionParams('tap', this.target, options, []))
  }
  async dispatchEvent(type: string, eventInit?: Record<string, unknown>, options: Timeout = {}): Promise<void> {
    allow('dispatchEvent', options, ['timeout'])
    await call('dispatch', { target: this.target, type, init: eventInit === undefined ? undefined : JSON.stringify(eventInit), timeout: ms(options.timeout) })
  }
  async hover(options: Timeout = {}): Promise<void> {
    allow('hover', options, ['timeout'])
    await call('hover', { target: this.target, timeout: ms(options.timeout) })
  }
  async fill(value: string, options: Timeout = {}): Promise<void> {
    allow('fill', options, ['timeout'])
    await call('fill', { target: this.target, value, timeout: ms(options.timeout) })
  }
  clear(options: Timeout = {}): Promise<void> {
    return this.fill('', options)
  }
  async pressSequentially(value: string, options: Timeout & { delay?: number } = {}): Promise<void> {
    allow('pressSequentially', options, ['timeout', 'delay'])
    await call('type', { target: this.target, text: value, delay: options.delay === undefined ? undefined : ms(options.delay), timeout: ms(options.timeout) })
  }
  type(value: string, options: Timeout & { delay?: number } = {}): Promise<void> {
    return this.pressSequentially(value, options)
  }
  async press(keys: string, options: Timeout = {}): Promise<void> {
    allow('press', options, ['timeout'])
    await this.focus(options)
    await call('press', { keys })
  }
  async check(options: Timeout = {}): Promise<void> {
    allow('check', options, ['timeout'])
    await call('check', { target: this.target, on: true, timeout: ms(options.timeout) })
  }
  async uncheck(options: Timeout = {}): Promise<void> {
    allow('uncheck', options, ['timeout'])
    await call('check', { target: this.target, on: false, timeout: ms(options.timeout) })
  }
  setChecked(checked: boolean, options: Timeout = {}): Promise<void> {
    return checked ? this.check(options) : this.uncheck(options)
  }
  async selectOption(values: SelectOption | SelectOption[] | null, options: Timeout & { force?: boolean; noWaitAfter?: boolean } = {}): Promise<string[]> {
    allow('selectOption', options, ['timeout', 'force', 'noWaitAfter'])
    const wanted = [values ?? []].flat().map((one) => {
      if (typeof one === 'string') return { valueOrLabel: one }
      allow('selectOption value', one, ['value', 'label', 'index'])
      return one
    })
    const reply = await call<{ selected: string[] }>('select', { target: this.target, options: wanted, timeout: ms(options.timeout) })
    return reply.selected
  }
  async setInputFiles(files: FileInput | FileInput[], options: Timeout = {}): Promise<void> {
    allow('setInputFiles', options, ['timeout'])
    await call('upload', { target: this.target, ...filePayloads(files), timeout: ms(options.timeout) })
  }
  async dragTo(to: Locator, options: Timeout = {}): Promise<void> {
    allow('dragTo', options, ['timeout'])
    await call('drag', { from: this.target, to: to.target, timeout: ms(options.timeout) })
  }
  async focus(options: Timeout = {}): Promise<void> {
    allow('focus', options, ['timeout'])
    await call('focus', { target: this.target, timeout: ms(options.timeout) })
  }
  async blur(options: Timeout = {}): Promise<void> {
    allow('blur', options, ['timeout'])
    await call('blur', { target: this.target, timeout: ms(options.timeout) })
  }
  async ariaSnapshot(options: Timeout = {}): Promise<string> {
    allow('ariaSnapshot', options, ['timeout'])
    return call<string>('aria', { target: this.target })
  }
  async scrollIntoViewIfNeeded(options: Timeout = {}): Promise<void> {
    await this.evaluate((element: HTMLElement) => element.scrollIntoView({ block: 'center' }), undefined, options)
  }
  async waitFor(options: Timeout & { state?: 'attached' | 'detached' | 'visible' | 'hidden' } = {}): Promise<void> {
    allow('waitFor', options, ['timeout', 'state'])
    const state = options.state ?? 'visible'
    const kind = { visible: ['visible', ''], hidden: ['hidden', ''], attached: ['count', '>=1'], detached: ['count', '=0'] }[state]
    if (!kind) unsupported(`waitFor state ${state}`)
    await call('expect', { target: this.target, kind: kind[0], arg: kind[1], timeout: ms(options.timeout) })
  }
  async screenshot(options: { path?: string } = {}): Promise<void> {
    allow('screenshot', options, ['path'])
    if (!options.path) unsupported('locator.screenshot without a path')
    await call('shot', { target: this.target, file: options.path })
  }

  async evaluate<R, A = undefined>(run: (element: any, arg: A) => R, arg?: A, options: Timeout = {}): Promise<Awaited<R>> {
    return call<Awaited<R>>('eval', { target: this.target, expression: `(element) => (${run})(element, ${JSON.stringify(arg) ?? 'undefined'})`, timeout: ms(options.timeout) })
  }
  async count(): Promise<number> {
    const held = await call('expect', { target: this.target, kind: 'count', arg: '>=0', timeout: '0ms' })
    return Number.parseInt(String(held.actual), 10)
  }
  async all(): Promise<Locator[]> {
    const total = await this.count()
    return Array.from({ length: total }, (_, index) => this.nth(index))
  }
  textContent(options?: Timeout): Promise<string | null> {
    return this.evaluate((element: Element) => element.textContent, undefined, options)
  }
  innerText(options?: Timeout): Promise<string> {
    return this.evaluate((element: HTMLElement) => element.innerText, undefined, options)
  }
  innerHTML(options?: Timeout): Promise<string> {
    return this.evaluate((element: Element) => element.innerHTML, undefined, options)
  }
  inputValue(options?: Timeout): Promise<string> {
    return this.evaluate((element: HTMLInputElement) => element.value, undefined, options)
  }
  getAttribute(name: string, options?: Timeout): Promise<string | null> {
    return this.evaluate((element: Element, attribute: string) => element.getAttribute(attribute), name, options)
  }
  boundingBox(options?: Timeout): Promise<{ x: number; y: number; width: number; height: number }> {
    return this.evaluate((element: Element) => {
      const { x, y, width, height } = element.getBoundingClientRect()
      return { x, y, width, height }
    }, undefined, options)
  }
  async allTextContents(): Promise<string[]> {
    return Promise.all((await this.all()).map(async (one) => (await one.textContent()) ?? ''))
  }
  private async holds(kind: string): Promise<boolean> {
    return call('expect', { target: this.target, kind, timeout: '0ms' }).then(
      () => true,
      () => false,
    )
  }
  isVisible(): Promise<boolean> {
    return this.holds('visible')
  }
  isHidden(): Promise<boolean> {
    return this.holds('hidden')
  }
  isEnabled(): Promise<boolean> {
    return this.holds('enabled')
  }
  isDisabled(): Promise<boolean> {
    return this.holds('disabled')
  }
  isChecked(): Promise<boolean> {
    return this.holds('checked')
  }
  isEditable(): Promise<boolean> {
    return this.holds('editable')
  }
}

export function base64(bytes: Uint8Array): string {
  return btoa(Array.from(bytes, (byte) => String.fromCharCode(byte)).join(''))
}

export function filePayloads(files: FileInput | FileInput[]): { files: string[]; payloads: { name: string; mimeType: string; buffer: string }[] } {
  const list = [files].flat()
  return {
    files: list.filter((file): file is string => typeof file === 'string'),
    payloads: list.filter((file) => typeof file !== 'string').map((file) => ({ name: file.name, mimeType: file.mimeType, buffer: base64(file.buffer) })),
  }
}

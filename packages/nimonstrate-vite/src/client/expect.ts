import { DesktopLocator } from './desktop'
import { Locator, type Pattern, type Timeout, regex } from './locator'
import { Page, Response } from './page'
import { call, config, ms, unsupported } from './rpc'

export const softFailures: Error[] = []

type Options = Timeout & Record<string, unknown>
type Spec = { kind: string; arg?: string; flip?: boolean; options?: Options }

const value = (pattern: Pattern): string => (pattern instanceof RegExp ? regex(pattern) : pattern)
const texts = (wanted: Pattern | Pattern[]): string => (Array.isArray(wanted) ? JSON.stringify(wanted.map(value)) : value(wanted))

const forwarded = ['timeout', 'ignoreCase', 'useInnerText', 'threshold', 'maxDiffPixels', 'maxDiffPixelRatio', 'animations', 'mask']

function screenshotOptions(options: Options = {}): Record<string, unknown> {
  for (const key of Object.keys(options)) if (!forwarded.includes(key)) unsupported(`toHaveScreenshot option ${key}`)
  const mask = options.mask as Locator[] | undefined
  return { threshold: options.threshold, maxDiffPixels: options.maxDiffPixels, maxDiffPixelRatio: options.maxDiffPixelRatio, animations: options.animations, mask: mask?.map((one) => one.target) }
}

function locatorSpec(name: string, args: any[]): Spec {
  const [first, second] = args
  switch (name) {
    case 'toBeVisible':
      return { kind: first?.visible === false ? 'hidden' : 'visible', options: first }
    case 'toBeHidden':
      return { kind: 'hidden', options: first }
    case 'toBeEnabled':
      return { kind: first?.enabled === false ? 'disabled' : 'enabled', options: first }
    case 'toBeDisabled':
      return { kind: 'disabled', options: first }
    case 'toBeEditable':
      return first?.editable === false ? unsupported('toBeEditable with editable false') : { kind: 'editable', options: first }
    case 'toBeChecked':
      if (first?.indeterminate) return first.checked === undefined ? { kind: 'checked', arg: 'indeterminate', options: first } : unsupported('toBeChecked with indeterminate and checked')
      return { kind: first?.checked === false ? 'unchecked' : 'checked', options: first }
    case 'toBeEmpty':
      return { kind: 'empty', options: first }
    case 'toBeInViewport':
      return { kind: 'in-viewport', arg: first?.ratio === undefined ? undefined : String(first.ratio), options: first }
    case 'toHaveRole':
      return { kind: 'role', arg: first, options: second }
    case 'toHaveAccessibleName':
      return { kind: 'accessible-name', arg: value(first), options: second }
    case 'toHaveAccessibleDescription':
      return { kind: 'accessible-description', arg: value(first), options: second }
    case 'toHaveJSProperty':
      return { kind: 'js-property', arg: `${first}=${JSON.stringify(second)}`, options: args[2] }
    case 'toHaveValues':
      return { kind: 'values', arg: texts(first), options: second }
    case 'toContainClass':
      return typeof first === 'string' ? { kind: 'contain-class', arg: first, options: second } : unsupported('toContainClass with an array')
    case 'toMatchAriaSnapshot':
      return typeof first === 'string' ? { kind: 'aria', arg: first, options: second } : unsupported('toMatchAriaSnapshot without the snapshot text')
    case 'toBeFocused':
      return { kind: 'focused', options: first }
    case 'toBeAttached':
      return { kind: 'count', arg: first?.attached === false ? '=0' : '>=1', options: first }
    case 'toHaveText':
      return { kind: 'text', arg: texts(first), options: second }
    case 'toContainText':
      return { kind: 'contain-text', arg: texts(first), options: second }
    case 'toHaveValue':
      return { kind: 'value', arg: value(first), options: second }
    case 'toHaveId':
      return { kind: 'id', arg: value(first), options: second }
    case 'toHaveClass':
      return first instanceof RegExp ? { kind: 'class', arg: regex(first), options: second } : { kind: 'attr', arg: `class=${first}`, options: second }
    case 'toHaveAttribute': {
      const wanted = typeof second === 'string' || second instanceof RegExp
      return { kind: 'attr', arg: wanted ? `${first}=${value(second)}` : first, options: wanted ? args[2] : second }
    }
    case 'toHaveCSS':
      return { kind: 'css', arg: `${first}=${value(second)}`, options: args[2] }
    case 'toHaveCount':
      return { kind: 'count', arg: `=${first}`, options: second }
    case 'toHaveScreenshot':
      return typeof first === 'string' ? { kind: 'screenshot', arg: first.replace(/\.png$/, ''), options: second } : unsupported('toHaveScreenshot without a name')
    case 'toHaveTitle':
    case 'toHaveURL':
      return unsupported(`expect(locator).${name}`)
  }
  return unsupported(`expect(locator).${name}`)
}

function desktopSpec(name: string, args: any[]): { params: Record<string, unknown>; flip?: boolean; options?: Options } {
  const [first, second] = args
  switch (name) {
    case 'toBeVisible':
      return { params: { visible: true }, options: first }
    case 'toBeHidden':
      return { params: { visible: true }, flip: true, options: first }
    case 'toBeEnabled':
      return { params: { enabled: true }, options: first }
    case 'toBeDisabled':
      return { params: { enabled: true }, flip: true, options: first }
    case 'toBeAttached':
      return { params: {}, options: first }
    case 'toHaveText':
      return { params: { text: value(first), exact: true }, options: second }
    case 'toContainText':
      return { params: { text: value(first) }, options: second }
  }
  return unsupported(`expect(desktop locator).${name}`)
}

function pageCheck(page: Page, name: string, args: any[], not: boolean): Promise<unknown> {
  const [first, options] = args
  const sent = { target: 'page', not, ignoreCase: options?.ignoreCase, timeout: ms(options?.timeout ?? config.expect) }
  if (name === 'toHaveURL' && typeof first !== 'function') return call('expect', { ...sent, kind: 'url', arg: first instanceof RegExp ? regex(first) : page.resolve(first) })
  if (name === 'toHaveTitle') return call('expect', { ...sent, kind: 'title', arg: value(first) })
  if (name === 'toMatchAriaSnapshot' && typeof first === 'string') return call('expect', { ...sent, kind: 'aria', arg: first })
  if (name === 'toHaveScreenshot' && typeof first === 'string') return call('expect', { ...sent, ...screenshotOptions(options), ignoreCase: undefined, kind: 'screenshot', arg: first.replace(/\.png$/, '') })
  return unsupported(`expect(page).${name}`)
}

function fmt(item: unknown): string {
  if (item instanceof Asymmetric) return item.toString()
  return typeof item === 'string' ? JSON.stringify(item) : item instanceof RegExp ? String(item) : (JSON.stringify(item) ?? String(item))
}

class Asymmetric {
  constructor(
    private name: string,
    private test: (other: any) => boolean,
    private shown: unknown,
  ) {}
  asymmetricMatch(other: any): boolean {
    return this.test(other)
  }
  toString(): string {
    return `${this.name}(${this.shown === undefined ? '' : fmt(this.shown)})`
  }
}

export function equal(a: any, b: any, strict = false): boolean {
  if (b instanceof Asymmetric) return b.asymmetricMatch(a)
  if (a instanceof Asymmetric) return a.asymmetricMatch(b)
  if (Object.is(a, b)) return true
  if (a instanceof Date && b instanceof Date) return a.getTime() === b.getTime()
  if (a instanceof RegExp && b instanceof RegExp) return String(a) === String(b)
  if (typeof a !== 'object' || typeof b !== 'object' || a === null || b === null) return false
  if (Array.isArray(a) !== Array.isArray(b)) return false
  const left = Object.keys(a).filter((key) => strict || a[key] !== undefined)
  const right = Object.keys(b).filter((key) => strict || b[key] !== undefined)
  return left.length === right.length && left.every((key) => equal(a[key], b[key], strict))
}

function subset(received: any, wanted: any): boolean {
  if (typeof wanted !== 'object' || wanted === null || wanted instanceof Asymmetric) return equal(received, wanted)
  if (typeof received !== 'object' || received === null) return false
  return Object.keys(wanted).every((key) => subset(received[key], wanted[key]))
}

const at = (target: any, path: string | string[]): { found: boolean; value?: any } => {
  let current = target
  for (const key of Array.isArray(path) ? path : path.split('.')) {
    if (current === null || current === undefined || !(key in Object(current))) return { found: false }
    current = current[key]
  }
  return { found: true, value: current }
}

const generic: Record<string, (received: any, ...args: any[]) => boolean> = {
  toBe: (received, wanted) => Object.is(received, wanted),
  toEqual: (received, wanted) => equal(received, wanted),
  toStrictEqual: (received, wanted) => equal(received, wanted, true),
  toBeTruthy: (received) => !!received,
  toBeFalsy: (received) => !received,
  toBeNull: (received) => received === null,
  toBeUndefined: (received) => received === undefined,
  toBeDefined: (received) => received !== undefined,
  toBeNaN: (received) => Number.isNaN(received),
  toBeGreaterThan: (received, wanted) => received > wanted,
  toBeGreaterThanOrEqual: (received, wanted) => received >= wanted,
  toBeLessThan: (received, wanted) => received < wanted,
  toBeLessThanOrEqual: (received, wanted) => received <= wanted,
  toBeCloseTo: (received, wanted, digits = 2) => Math.abs(received - wanted) < 10 ** -digits / 2,
  toBeInstanceOf: (received, wanted) => received instanceof wanted,
  toContain: (received, wanted) => (typeof received === 'string' ? received.includes(wanted) : Array.from(received).includes(wanted)),
  toContainEqual: (received, wanted) => Array.from(received).some((one) => equal(one, wanted)),
  toHaveLength: (received, wanted) => received?.length === wanted,
  toMatch: (received, wanted) => (wanted instanceof RegExp ? wanted.test(received) : String(received).includes(wanted)),
  toMatchObject: (received, wanted) => subset(received, wanted),
  toHaveProperty: (received, path, wanted?) => {
    const found = at(received, path)
    return found.found && (wanted === undefined || equal(found.value, wanted))
  },
  toThrow: (received, wanted?) => thrown(received, wanted),
  toThrowError: (received, wanted?) => thrown(received, wanted),
}

function thrown(run: unknown, wanted?: unknown): boolean {
  let error: any = run
  if (typeof run === 'function') {
    try {
      run()
      return false
    } catch (caught) {
      error = caught
    }
  }
  if (wanted === undefined) return true
  const message = String(error?.message ?? error)
  if (typeof wanted === 'string') return message.includes(wanted)
  if (wanted instanceof RegExp) return wanted.test(message)
  if (typeof wanted === 'function') return error instanceof wanted
  if (wanted instanceof Asymmetric) return wanted.asymmetricMatch(error)
  return message === String((wanted as Error).message)
}

function checkValue(subject: unknown, name: string, args: any[], not: boolean): void {
  if (subject instanceof Response && name === 'toBeOK') {
    if (subject.ok() === not) throw new Error(`expected response ${not ? 'not ' : ''}to be OK, status ${subject.status()} ${subject.url()}`)
    return
  }
  const matcher = generic[name]
  if (!matcher) unsupported(`expect(value).${name}`)
  if (matcher(subject, ...args) === not) throw new Error(`expected ${fmt(subject)} ${not ? 'not ' : ''}${name} ${args.map(fmt).join(', ')}`)
}

const browserSide = (subject: unknown): boolean => subject instanceof Locator || subject instanceof DesktopLocator || subject instanceof Page

async function check(subject: unknown, name: string, args: any[], not: boolean): Promise<void> {
  if (subject instanceof Locator) {
    const spec = locatorSpec(name, args)
    const options = spec.options ?? {}
    const extra = spec.kind === 'screenshot' ? screenshotOptions(options) : { ignoreCase: options.ignoreCase, useInnerText: options.useInnerText }
    await call('expect', { target: subject.target, kind: spec.kind, arg: spec.arg, not, ...extra, timeout: ms(options.timeout ?? config.expect) })
    return
  }
  if (subject instanceof DesktopLocator) {
    const spec = desktopSpec(name, args)
    await subject.check(not !== !!spec.flip, spec.options?.timeout, spec.params)
    return
  }
  if (subject instanceof Page) {
    await pageCheck(subject, name, args, not)
    return
  }
  checkValue(subject, name, args, not)
}

const sleep = (wait: number) => new Promise((done) => setTimeout(done, wait))

async function retry(run: () => Promise<void>, options: Options & { intervals?: number[] } = {}): Promise<void> {
  const deadline = Date.now() + (options.timeout ?? config.expect)
  const intervals = options.intervals ?? [100, 250, 500, 1000]
  for (let attempt = 0; ; attempt++) {
    try {
      return await run()
    } catch (error) {
      if (Date.now() > deadline) throw error
      await sleep(intervals[Math.min(attempt, intervals.length - 1)])
    }
  }
}

interface Mode {
  not: boolean
  soft: boolean
  message?: string
  poll?: Options & { intervals?: number[] }
  promise?: 'resolves' | 'rejects'
}

async function settled(subject: unknown, promise: 'resolves' | 'rejects'): Promise<unknown> {
  try {
    const result = await (typeof subject === 'function' ? (subject as () => unknown)() : subject)
    if (promise === 'rejects') throw Object.assign(new Error(`expected a rejection, the promise resolved to ${fmt(result)}`), { settled: true })
    return result
  } catch (error) {
    if (promise === 'resolves' || (error as { settled?: boolean }).settled) throw error
    return error
  }
}

function matchers(subject: unknown, mode: Mode): any {
  return new Proxy(
    {},
    {
      get: (_, name: string) => {
        if (name === 'not') return matchers(subject, { ...mode, not: !mode.not })
        if (name === 'resolves' || name === 'rejects') return matchers(subject, { ...mode, promise: name })
        const fail = (error: unknown) => {
          const failure = new Error(`${mode.message ? `${mode.message}\n` : ''}${(error as Error).message}`)
          if (!mode.soft) throw failure
          softFailures.push(failure)
        }
        if (name !== 'toPass' && !mode.poll && !mode.promise && !browserSide(subject)) {
          return (...args: any[]) => {
            try {
              checkValue(subject, name, args, mode.not)
            } catch (error) {
              fail(error)
            }
          }
        }
        return async (...args: any[]) => {
          try {
            if (name === 'toPass') await retry(async () => void (await (subject as () => Promise<unknown>)()), args[0])
            else if (mode.poll) await retry(async () => check(await (subject as () => unknown)(), name, args, mode.not), mode.poll)
            else if (mode.promise) await check(await settled(subject, mode.promise), name, args, mode.not)
            else await check(subject, name, args, mode.not)
          } catch (error) {
            fail(error)
          }
        }
      },
    },
  )
}

const typeOf = (wanted: any) => (other: any) =>
  wanted === String ? typeof other === 'string' || other instanceof String : wanted === Number ? typeof other === 'number' || other instanceof Number : wanted === Boolean ? typeof other === 'boolean' || other instanceof Boolean : wanted === Function ? typeof other === 'function' : wanted === Object ? typeof other === 'object' && other !== null : other instanceof wanted

export interface Expect {
  (subject: unknown, message?: string): any
  soft: (subject: unknown, message?: string) => any
  poll: (probe: () => unknown, options?: Options & { intervals?: number[]; message?: string }) => any
  any: (wanted: unknown) => Asymmetric
  anything: () => Asymmetric
  arrayContaining: (wanted: unknown[]) => Asymmetric
  objectContaining: (wanted: Record<string, unknown>) => Asymmetric
  stringContaining: (wanted: string) => Asymmetric
  stringMatching: (wanted: string | RegExp) => Asymmetric
  closeTo: (wanted: number, digits?: number) => Asymmetric
}

export const expect: Expect = Object.assign((subject: unknown, message?: string) => matchers(subject, { not: false, soft: false, message }), {
  soft: (subject: unknown, message?: string) => matchers(subject, { not: false, soft: true, message }),
  poll: (probe: () => unknown, options: Options & { intervals?: number[]; message?: string } = {}) => matchers(probe, { not: false, soft: false, message: options.message, poll: options }),
  any: (wanted: unknown) => new Asymmetric('any', typeOf(wanted), (wanted as { name?: string })?.name),
  anything: () => new Asymmetric('anything', (other) => other !== null && other !== undefined, undefined),
  arrayContaining: (wanted: unknown[]) => new Asymmetric('arrayContaining', (other) => Array.isArray(other) && wanted.every((one) => other.some((item) => equal(item, one))), wanted),
  objectContaining: (wanted: Record<string, unknown>) => new Asymmetric('objectContaining', (other) => subset(other, wanted), wanted),
  stringContaining: (wanted: string) => new Asymmetric('stringContaining', (other) => typeof other === 'string' && other.includes(wanted), wanted),
  stringMatching: (wanted: string | RegExp) => new Asymmetric('stringMatching', (other) => typeof other === 'string' && new RegExp(wanted).test(other), wanted),
  closeTo: (wanted: number, digits = 2) => new Asymmetric('closeTo', (other) => typeof other === 'number' && Math.abs(other - wanted) < 10 ** -digits / 2, wanted),
})

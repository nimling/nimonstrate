import { DesktopLocator } from './desktop'
import { Locator, type Pattern, type Timeout, regex } from './locator'
import { APIResponse, Page, Response, exactURL } from './page'
import { call, config, ms, unsupported } from './rpc'

export const softFailures: Error[] = []

type Options = Timeout & Record<string, unknown>
type Spec = { kind: string; arg?: string; flip?: boolean; options?: Options }

const value = (pattern: Pattern): string => (pattern instanceof RegExp ? regex(pattern) : pattern)
const escaped = (text: string): string => text.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&')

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
      return { kind: first?.checked === false ? 'unchecked' : 'checked', options: first }
    case 'toBeFocused':
      return { kind: 'focused', options: first }
    case 'toBeAttached':
      return { kind: 'count', arg: first?.attached === false ? '=0' : '>=1', options: first }
    case 'toHaveText':
      return typeof first === 'string' ? { kind: 'exact', arg: first, options: second } : first instanceof RegExp ? { kind: 'text', arg: regex(first), options: second } : unsupported('toHaveText with an array')
    case 'toContainText':
      return typeof first === 'string' || first instanceof RegExp ? { kind: 'text', arg: value(first), options: second } : unsupported('toContainText with an array')
    case 'toHaveValue':
      return { kind: 'value', arg: value(first), options: second }
    case 'toHaveId':
      return { kind: 'attr', arg: `id=${value(first)}`, options: second }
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
  if (name === 'toHaveURL' && typeof first !== 'function') {
    return call('expect', { target: 'page', kind: 'url', arg: first instanceof RegExp ? regex(first) : exactURL(page.resolve(first)), not, timeout: ms(options?.timeout ?? config.expect) })
  }
  if (name === 'toHaveTitle') {
    return call('expect', { target: 'page', kind: 'title', arg: first instanceof RegExp ? regex(first) : `/^${escaped(first)}$/`, not, timeout: ms(options?.timeout ?? config.expect) })
  }
  return unsupported(`expect(page).${name}`)
}

function fmt(item: unknown): string {
  return typeof item === 'string' ? JSON.stringify(item) : item instanceof RegExp ? String(item) : (JSON.stringify(item) ?? String(item))
}

export function equal(a: any, b: any, strict = false): boolean {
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
  if (typeof wanted !== 'object' || wanted === null) return equal(received, wanted)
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
}

async function check(subject: unknown, name: string, args: any[], not: boolean): Promise<void> {
  if (subject instanceof Locator) {
    const spec = locatorSpec(name, args)
    await call('expect', { target: subject.target, kind: spec.kind, arg: spec.arg, not, timeout: ms(spec.options?.timeout ?? config.expect) })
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
  if (subject instanceof Response && name === 'toBeOK') {
    if (subject.ok() === not) throw new Error(`expected response ${not ? 'not ' : ''}to be OK, status ${subject.status()} ${subject.url()}`)
    return
  }
  const matcher = generic[name]
  if (!matcher) unsupported(`expect(value).${name}`)
  if (matcher(subject, ...args) === not) throw new Error(`expected ${fmt(subject)} ${not ? 'not ' : ''}${name} ${args.map(fmt).join(', ')}`)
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

function matchers(subject: unknown, mode: { not: boolean; soft: boolean; message?: string; poll?: Options & { intervals?: number[] } }): any {
  return new Proxy(
    {},
    {
      get: (_, name: string) => {
        if (name === 'not') return matchers(subject, { ...mode, not: !mode.not })
        return async (...args: any[]) => {
          try {
            if (name === 'toPass') await retry(async () => void (await (subject as () => Promise<unknown>)()), args[0])
            else if (mode.poll) await retry(async () => check(await (subject as () => unknown)(), name, args, mode.not), mode.poll)
            else await check(subject, name, args, mode.not)
          } catch (error) {
            const failure = new Error(`${mode.message ? `${mode.message}\n` : ''}${(error as Error).message}`)
            if (!mode.soft) throw failure
            softFailures.push(failure)
          }
        }
      },
    },
  )
}

export interface Expect {
  (subject: unknown, message?: string): any
  soft: (subject: unknown, message?: string) => any
  poll: (probe: () => unknown, options?: Options & { intervals?: number[]; message?: string }) => any
}

export const expect: Expect = Object.assign((subject: unknown, message?: string) => matchers(subject, { not: false, soft: false, message }), {
  soft: (subject: unknown, message?: string) => matchers(subject, { not: false, soft: true, message }),
  poll: (probe: () => unknown, options: Options & { intervals?: number[]; message?: string } = {}) => matchers(probe, { not: false, soft: false, message: options.message, poll: options }),
})

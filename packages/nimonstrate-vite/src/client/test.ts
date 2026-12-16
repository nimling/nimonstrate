import { Desktop } from './desktop'
import { expect, softFailures } from './expect'
import { APIRequestContext, BrowserContext, Page } from './page'
import { call, config, connect, send, unsupported } from './rpc'

type Fn = (fixtures: any, info: TestInfo) => unknown
type Mode = 'default' | 'serial' | 'parallel'

interface Def {
  fn?: Function
  value?: unknown
  scope: 'test' | 'worker'
  auto?: boolean
  option?: boolean
  deps?: string[]
}

type Table = Record<string, Def>

interface Hook {
  kind: 'beforeAll' | 'beforeEach' | 'afterEach' | 'afterAll'
  fn: Fn
  table: Table
}

interface Suite {
  title: string
  parent?: Suite
  hooks: Hook[]
  use: Record<string, unknown>
  mode: Mode
  skip: boolean
  timeout?: number
}

interface Case {
  title: string
  fn: Fn
  suite: Suite
  table: Table
  skip: boolean
  fail: boolean
  slow: boolean
  only: boolean
  index: number
}

export interface TestInfo {
  title: string
  titlePath: string[]
  project: { name: string }
  workerIndex: number
  parallelIndex: number
  retry: number
  timeout: number
  annotations: { type: string; description?: string }[]
  skip(condition?: boolean, reason?: string): void
  fixme(condition?: boolean, reason?: string): void
  fail(condition?: boolean, reason?: string): void
  slow(condition?: boolean, reason?: string): void
  setTimeout(timeout: number): void
}

class Skipped extends Error {}

const options = ['baseURL', 'viewport']
const root: Suite = { title: '', hooks: [], use: {}, mode: 'default', skip: false }
const cases: Case[] = []
let scope = root
let focus = false
let active: { info: TestInfo; state: { skip: boolean; fail: boolean; slow: boolean; timeout: number } } | undefined

const builtins: Table = {
  baseURL: { scope: 'test', option: true, value: undefined },
  request: { scope: 'test', deps: ['baseURL'], fn: async ({ baseURL }: any, use: Function) => use(new APIRequestContext(() => baseURL ?? config.base)) },
  page: {
    scope: 'test',
    deps: ['baseURL'],
    fn: async ({ baseURL }: any, use: Function) => {
      const page = new Page(() => baseURL ?? config.base)
      await use(page)
      await page.dispose()
    },
  },
  context: { scope: 'test', deps: ['request', 'page'], fn: async ({ request, page }: any, use: Function) => use(new BrowserContext(request, page)) },
  desktop: { scope: 'test', deps: [], fn: async (_: unknown, use: Function) => use(new Desktop()) },
}

export function fixtureNames(fn: Function): string[] {
  const found = /^(?:async\s*)?(?:function\b[^(]*)?\(\s*\{([^}]*)\}/.exec(Function.prototype.toString.call(fn))
  if (!found) return []
  return found[1]
    .split(',')
    .map((part) => part.trim().replace(/^\.\.\./, '').split(/[:=]/)[0].trim())
    .filter(Boolean)
}

function define(entry: unknown): Def {
  const [first, extra] = Array.isArray(entry) ? entry : [entry, {}]
  const base: Def = { scope: extra.scope ?? 'test', auto: extra.auto, option: extra.option }
  return typeof first === 'function' ? { ...base, fn: first } : { ...base, value: first }
}

interface Scope {
  values: Map<string, Promise<unknown>>
  teardowns: (() => Promise<unknown>)[]
}

interface Context {
  table: Table
  use: Record<string, unknown>
  info: TestInfo
  scopes: Record<'test' | 'worker', Scope>
  hook?: string
}

const fresh = (): Scope => ({ values: new Map(), teardowns: [] })
const perTest = ['context', 'page']
const workerScope = fresh()
const started = new Map<Suite, Record<string, unknown>>()
let lastInfo: TestInfo | undefined

async function resolve(name: string, ctx: Context): Promise<unknown> {
  const def = ctx.table[name]
  if (!def) throw new Error(`Unknown fixture "${name}"`)
  if (ctx.hook && perTest.includes(name)) throw new Error(`"context" and "page" fixtures are not supported in "${ctx.hook}" since they are created on a per-test basis.`)
  if (name in ctx.use && (def.option || !def.fn)) return ctx.use[name]
  const home = ctx.scopes[def.scope]
  if (!home.values.has(name)) home.values.set(name, create(def, home, ctx))
  return home.values.get(name)
}

async function create(def: Def, home: Scope, ctx: Context): Promise<unknown> {
  if (!def.fn) return def.value
  const args: Record<string, unknown> = {}
  for (const dep of def.deps ?? fixtureNames(def.fn)) args[dep] = await resolve(dep, ctx)
  let release!: () => void
  const released = new Promise<void>((done) => (release = done))
  let finished!: Promise<unknown>
  const value = await new Promise<unknown>((ready, fail) => {
    finished = Promise.resolve(
      def.fn!(
        args,
        async (made: unknown) => {
          ready(made)
          await released
        },
        ctx.info,
      ),
    ).then(() => ready(undefined), fail)
  })
  home.teardowns.push(async () => {
    release()
    await finished
  })
  return value
}

async function invoke(fn: Fn, table: Table, ctx: Context): Promise<unknown> {
  const args: Record<string, unknown> = {}
  for (const name of fixtureNames(fn)) args[name] = await resolve(name, { ...ctx, table })
  return fn(args, ctx.info)
}

const chain = (leaf: Suite): Suite[] => (leaf.parent ? [...chain(leaf.parent), leaf] : [leaf])

function declare(table: Table, title: string, args: unknown[], flags: Partial<Case>): void {
  const fn = args[args.length - 1] as Fn
  if (typeof fn !== 'function') unsupported(`test ${title} without a function`)
  cases.push({ title, fn, suite: scope, table, skip: false, fail: false, slow: false, only: focus, index: cases.length, ...flags })
}

function titlePath(entry: Case): string[] {
  return [...chain(entry.suite).map((one) => one.title).filter(Boolean), entry.title]
}

function modify(kind: 'skip' | 'fixme' | 'fail' | 'slow', table: Table, args: unknown[]): void {
  const flag = kind === 'fail' ? 'fail' : kind === 'slow' ? 'slow' : 'skip'
  if (typeof args[0] === 'string' && typeof args[1] === 'function') {
    declare(table, args[0], args, { [flag]: true })
    return
  }
  if (typeof args[0] === 'function') unsupported(`test.${kind} with a function`)
  if (args.length > 0 && args[0] !== true) return
  if (!active) {
    if (flag === 'skip') scope.skip = true
    else unsupported(`test.${kind} outside a test`)
    return
  }
  active.state[flag] = true
  if (flag === 'skip') throw new Skipped(typeof args[1] === 'string' ? args[1] : kind)
}

function group(title: unknown, args: unknown[], flags: Partial<Suite>, only = false): void {
  const body = args[args.length - 1] as () => void
  const parent = scope
  const kept = focus
  focus = focus || only
  const suite: Suite = { title: typeof title === 'string' ? title : '', parent, hooks: [], use: {}, mode: parent.mode, skip: parent.skip, ...flags }
  scope = suite
  try {
    body()
  } finally {
    scope = parent
    focus = kept
  }
}

function step(title: string, run: () => unknown): Promise<unknown> {
  const started = Date.now()
  const report = (error?: unknown) => send('runner', 'step', { title, ms: Date.now() - started, error: error === undefined ? undefined : String((error as Error).message ?? error) })
  return Promise.resolve().then(run).then(
    async (value) => {
      await report()
      return value
    },
    async (error) => {
      await report(error)
      throw error
    },
  )
}

export function makeTest(table: Table) {
  const test: any = (title: string, ...args: unknown[]) => declare(table, title, args, {})
  test.only = (title: string, ...args: unknown[]) => declare(table, title, args, { only: true })
  for (const kind of ['skip', 'fixme', 'fail', 'slow'] as const) test[kind] = (...args: unknown[]) => modify(kind, table, args)
  test.describe = (title: unknown, ...args: unknown[]) => group(title, args, {})
  test.describe.only = (title: unknown, ...args: unknown[]) => group(title, args, {}, true)
  test.describe.skip = (title: unknown, ...args: unknown[]) => group(title, args, { skip: true })
  test.describe.fixme = test.describe.skip
  test.describe.serial = (title: unknown, ...args: unknown[]) => group(title, args, { mode: 'serial' })
  test.describe.parallel = (title: unknown, ...args: unknown[]) => group(title, args, { mode: 'parallel' })
  test.describe.configure = (settings: { mode?: Mode; timeout?: number; retries?: number }) => {
    if (settings.retries !== undefined) unsupported('test.describe.configure retries')
    if (settings.mode) scope.mode = settings.mode
    if (settings.timeout !== undefined) scope.timeout = settings.timeout
  }
  for (const kind of ['beforeAll', 'beforeEach', 'afterEach', 'afterAll'] as const) {
    test[kind] = (...args: unknown[]) => scope.hooks.push({ kind, fn: args[args.length - 1] as Fn, table })
  }
  test.use = (values: Record<string, unknown>) => {
    for (const key of Object.keys(values)) if (!options.includes(key) && !table[key]?.option) unsupported(`test.use option ${key}`)
    Object.assign(scope.use, values)
  }
  test.step = step
  test.info = () => active?.info
  test.setTimeout = (timeout: number) => {
    active?.info.setTimeout(timeout)
  }
  test.expect = expect
  test.extend = (extra: Record<string, unknown>) => makeTest({ ...table, ...Object.fromEntries(Object.entries(extra).map(([name, entry]) => [name, define(entry)])) })
  return test
}

export const test = makeTest(builtins)

function plan(): Case[] {
  const only = cases.filter((entry) => entry.only)
  return only.length ? only : cases
}

export function list() {
  return {
    tests: plan().map((entry) => {
      const owner = chain(entry.suite).find((one) => one.mode === 'serial')
      const group = owner ? `serial ${chain(owner).map((one) => one.title).filter(Boolean).join(' › ')}` : entry.suite.mode === 'parallel' ? '' : 'file'
      return { title: entry.title, titlePath: titlePath(entry), skip: entry.skip || entry.suite.skip, group, serial: !!owner, index: entry.index }
    }),
  }
}

export interface Result {
  status: 'passed' | 'failed' | 'skipped'
  error?: string
  duration: number
}

const text = (error: unknown): string => (error instanceof Error ? error.message : String(error))

async function hook(item: Hook, use: Record<string, unknown>, info: TestInfo): Promise<void> {
  const scope = fresh()
  try {
    await invoke(item.fn, item.table, { table: item.table, use, info, scopes: { test: scope, worker: workerScope }, hook: item.kind })
  } finally {
    for (const done of scope.teardowns.reverse()) await done()
  }
}

export async function run(index: number): Promise<Result> {
  const entry = cases.find((one) => one.index === index)
  if (!entry) throw new Error(`no test has the index ${index}`)
  const began = Date.now()
  const suites = chain(entry.suite)
  const use = Object.assign({}, ...suites.map((one) => one.use))
  const declared = entry.skip || entry.suite.skip
  const state = { skip: declared, fail: entry.fail, slow: entry.slow, timeout: suites.map((one) => one.timeout).filter((one) => one !== undefined).pop() ?? 30000 }
  let timer: ReturnType<typeof setTimeout> | undefined
  let expire!: (error: Error) => void
  const expired = new Promise<never>((_, reject) => (expire = reject))
  const rearm = () => {
    clearTimeout(timer)
    timer = setTimeout(() => expire(new Error(`Test timeout of ${info.timeout}ms exceeded.`)), info.timeout)
  }
  const annotations: TestInfo['annotations'] = []
  const flag = (kind: 'skip' | 'fixme' | 'fail' | 'slow') => (condition?: boolean, reason?: string) => modify(kind, entry.table, condition === undefined ? [] : [condition, reason])
  const info: TestInfo = {
    title: entry.title,
    titlePath: titlePath(entry),
    project: { name: 'nimon' },
    workerIndex: config.worker,
    parallelIndex: config.worker,
    retry: 0,
    get timeout() {
      return state.timeout * (state.slow ? 3 : 1)
    },
    annotations,
    skip: flag('skip'),
    fixme: flag('fixme'),
    fail: flag('fail'),
    slow: flag('slow'),
    setTimeout: (timeout: number) => {
      state.timeout = timeout
      rearm()
    },
  }
  lastInfo = info
  const ctx: Context = { table: entry.table, use, info, scopes: { test: fresh(), worker: workerScope } }
  active = { info, state }
  softFailures.length = 0
  let failure: unknown
  let skipped = declared
  const hooks = (kind: Hook['kind']) => suites.flatMap((one) => one.hooks.filter((item) => item.kind === kind))
  const play = async () => {
    if (declared) return
    if (use.viewport) await call('resize', { viewport: `${(use.viewport as any).width}x${(use.viewport as any).height}` })
    for (const name of Object.keys(entry.table)) if (entry.table[name].auto) await resolve(name, ctx)
    for (const suite of suites) {
      if (started.has(suite)) continue
      started.set(suite, use)
      for (const item of suite.hooks.filter((one) => one.kind === 'beforeAll')) await hook(item, use, info)
    }
    for (const item of hooks('beforeEach')) await invoke(item.fn, item.table, ctx)
    await invoke(entry.fn, entry.table, ctx)
  }
  const settle = async (task: () => Promise<unknown>) => {
    try {
      await task()
    } catch (error) {
      if (error instanceof Skipped) skipped = true
      else failure ??= error
    }
  }
  rearm()
  await settle(() => Promise.race([play(), expired]))
  clearTimeout(timer)
  if (!declared) {
    for (const item of hooks('afterEach').reverse()) await settle(() => invoke(item.fn, item.table, ctx))
    for (const done of ctx.scopes.test.teardowns.reverse()) await settle(done)
  }
  active = undefined
  if (failure === undefined && softFailures.length) failure = new Error(softFailures.map((one) => one.message).join('\n'))
  const duration = Date.now() - began
  if (skipped && failure === undefined) return { status: 'skipped', duration }
  if (state.fail) return failure === undefined ? { status: 'failed', error: 'Expected to fail, but passed.', duration } : { status: 'passed', duration }
  return failure === undefined ? { status: 'passed', duration } : { status: 'failed', error: text(failure), duration }
}

export async function close(): Promise<{ error?: string }> {
  const errors: string[] = []
  const attempt = async (task: () => Promise<unknown>) => {
    try {
      await task()
    } catch (error) {
      errors.push(text(error))
    }
  }
  for (const [suite, use] of [...started].reverse()) {
    for (const item of suite.hooks.filter((one) => one.kind === 'afterAll').reverse()) await attempt(() => hook(item, use, lastInfo!))
  }
  started.clear()
  for (const done of workerScope.teardowns.reverse()) await attempt(done)
  workerScope.teardowns.length = 0
  workerScope.values.clear()
  return errors.length ? { error: errors.join('\n') } : {}
}

function milliseconds(value: string | null): number {
  const found = /^(\d+(?:\.\d+)?)(ms|s|m)?$/.exec(value ?? '')
  return found ? Number(found[1]) * { ms: 1, s: 1000, m: 60000 }[found[2] ?? 'ms']! : 5000
}

async function answer(method: string, params: { test?: number }): Promise<void> {
  if (method === 'run') await send('runner', 'done', await run(params.test ?? -1).catch((error) => ({ status: 'failed', error: text(error), duration: 0 })))
  if (method === 'close') await send('runner', 'closed', await close())
}

export async function boot(spec: string): Promise<void> {
  const query = new URL(location.href).searchParams
  Object.assign(config, { base: query.get('base') ?? '', timeout: milliseconds(query.get('timeout')), worker: Number(query.get('worker') ?? 0) })
  const file = decodeURIComponent(location.pathname.replace(/^\/@nimonstrate\/spec\//, ''))
  await connect(`ws://127.0.0.1:${query.get('channel')}/channel?token=${query.get('token')}`, WebSocket, (method, params) => void answer(method, params))
  try {
    await import(/* @vite-ignore */ spec)
    await send('runner', 'ready', { file, ...list() })
  } catch (error) {
    await send('runner', 'ready', { file, tests: [], error: text(error) })
  }
}

import { Clock } from './clock'
import { type FileInput, type FilterOptions, FrameLocator, Locator, type Pattern, type RoleOptions, type Timeout, allow, base64, filePayloads, regex } from './locator'
import { readFileSync, writeFileSync } from './node'
import { call, config, ms, state, subscribe, unsupported } from './rpc'

interface Row {
  seq?: number
  at?: string
  method: string
  url: string
  status?: number | string
  status_text?: string
  pending?: boolean
  request_body?: unknown
  response_body?: unknown
  request_headers?: Record<string, string>
  response_headers?: Record<string, string>
  failed?: string
  resourceType?: string
}

const text = (body: unknown): string => (body === undefined || body === null ? '' : typeof body === 'string' ? body : JSON.stringify(body))
const bytesOf = (value: string | Uint8Array): Uint8Array => (typeof value === 'string' ? new TextEncoder().encode(value) : value)
const fromBase64 = (value: string | undefined): Uint8Array => Uint8Array.from(atob(value ?? ''), (char) => char.charCodeAt(0))

export class Request {
  constructor(protected row: Row) {}
  url(): string {
    return this.row.url
  }
  method(): string {
    return this.row.method
  }
  resourceType(): string {
    return this.row.resourceType ?? ''
  }
  isNavigationRequest(): boolean {
    return this.row.resourceType === 'document'
  }
  headers(): Record<string, string> {
    return { ...this.row.request_headers }
  }
  async allHeaders(): Promise<Record<string, string>> {
    return this.headers()
  }
  headerValue(name: string): Promise<string | null> {
    return Promise.resolve(this.headers()[name.toLowerCase()] ?? null)
  }
  failure(): { errorText: string } | null {
    return this.row.failed ? { errorText: this.row.failed } : null
  }
  postData(): string | null {
    return this.row.request_body === undefined ? null : text(this.row.request_body)
  }
  postDataBuffer(): Uint8Array | null {
    return this.row.request_body === undefined ? null : bytesOf(text(this.row.request_body))
  }
  postDataJSON(): unknown {
    const body = this.row.request_body
    return body === undefined ? null : typeof body === 'string' ? JSON.parse(body) : body
  }
}

export class Response {
  constructor(protected row: Row, protected parsed = false) {}
  url(): string {
    return this.row.url
  }
  status(): number {
    return Number.parseInt(String(this.row.status), 10)
  }
  statusText(): string {
    return this.row.status_text ?? String(this.row.status).replace(/^\d+\s*/, '')
  }
  ok(): boolean {
    return this.status() >= 200 && this.status() < 300
  }
  headers(): Record<string, string> {
    return { ...this.row.response_headers }
  }
  async allHeaders(): Promise<Record<string, string>> {
    return this.headers()
  }
  request(): Request {
    return new Request(this.row)
  }
  async text(): Promise<string> {
    return text(this.row.response_body)
  }
  async json(): Promise<any> {
    const body = this.row.response_body
    return typeof body === 'string' && !this.parsed ? JSON.parse(body) : body
  }
}

export class APIResponse extends Response {
  constructor(row: Row) {
    super(row, true)
  }
}

export class FetchedResponse extends APIResponse {
  constructor(row: Row, private bytes: Uint8Array, readonly id: string) {
    super(row)
  }
  async body(): Promise<Uint8Array> {
    return this.bytes
  }
  async text(): Promise<string> {
    return new TextDecoder().decode(this.bytes)
  }
  async json(): Promise<any> {
    return JSON.parse(await this.text())
  }
}

interface RouteEvent {
  handler: string
  id: string
  url: string
  method: string
  headers: Record<string, string>
  postData?: string
  resourceType: string
}

interface Overrides {
  url?: string
  method?: string
  headers?: Record<string, string>
  postData?: string | Uint8Array | object
}

export interface FulfillOptions {
  status?: number
  headers?: Record<string, string>
  contentType?: string
  body?: string | Uint8Array
  json?: unknown
  response?: FetchedResponse | APIResponse
  path?: string
}

export interface FetchOptions extends Overrides, Timeout {
  maxRedirects?: number
  maxRetries?: number
}

const overridden = (options: Overrides): Record<string, unknown> => {
  const { postData } = options
  return {
    url: options.url,
    method: options.method,
    headers: options.headers,
    postData: postData === undefined ? undefined : typeof postData === 'string' ? postData : postData instanceof Uint8Array ? new TextDecoder().decode(postData) : JSON.stringify(postData),
  }
}

export class Route {
  private asked: Request
  constructor(private event: RouteEvent) {
    this.asked = new Request({ method: event.method, url: event.url, request_headers: Object.fromEntries(Object.entries(event.headers).map(([name, value]) => [name.toLowerCase(), value])), request_body: event.postData || undefined, resourceType: event.resourceType })
  }
  request(): Request {
    return this.asked
  }
  async fulfill(options: FulfillOptions = {}): Promise<void> {
    allow('route.fulfill', options, ['status', 'headers', 'contentType', 'body', 'json', 'response', 'path'])
    if (options.path !== undefined) unsupported('route.fulfill option path')
    let body = options.body
    let contentType = options.contentType
    if (options.json !== undefined) {
      body = JSON.stringify(options.json)
      contentType ??= 'application/json'
    }
    const response = options.response instanceof FetchedResponse ? options.response : undefined
    if (options.response && !response) unsupported('route.fulfill with a response that route.fetch did not return')
    await call('route.fulfill', {
      id: this.event.id,
      status: options.status,
      headers: options.headers,
      contentType,
      body: body === undefined ? undefined : base64(bytesOf(body)),
      response: response?.id,
    })
  }
  async continue(options: Overrides = {}): Promise<void> {
    allow('route.continue', options, ['url', 'method', 'headers', 'postData'])
    await call('route.continue', { id: this.event.id, overrides: overridden(options) })
  }
  async fallback(options: Overrides = {}): Promise<void> {
    allow('route.fallback', options, ['url', 'method', 'headers', 'postData'])
    await call('route.fallback', { id: this.event.id, overrides: overridden(options) })
  }
  async abort(errorCode?: string): Promise<void> {
    await call('route.abort', { id: this.event.id, errorCode })
  }
  async fetch(options: FetchOptions = {}): Promise<FetchedResponse> {
    allow('route.fetch', options, ['url', 'method', 'headers', 'postData', 'maxRedirects', 'maxRetries', 'timeout'])
    if (options.maxRetries) unsupported('route.fetch option maxRetries')
    const reply = await call('route.fetch', { id: this.event.id, overrides: overridden(options), fetch: { maxRedirects: options.maxRedirects, timeout: ms(options.timeout) } })
    const bytes = fromBase64(reply.body)
    return new FetchedResponse({ method: this.event.method, url: reply.url, status: reply.status, status_text: reply.statusText, response_headers: reply.headers, response_body: new TextDecoder().decode(bytes) }, bytes, reply.id)
  }
}

export type RouteHandler = (route: Route, request: Request) => unknown
export type RouteMatch = string | RegExp | ((url: URL) => boolean)

interface Registered {
  key: RouteMatch
  handler: RouteHandler
  accepts?: (url: URL) => boolean
}

const registered = new Map<string, Registered>()
let routeCount = 0
let routing = false

const escaped = new Set(['$', '^', '+', '.', '*', '(', ')', '|', '\\', '?', '{', '}', '[', ']'])

export function globPattern(glob: string): string {
  const tokens = ['^']
  let inGroup = false
  for (let at = 0; at < glob.length; ++at) {
    const char = glob[at]
    if (char === '\\' && at + 1 < glob.length) {
      const next = glob[++at]
      tokens.push(escaped.has(next) ? `\\${next}` : next)
      continue
    }
    if (char === '*') {
      const before = glob[at - 1]
      let stars = 1
      while (glob[at + 1] === '*') {
        stars++
        at++
      }
      if (stars > 1) {
        if (glob[at + 1] === '/') {
          tokens.push(before === '/' ? '((.+/)|)' : '(.*/)')
          ++at
        } else tokens.push('(.*)')
      } else tokens.push('([^/]*)')
      continue
    }
    if (char === '{') {
      if (inGroup) throw new Error(`Invalid glob pattern ${JSON.stringify(glob)}: nested '{' is not supported`)
      inGroup = true
      tokens.push('(')
    } else if (char === '}') {
      if (!inGroup) throw new Error(`Invalid glob pattern ${JSON.stringify(glob)}: unmatched '}'`)
      inGroup = false
      tokens.push(')')
    } else if (char === ',' && inGroup) tokens.push('|')
    else tokens.push(escaped.has(char) || char === ',' ? `\\${char}` : char)
  }
  if (inGroup) throw new Error(`Invalid glob pattern ${JSON.stringify(glob)}: unmatched '{'`)
  tokens.push('$')
  return tokens.join('')
}

function matchPattern(match: RouteMatch, base: string): string {
  if (typeof match === 'function') return '**'
  if (match instanceof RegExp) return `/${match.flags.includes('i') ? '(?i)' : ''}${match.source}/`
  let glob = match
  if (base && !match.startsWith('*') && !/^(about|data|chrome|edge|file):/.test(match)) {
    if (!/[*{}\\]/.test(match)) glob = new URL(match, base).href
    else if (match.startsWith('/')) glob = new URL(base).origin + match
  }
  return `/${globPattern(glob)}/`
}

async function answerRoute(event: RouteEvent): Promise<void> {
  const entry = registered.get(event.handler)
  const route = new Route(event)
  if (!entry) return route.fallback()
  if (entry.accepts && !entry.accepts(new URL(event.url))) return route.fallback()
  try {
    await entry.handler(route, route.request())
  } catch {
    await route.abort().catch(() => undefined)
  }
}

export async function addRoute(base: string, match: RouteMatch, handler: RouteHandler, options: { times?: number } = {}): Promise<void> {
  allow('route', options, ['times'])
  if (!routing) {
    routing = true
    subscribe('route', (event: RouteEvent) => void answerRoute(event))
  }
  const id = `route${++routeCount}`
  registered.set(id, { key: match, handler, accepts: typeof match === 'function' ? match : undefined })
  await call('network.route', { url: matchPattern(match, base), handler: id, times: options.times })
}

export async function removeRoute(base: string, match?: RouteMatch, handler?: RouteHandler): Promise<void> {
  if (match === undefined) {
    registered.clear()
    await call('network.unroute', {})
    return
  }
  for (const [id, entry] of [...registered]) {
    if (entry.key !== match || (handler && entry.handler !== handler)) continue
    registered.delete(id)
    await call('network.unroute', { url: matchPattern(match, base), handler: id })
  }
}

export interface HarOptions {
  url?: string | RegExp
  notFound?: 'abort' | 'fallback'
  update?: boolean
  updateContent?: 'embed' | 'attach'
  updateMode?: 'full' | 'minimal'
}

let recording = false

export async function routeFromHAR(base: string, har: string, options: HarOptions = {}): Promise<void> {
  allow('routeFromHAR', options, ['url', 'notFound', 'update', 'updateContent', 'updateMode'])
  const path = har.startsWith('/') ? har : `${config.root}/${har}`
  const url = options.url === undefined ? undefined : matchPattern(options.url, base)
  if (options.update) {
    await call('network.har.record', { path, content: options.updateContent, mode: options.updateMode, url })
    recording = true
    return
  }
  await call('network.route', { url: url ?? '**', har: path, not_found: options.notFound })
}

export class Dialog {
  constructor(private event: { type: string; message: string; defaultValue?: string }) {}
  type(): string {
    return this.event.type
  }
  message(): string {
    return this.event.message
  }
  defaultValue(): string {
    return this.event.defaultValue ?? ''
  }
  async accept(promptText?: string): Promise<void> {
    await call('dialog', { accept: true, text: promptText })
  }
  async dismiss(): Promise<void> {
    await call('dialog', { accept: false })
  }
}

export class FileChooser {
  constructor(private event: { id: string; multiple: boolean }) {}
  isMultiple(): boolean {
    return this.event.multiple
  }
  async setFiles(files: FileInput | FileInput[], options: Timeout = {}): Promise<void> {
    allow('fileChooser.setFiles', options, ['timeout'])
    await call('upload', { target: '', chooser: this.event.id, ...filePayloads(files) })
  }
}

export class Worker {
  private closing: (() => void)[] = []
  private done = false
  constructor(private event: { id: string; url: string }) {}
  url(): string {
    return this.event.url
  }
  on(event: 'close', listener: () => void): this {
    if (event !== 'close') unsupported(`worker.on('${event}')`)
    this.closing.push(listener)
    return this
  }
  closed(): void {
    this.done = true
    for (const listener of this.closing) listener()
  }
  isClosed(): boolean {
    return this.done
  }
}

export class WebSocket {
  private listeners = new Map<string, ((value: any) => void)[]>()
  private done = false
  constructor(private event: { id: string; url: string }) {}
  url(): string {
    return this.event.url
  }
  isClosed(): boolean {
    return this.done
  }
  on(event: 'framesent' | 'framereceived' | 'close', listener: (value: any) => void): this {
    if (!['framesent', 'framereceived', 'close'].includes(event)) unsupported(`webSocket.on('${event}')`)
    this.listeners.set(event, [...(this.listeners.get(event) ?? []), listener])
    return this
  }
  waitForEvent(event: 'framesent' | 'framereceived' | 'close', options: Timeout | ((value: any) => boolean) = {}): Promise<any> {
    const predicate = typeof options === 'function' ? options : undefined
    const timeout = typeof options === 'function' ? undefined : options.timeout
    return awaitEvent((listener) => this.on(event, listener), predicate, timeout, `webSocket.waitForEvent(${event})`)
  }
  received(sent: boolean, payload: string, opcode: number): void {
    const frame = { payload: opcode === 1 ? payload : fromBase64(payload) }
    for (const listener of this.listeners.get(sent ? 'framesent' : 'framereceived') ?? []) listener(frame)
  }
  closed(): void {
    this.done = true
    for (const listener of this.listeners.get('close') ?? []) listener(this)
  }
}

function awaitEvent<T>(subscribeTo: (listener: (value: T) => void) => void, predicate: ((value: T) => boolean | Promise<boolean>) | undefined, timeout: number | undefined, what: string): Promise<T> {
  return new Promise((resolve, reject) => {
    const limit = timeout ?? config.timeout
    const timer = limit ? setTimeout(() => reject(new Error(`${what}: Timeout ${limit}ms exceeded.`)), limit) : undefined
    subscribeTo(async (value) => {
      if (predicate && !(await predicate(value))) return
      clearTimeout(timer)
      resolve(value)
    })
  })
}

export interface RequestOptions extends Timeout {
  data?: unknown
  headers?: Record<string, string>
  params?: Record<string, string | number | boolean>
  method?: string
  failOnStatusCode?: boolean
}

export class APIRequestContext {
  constructor(private base: () => string) {}

  async fetch(url: string, options: RequestOptions = {}): Promise<APIResponse> {
    allow('request', options, ['timeout', 'data', 'headers', 'params', 'method', 'failOnStatusCode'])
    const target = new URL(url, this.base() || undefined)
    for (const [key, value] of Object.entries(options.params ?? {})) target.searchParams.set(key, String(value))
    let data: string | undefined
    if (options.data !== undefined) {
      data = typeof options.data === 'string' ? options.data : JSON.stringify(options.data)
      try {
        JSON.parse(data)
      } catch {
        unsupported('a request body that is not json')
      }
    }
    const row = await call('request', { method: (options.method ?? 'GET').toUpperCase(), url: target.href, data, headers: options.headers, timeout: ms(options.timeout) })
    const response = new APIResponse({ method: row.method, url: row.url, status: row.status, status_text: row.status_text, response_body: row.response_body })
    if (options.failOnStatusCode && !response.ok()) throw new Error(`${row.method} ${row.url} answered ${row.status}`)
    return response
  }
  get(url: string, options?: RequestOptions): Promise<APIResponse> {
    return this.fetch(url, { ...options, method: 'GET' })
  }
  post(url: string, options?: RequestOptions): Promise<APIResponse> {
    return this.fetch(url, { ...options, method: 'POST' })
  }
  put(url: string, options?: RequestOptions): Promise<APIResponse> {
    return this.fetch(url, { ...options, method: 'PUT' })
  }
  patch(url: string, options?: RequestOptions): Promise<APIResponse> {
    return this.fetch(url, { ...options, method: 'PATCH' })
  }
  delete(url: string, options?: RequestOptions): Promise<APIResponse> {
    return this.fetch(url, { ...options, method: 'DELETE' })
  }
}

export class Keyboard {
  async press(keys: string): Promise<void> {
    await call('press', { keys })
  }
  async type(value: string, options: { delay?: number } = {}): Promise<void> {
    allow('keyboard.type', options, ['delay'])
    await call('type', { text: value, delay: options.delay === undefined ? undefined : ms(options.delay) })
  }
  async down(key: string): Promise<void> {
    await call('keyboard', { action: 'down', key })
  }
  async up(key: string): Promise<void> {
    await call('keyboard', { action: 'up', key })
  }
}

export class Mouse {
  async click(x: number, y: number, options: { button?: 'left' | 'right' | 'middle'; clickCount?: number } = {}): Promise<void> {
    allow('mouse.click', options, ['button', 'clickCount'])
    await call('click', { target: `@${x},${y}`, button: options.button, count: options.clickCount })
  }
  async dblclick(x: number, y: number): Promise<void> {
    await call('click', { target: `@${x},${y}`, count: 2 })
  }
  async move(x: number, y: number, options: { steps?: number } = {}): Promise<void> {
    allow('mouse.move', options, ['steps'])
    await call('mouse', { action: 'move', x, y, steps: options.steps })
  }
  async down(options: { button?: 'left' | 'right' | 'middle'; clickCount?: number } = {}): Promise<void> {
    allow('mouse.down', options, ['button', 'clickCount'])
    await call('mouse', { action: 'down', button: options.button, count: options.clickCount })
  }
  async up(options: { button?: 'left' | 'right' | 'middle'; clickCount?: number } = {}): Promise<void> {
    allow('mouse.up', options, ['button', 'clickCount'])
    await call('mouse', { action: 'up', button: options.button, count: options.clickCount })
  }
  async wheel(deltaX: number, deltaY: number): Promise<void> {
    await call('mouse', { action: 'wheel', dx: deltaX, dy: deltaY })
  }
}

type Match<T> = string | RegExp | ((value: T) => boolean | Promise<boolean>)
type Listener = (value: any) => void

const glob = (value: string): string => `^${value.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*\*/g, '\u0000').replace(/\*/g, '[^/]*').replace(/\u0000/g, '.*')}$`

export class Page {
  readonly keyboard = new Keyboard()
  readonly mouse = new Mouse()
  readonly clock = new Clock()
  private owner?: BrowserContext
  private wired = new Set<string>()
  private unsubscribes: (() => void)[] = []
  private sockets = new Map<string, WebSocket>()
  private workers = new Map<string, Worker>()
  private listeners = new Map<string, Listener[]>()
  private polling?: ReturnType<typeof setInterval>
  private seen = ''
  private watching = 0
  private settled = 0
  private requested = new Set<number>()
  private answered = new Set<number>()
  private draining?: Promise<void>

  constructor(protected base: () => string) {}

  attach(owner: BrowserContext): void {
    this.owner = owner
  }
  context(): BrowserContext {
    if (!this.owner) throw new Error('this page has no browser context')
    return this.owner
  }
  resolve(url: string): string {
    return this.base() ? new URL(url, this.base()).href : url
  }
  locator(query: string, options?: FilterOptions): Locator {
    return new Locator('').locator(query, options)
  }
  frameLocator(query: string): FrameLocator {
    return new Locator('').frameLocator(query)
  }
  ariaSnapshot(options: Timeout = {}): Promise<string> {
    allow('ariaSnapshot', options, ['timeout'])
    return call<string>('aria', { target: 'page' })
  }
  getByRole(role: string, options?: RoleOptions): Locator {
    return new Locator('').getByRole(role, options)
  }
  getByText(value: Pattern, options?: { exact?: boolean }): Locator {
    return new Locator('').getByText(value, options)
  }
  getByLabel(value: Pattern, options?: { exact?: boolean }): Locator {
    return new Locator('').getByLabel(value, options)
  }
  getByPlaceholder(value: Pattern): Locator {
    return new Locator('').getByPlaceholder(value)
  }
  getByTestId(value: string): Locator {
    return new Locator('').getByTestId(value)
  }
  getByAltText(value: Pattern): Locator {
    return new Locator('').getByAltText(value)
  }
  getByTitle(value: Pattern): Locator {
    return new Locator('').getByTitle(value)
  }

  async goto(url: string, options: Timeout & { waitUntil?: string } = {}): Promise<null> {
    allow('goto', options, ['timeout', 'waitUntil'])
    await call('go', { target: this.resolve(url) })
    return null
  }
  async reload(): Promise<null> {
    await call('go', { target: '', history: 'reload' })
    return null
  }
  async goBack(): Promise<null> {
    await call('go', { target: '', history: 'back' })
    return null
  }
  async goForward(): Promise<null> {
    await call('go', { target: '', history: 'forward' })
    return null
  }
  url(): string {
    return state.url
  }
  title(): Promise<string> {
    return this.evaluate(() => document.title)
  }
  async content(): Promise<string> {
    return this.evaluate(() => document.documentElement.outerHTML)
  }
  async evaluate<R, A = undefined>(run: string | ((arg: A) => R), arg?: A): Promise<Awaited<R>> {
    const expression = typeof run === 'string' ? run : `(${run})(${JSON.stringify(arg) ?? 'undefined'})`
    return call<Awaited<R>>('eval', { expression, timeout: ms() })
  }
  async setViewportSize(size: { width: number; height: number }): Promise<void> {
    await call('resize', { viewport: `${size.width}x${size.height}` })
  }
  async screenshot(options: { path?: string } = {}): Promise<void> {
    allow('screenshot', options, ['path'])
    if (!options.path) unsupported('page.screenshot without a path')
    await call('shot', { file: options.path })
  }
  comment(target: string, text: string): Promise<Record<string, unknown>> {
    return call('comment', { target, text })
  }
  async waitForLoadState(): Promise<void> {
    await call('wait', { idle: true, timeout: ms() })
  }
  waitForTimeout(wait: number): Promise<void> {
    return new Promise((done) => setTimeout(done, wait))
  }
  async waitForURL(match: Match<URL>, options: Timeout = {}): Promise<void> {
    allow('waitForURL', options, ['timeout'])
    if (typeof match === 'function') {
      await this.poll(options.timeout, async () => (await match(new URL(await this.evaluate(() => location.href))) ? true : undefined), 'waitForURL')
      return
    }
    const wanted = match instanceof RegExp ? regex(match) : exactURL(this.resolve(match))
    await call('expect', { target: 'page', kind: 'url', arg: wanted, timeout: ms(options.timeout) })
  }

  private async poll<T>(timeout: number | undefined, probe: () => Promise<T | undefined>, what: string): Promise<T> {
    const deadline = Date.now() + (timeout ?? config.timeout)
    for (;;) {
      const found = await probe()
      if (found !== undefined) return found
      if (Date.now() > deadline) throw new Error(`${what} timed out after ${timeout ?? config.timeout}ms`)
      await this.waitForTimeout(50)
    }
  }

  private async listen<T>(match: Match<T>, options: Timeout, request: boolean, make: (row: Row, parsed: boolean) => T, what: string): Promise<T> {
    allow(what, options, ['timeout'])
    if (typeof match !== 'function') {
      const row = await call('network.wait', { url: match instanceof RegExp ? regex(match) : match, request, timeout: ms(options.timeout) })
      return make(row, true)
    }
    const created = Date.now() - 50
    return this.poll(options.timeout, async () => {
      const rows: Row[] = await call('network', { since: 0, raw: true })
      for (const row of rows) {
        if (Date.parse(row.at ?? '') < created || (!request && (row.pending || !row.status))) continue
        const value = make(row, false)
        if (await match(value)) return value
      }
      return undefined
    }, what)
  }
  waitForResponse(match: Match<Response>, options: Timeout = {}): Promise<Response> {
    return this.listen(match, options, false, (row, parsed) => new Response(row, parsed), 'waitForResponse')
  }
  waitForRequest(match: Match<Request>, options: Timeout = {}): Promise<Request> {
    return this.listen(match, options, true, (row) => new Request(row), 'waitForRequest')
  }

  async waitForFunction<R, A = undefined>(run: string | ((arg: A) => R), arg?: A, options: Timeout & { polling?: number | 'raf' } = {}): Promise<Awaited<R>> {
    allow('waitForFunction', options, ['timeout', 'polling'])
    const timeout = options.timeout ?? config.timeout
    const predicate = typeof run === 'string' ? `() => (${run})` : String(run)
    const polling = JSON.stringify(options.polling ?? 'raf')
    const expression = `() => new Promise((resolve, reject) => { const predicate = (${predicate}); const arg = ${JSON.stringify(arg) ?? 'undefined'}; const deadline = Date.now() + ${timeout}; const tick = () => { let value; try { value = predicate(arg) } catch (error) { reject(error); return } if (value) { resolve(value); return } if (Date.now() > deadline) { reject(new Error('page.waitForFunction: Timeout ${timeout}ms exceeded.')); return } if (${polling} === 'raf' && document.visibilityState === 'visible') requestAnimationFrame(tick); else setTimeout(tick, ${polling} === 'raf' ? 16 : ${polling}) }; tick() })`
    return call<Awaited<R>>('eval', { expression, timeout: ms() })
  }

  on(event: string, listener: Listener): this {
    if (daemonEvents.includes(event)) this.wire(event)
    else if (!pageEvents.includes(event)) unsupported(`page.on('${event}')`)
    if (networkEvents.includes(event) && !this.watching) this.watching = Date.now() - 50
    this.listeners.set(event, [...(this.listeners.get(event) ?? []), listener])
    if (!daemonEvents.includes(event)) this.polling ??= setInterval(() => void this.drain(), 100)
    return this
  }
  once(event: string, listener: Listener): this {
    const wrapper: Listener = (value) => {
      this.off(event, wrapper)
      listener(value)
    }
    return this.on(event, wrapper)
  }
  waitForEvent(event: string, options: (Timeout & { predicate?: (value: any) => boolean | Promise<boolean> }) | ((value: any) => boolean | Promise<boolean>) = {}): Promise<any> {
    const predicate = typeof options === 'function' ? options : options.predicate
    const timeout = typeof options === 'function' ? undefined : options.timeout
    return new Promise((resolve, reject) => {
      const limit = timeout ?? config.timeout
      const timer = limit ? setTimeout(() => reject(new Error(`page.waitForEvent(${event}): Timeout ${limit}ms exceeded.`)), limit) : undefined
      const listener: Listener = async (value) => {
        if (predicate && !(await predicate(value))) return
        clearTimeout(timer)
        this.off(event, listener)
        resolve(value)
      }
      this.on(event, listener)
    })
  }
  private wire(event: string): void {
    if (this.wired.has(event)) return
    this.wired.add(event)
    const watch = (name: string, handler: (params: any) => void) => this.unsubscribes.push(subscribe(name, handler))
    switch (event) {
      case 'dialog':
        watch('dialog', (params) => this.emit('dialog', new Dialog(params)))
        break
      case 'filechooser':
        watch('filechooser', (params) => this.emit('filechooser', new FileChooser(params)))
        break
      case 'popup':
        watch('popup', (params) => this.emit('popup', new Popup(this.base, params)))
        break
      case 'websocket':
        watch('websocket', (params) => {
          const socket = new WebSocket(params)
          this.sockets.set(params.id, socket)
          this.emit('websocket', socket)
        })
        watch('websocket.frame', (params) => this.sockets.get(params.id)?.received(!!params.sent, params.payload ?? '', params.opcode ?? 1))
        watch('websocket.close', (params) => this.sockets.get(params.id)?.closed())
        break
      case 'worker':
        watch('worker', (params) => {
          const worker = new Worker(params)
          this.workers.set(params.id, worker)
          this.emit('worker', worker)
        })
        watch('worker.close', (params) => this.workers.get(params.id)?.closed())
        break
    }
  }
  route(url: RouteMatch, handler: RouteHandler, options?: { times?: number }): Promise<void> {
    return addRoute(this.base(), url, handler, options)
  }
  unroute(url: RouteMatch, handler?: RouteHandler): Promise<void> {
    return removeRoute(this.base(), url, handler)
  }
  unrouteAll(): Promise<void> {
    return removeRoute(this.base())
  }
  routeFromHAR(har: string, options?: HarOptions): Promise<void> {
    return routeFromHAR(this.base(), har, options)
  }
  async addInitScript(script: string | Function | { content?: string; path?: string }, arg?: unknown): Promise<void> {
    let source: string
    if (typeof script === 'function') source = `(${script})(${JSON.stringify(arg) ?? 'undefined'})`
    else if (typeof script === 'string') {
      if (arg !== undefined) throw new Error('Cannot evaluate a string with arguments')
      source = script
    } else if (script.content !== undefined) source = script.content
    else return unsupported('addInitScript option path')
    await call('init-script', { source })
  }
  async exposeBinding(name: string, callback: (source: { page: Page; context: BrowserContext; frame: undefined }, ...args: any[]) => unknown, options: { handle?: boolean } = {}): Promise<void> {
    allow('exposeBinding', options, [])
    this.unsubscribes.push(
      subscribe('expose', (event: { name: string; id: number; args: unknown[] }) => {
        if (event.name !== name) return
        Promise.resolve()
          .then(() => callback({ page: this, context: this.owner as BrowserContext, frame: undefined }, ...event.args))
          .then(
            (value) => call('expose.reply', { id: event.id, value }),
            (error) => call('expose.reply', { id: event.id, error: String(error?.message ?? error) }),
          )
      }),
    )
    await call('expose', { name })
  }
  exposeFunction(name: string, callback: (...args: any[]) => unknown): Promise<void> {
    return this.exposeBinding(name, (_, ...args) => callback(...args))
  }
  async emulateMedia(options: { colorScheme?: 'light' | 'dark'; reducedMotion?: 'reduce' | 'no-preference'; forcedColors?: 'active' | 'none' } = {}): Promise<void> {
    allow('emulateMedia', options, ['colorScheme', 'reducedMotion', 'forcedColors'])
    await call('emulate', { color_scheme: options.colorScheme, motion: options.reducedMotion, forced_colors: options.forcedColors })
  }
  async setExtraHTTPHeaders(headers: Record<string, string>): Promise<void> {
    await call('emulate', { extraHTTPHeaders: headers })
  }
  off(event: string, listener: Listener): this {
    this.listeners.set(event, (this.listeners.get(event) ?? []).filter((one) => one !== listener))
    return this
  }
  private emit(event: string, value: unknown): void {
    for (const listener of this.listeners.get(event) ?? []) listener(value)
  }
  private drain(): Promise<void> {
    this.draining ??= (async () => {
      const lines: { at: string; kind: string; text: string }[] = await call('inspect', { what: 'console' }).catch(() => [])
      for (const line of lines) {
        if (line.at <= this.seen) continue
        this.seen = line.at
        if (line.kind === 'exception') this.emit('pageerror', new Error(line.text))
        else this.emit('console', { type: () => line.kind, text: () => line.text })
      }
      if (this.watching) await this.drainNetwork()
    })().finally(() => (this.draining = undefined))
    return this.draining
  }
  private async drainNetwork(): Promise<void> {
    const rows: Row[] = await call('network', { since: this.settled, raw: true }).catch(() => [])
    let contiguous = true
    for (const row of rows) {
      const seq = row.seq ?? 0
      const finished = !row.pending && (!!row.status || !!row.failed)
      if (contiguous && finished) this.settled = seq
      else contiguous = false
      if (Date.parse(row.at ?? '') < this.watching) continue
      if (!this.requested.has(seq)) {
        this.requested.add(seq)
        this.emit('request', new Request(row))
      }
      if (!finished || this.answered.has(seq)) continue
      this.answered.add(seq)
      if (row.failed) {
        this.emit('requestfailed', new Request(row))
        continue
      }
      this.emit('response', new Response(row))
      this.emit('requestfinished', new Request(row))
    }
  }
  async dispose(): Promise<void> {
    for (const stop of this.unsubscribes.splice(0)) stop()
    this.wired.clear()
    if (recording) {
      recording = false
      await call('network.har.stop').catch(() => undefined)
    }
    if (this.polling) await this.drain()
    clearInterval(this.polling)
    this.polling = undefined
  }
}

const networkEvents = ['request', 'response', 'requestfinished', 'requestfailed']
const pageEvents = ['console', 'pageerror', ...networkEvents]
const daemonEvents = ['dialog', 'filechooser', 'popup', 'websocket', 'worker']

export class Popup extends Page {
  constructor(base: () => string, private opened: { id: string; url: string }) {
    super(base)
  }
  openedURL(): string {
    return this.opened.url
  }
  async bringToFront(): Promise<void> {
    await call('tabs', { use: this.opened.id })
  }
  async close(): Promise<void> {
    await call('tabs', { close: this.opened.id })
  }
}

export interface StorageState {
  cookies: Cookie[]
  origins: { origin: string; localStorage: { name: string; value: string }[]; indexedDB?: unknown[] }[]
}

export interface Cookie {
  name: string
  value: string
  url?: string
  domain?: string
  path?: string
  expires?: number
  httpOnly?: boolean
  secure?: boolean
  sameSite?: 'Strict' | 'Lax' | 'None'
}

const filterText = (value: string | RegExp | undefined): string | undefined => (value instanceof RegExp ? `/${value.flags.includes('i') ? '(?i)' : ''}${value.source}/` : value)

export class BrowserContext {
  readonly clock: Clock

  constructor(readonly request: APIRequestContext, private home: Page) {
    this.clock = home.clock
    home.attach(this)
  }
  pages(): Page[] {
    return [this.home]
  }
  route(url: RouteMatch, handler: RouteHandler, options?: { times?: number }): Promise<void> {
    return this.home.route(url, handler, options)
  }
  unroute(url: RouteMatch, handler?: RouteHandler): Promise<void> {
    return this.home.unroute(url, handler)
  }
  unrouteAll(): Promise<void> {
    return this.home.unrouteAll()
  }
  routeFromHAR(har: string, options?: HarOptions): Promise<void> {
    return this.home.routeFromHAR(har, options)
  }
  addInitScript(script: string | Function | { content?: string; path?: string }, arg?: unknown): Promise<void> {
    return this.home.addInitScript(script, arg)
  }
  exposeBinding(name: string, callback: (source: { page: Page; context: BrowserContext; frame: undefined }, ...args: any[]) => unknown, options?: { handle?: boolean }): Promise<void> {
    return this.home.exposeBinding(name, callback, options)
  }
  exposeFunction(name: string, callback: (...args: any[]) => unknown): Promise<void> {
    return this.home.exposeFunction(name, callback)
  }
  waitForEvent(event: string, options?: Parameters<Page['waitForEvent']>[1]): Promise<any> {
    return this.home.waitForEvent(event, options)
  }
  on(event: string, listener: (value: any) => void): this {
    this.home.on(event, listener)
    return this
  }
  once(event: string, listener: (value: any) => void): this {
    this.home.once(event, listener)
    return this
  }
  off(event: string, listener: (value: any) => void): this {
    this.home.off(event, listener)
    return this
  }
  async cookies(urls?: string | string[]): Promise<Cookie[]> {
    return call('cookies.get', { urls: urls === undefined ? [] : [urls].flat() })
  }
  async addCookies(cookies: Cookie[]): Promise<void> {
    await call('cookies.set', { cookies })
  }
  async clearCookies(options: { name?: string | RegExp; domain?: string | RegExp; path?: string | RegExp } = {}): Promise<void> {
    allow('clearCookies', options, ['name', 'domain', 'path'])
    await call('cookies.clear', { name: filterText(options.name), domain: filterText(options.domain), path: filterText(options.path) })
  }
  async storageState(options: { path?: string; indexedDB?: boolean } = {}): Promise<StorageState> {
    allow('storageState', options, ['path', 'indexedDB'])
    const state: StorageState = await call('storage.state')
    if (!options.indexedDB) for (const origin of state.origins) delete origin.indexedDB
    if (options.path) writeFileSync(options.path, JSON.stringify(state, undefined, 2))
    return state
  }
  async setStorageState(state: string | StorageState): Promise<void> {
    await call('storage.apply', typeof state === 'string' ? JSON.parse(readFileSync(state, 'utf8')) : state)
  }
  async grantPermissions(permissions: string[], options: { origin?: string } = {}): Promise<void> {
    allow('grantPermissions', options, [])
    await call('emulate', { permissions })
  }
  async clearPermissions(): Promise<void> {
    await call('emulate', { permissions: [] })
  }
  async setGeolocation(geolocation: { latitude: number; longitude: number; accuracy?: number } | null): Promise<void> {
    if (!geolocation) unsupported('context.setGeolocation(null)')
    await call('emulate', { geolocation })
  }
  async setExtraHTTPHeaders(headers: Record<string, string>): Promise<void> {
    await call('emulate', { extraHTTPHeaders: headers })
  }
  async setOffline(offline: boolean): Promise<void> {
    await call('emulate', { offline })
  }
  async setHTTPCredentials(httpCredentials: { username: string; password: string; origin?: string } | null): Promise<void> {
    if (!httpCredentials) unsupported('context.setHTTPCredentials(null)')
    await call('emulate', { httpCredentials })
  }
}


export function exactURL(url: string): string {
  return `/${glob(url)}/`
}

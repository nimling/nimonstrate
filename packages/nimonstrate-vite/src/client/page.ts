import { type FilterOptions, Locator, type Pattern, type RoleOptions, type Timeout, allow, regex } from './locator'
import { call, config, ms, state, unsupported } from './rpc'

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
}

const text = (body: unknown): string => (body === undefined || body === null ? '' : typeof body === 'string' ? body : JSON.stringify(body))

export class Request {
  constructor(protected row: Row) {}
  url(): string {
    return this.row.url
  }
  method(): string {
    return this.row.method
  }
  postData(): string | null {
    return this.row.request_body === undefined ? null : text(this.row.request_body)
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
  async down(): Promise<void> {
    unsupported('keyboard.down')
  }
  async up(): Promise<void> {
    unsupported('keyboard.up')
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
  async move(x: number, y: number): Promise<void> {
    await call('hover', { target: `@${x},${y}` })
  }
  async wheel(_dx: number, dy: number): Promise<void> {
    await call('scroll', { by: dy })
  }
}

type Match<T> = string | RegExp | ((value: T) => boolean | Promise<boolean>)
type Listener = (value: any) => void

const glob = (value: string): string => `^${value.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*\*/g, '\u0000').replace(/\*/g, '[^/]*').replace(/\u0000/g, '.*')}$`

export class Page {
  readonly keyboard = new Keyboard()
  readonly mouse = new Mouse()
  private listeners = new Map<string, Listener[]>()
  private polling?: ReturnType<typeof setInterval>
  private seen = ''

  constructor(private base: () => string) {}

  resolve(url: string): string {
    return this.base() ? new URL(url, this.base()).href : url
  }
  locator(query: string, options?: FilterOptions): Locator {
    return new Locator('').locator(query, options)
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
      const rows: Row[] = await call('network', { since: 0 })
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

  on(event: 'console' | 'pageerror', listener: Listener): this {
    if (event !== 'console' && event !== 'pageerror') unsupported(`page.on('${event}')`)
    this.listeners.set(event, [...(this.listeners.get(event) ?? []), listener])
    this.polling ??= setInterval(() => void this.drain(), 100)
    return this
  }
  off(event: string, listener: Listener): this {
    this.listeners.set(event, (this.listeners.get(event) ?? []).filter((one) => one !== listener))
    return this
  }
  private async drain(): Promise<void> {
    const lines: { at: string; kind: string; text: string }[] = await call('inspect', { what: 'console' }).catch(() => [])
    for (const line of lines) {
      if (line.at <= this.seen) continue
      this.seen = line.at
      if (line.kind === 'exception') for (const listener of this.listeners.get('pageerror') ?? []) listener(new Error(line.text))
      else for (const listener of this.listeners.get('console') ?? []) listener({ type: () => line.kind, text: () => line.text })
    }
  }
  async dispose(): Promise<void> {
    if (this.polling) await this.drain()
    clearInterval(this.polling)
    this.polling = undefined
  }
}

export class BrowserContext {
  constructor(readonly request: APIRequestContext, private home: Page) {}
  pages(): Page[] {
    return [this.home]
  }
}

export function exactURL(url: string): string {
  return `/${glob(url)}/`
}

/**
 * Copyright (c) Microsoft Corporation.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * Trimmed to the surface the nimon client implements, from playwright@1.62.1 types/test.d.ts and playwright-core types/types.d.ts.
 */

export type Pattern = string | RegExp

export interface ViewportSize {
  width: number
  height: number
}

export interface Response {
  url(): string
  headers(): { [key: string]: string }
  allHeaders(): Promise<{ [key: string]: string }>
  status(): number
  statusText(): string
  ok(): boolean
  request(): Request
  text(): Promise<string>
  json(): Promise<any>
}

export interface Request {
  url(): string
  method(): string
  headers(): { [key: string]: string }
  allHeaders(): Promise<{ [key: string]: string }>
  failure(): { errorText: string } | null
  postData(): string | null
  resourceType(): string
  isNavigationRequest(): boolean
  headerValue(name: string): Promise<string | null>
  postDataBuffer(): Uint8Array | null
  postDataJSON(): any
}

export interface APIResponse {
  url(): string
  status(): number
  statusText(): string
  ok(): boolean
  text(): Promise<string>
  json(): Promise<any>
}

export interface FetchedResponse extends APIResponse {
  headers(): { [key: string]: string }
  body(): Promise<Uint8Array>
}

export interface RouteOverrides {
  url?: string
  method?: string
  headers?: { [key: string]: string }
  postData?: string | Uint8Array | object
}

export interface Route {
  request(): Request
  fulfill(options?: { status?: number; headers?: { [key: string]: string }; contentType?: string; body?: string | Uint8Array; json?: unknown; response?: FetchedResponse }): Promise<void>
  continue(options?: RouteOverrides): Promise<void>
  fallback(options?: RouteOverrides): Promise<void>
  abort(errorCode?: string): Promise<void>
  fetch(options?: RouteOverrides & { maxRedirects?: number; timeout?: number }): Promise<FetchedResponse>
}

export type RouteHandler = (route: Route, request: Request) => unknown
export type RouteMatch = string | RegExp | ((url: URL) => boolean)

export interface HarOptions {
  url?: string | RegExp
  notFound?: 'abort' | 'fallback'
  update?: boolean
  updateContent?: 'embed' | 'attach'
  updateMode?: 'full' | 'minimal'
}

export interface Dialog {
  type(): string
  message(): string
  defaultValue(): string
  accept(promptText?: string): Promise<void>
  dismiss(): Promise<void>
}

export interface FileChooser {
  isMultiple(): boolean
  setFiles(files: string | string[] | FilePayload | FilePayload[], options?: { timeout?: number }): Promise<void>
}

export interface WebSocket {
  url(): string
  isClosed(): boolean
  on(event: 'framesent' | 'framereceived', listener: (frame: { payload: string | Uint8Array }) => void): this
  on(event: 'close', listener: (socket: WebSocket) => void): this
  waitForEvent(event: 'framesent' | 'framereceived' | 'close', options?: { timeout?: number } | ((value: any) => boolean)): Promise<any>
}

export interface Worker {
  url(): string
  isClosed(): boolean
  on(event: 'close', listener: () => void): this
}

export interface Clock {
  install(options?: { time?: number | string | Date }): Promise<void>
  fastForward(ticks: number | string): Promise<void>
  runFor(ticks: number | string): Promise<void>
  pauseAt(time: number | string | Date): Promise<void>
  resume(): Promise<void>
  setFixedTime(time: number | string | Date): Promise<void>
  setSystemTime(time: number | string | Date): Promise<void>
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

export interface StorageState {
  cookies: Cookie[]
  origins: { origin: string; localStorage: { name: string; value: string }[]; indexedDB?: unknown[] }[]
}

export interface Geolocation {
  latitude: number
  longitude: number
  accuracy?: number
}

export interface HTTPCredentials {
  username: string
  password: string
  origin?: string
}

export interface BindingSource {
  page: Page
  context: BrowserContext
  frame: undefined
}

export interface APIRequestOptions {
  data?: string | object
  headers?: { [key: string]: string }
  params?: { [key: string]: string | number | boolean }
  failOnStatusCode?: boolean
  timeout?: number
}

export interface APIRequestContext {
  fetch(url: string, options?: APIRequestOptions & { method?: string }): Promise<APIResponse>
  get(url: string, options?: APIRequestOptions): Promise<APIResponse>
  post(url: string, options?: APIRequestOptions): Promise<APIResponse>
  put(url: string, options?: APIRequestOptions): Promise<APIResponse>
  patch(url: string, options?: APIRequestOptions): Promise<APIResponse>
  delete(url: string, options?: APIRequestOptions): Promise<APIResponse>
}

export interface ActionOptions {
  force?: boolean
  modifiers?: Array<'Alt' | 'Control' | 'ControlOrMeta' | 'Meta' | 'Shift'>
  noWaitAfter?: boolean
  position?: { x: number; y: number }
  timeout?: number
  trial?: boolean
}

export interface ClickOptions extends ActionOptions {
  button?: 'left' | 'right' | 'middle'
  clickCount?: number
  delay?: number
}

export interface FrameLocator extends Pick<Locator, 'locator' | 'getByRole' | 'getByText' | 'getByLabel' | 'getByPlaceholder' | 'getByTestId' | 'getByAltText' | 'getByTitle' | 'frameLocator'> {
  first(): FrameLocator
  last(): FrameLocator
  nth(index: number): FrameLocator
  owner(): Locator
}

export interface Locator {
  locator(selectorOrLocator: string | Locator, options?: { has?: Locator; hasNot?: Locator; hasText?: Pattern; hasNotText?: Pattern }): Locator
  getByRole(
    role: string,
    options?: { checked?: boolean; disabled?: boolean; exact?: boolean; expanded?: boolean; includeHidden?: boolean; level?: number; name?: string | RegExp; pressed?: boolean; selected?: boolean },
  ): Locator
  getByText(text: Pattern, options?: { exact?: boolean }): Locator
  getByLabel(text: Pattern, options?: { exact?: boolean }): Locator
  getByPlaceholder(text: string): Locator
  getByTestId(testId: string): Locator
  getByAltText(text: string): Locator
  getByTitle(text: string): Locator
  filter(options?: { has?: Locator; hasNot?: Locator; hasText?: Pattern; hasNotText?: Pattern; visible?: boolean }): Locator
  frameLocator(selector: string): FrameLocator
  contentFrame(): FrameLocator
  first(): Locator
  last(): Locator
  nth(index: number): Locator
  click(options?: ClickOptions): Promise<void>
  dblclick(options?: Omit<ClickOptions, 'clickCount'>): Promise<void>
  tap(options?: ActionOptions): Promise<void>
  dispatchEvent(type: string, eventInit?: { [key: string]: unknown }, options?: { timeout?: number }): Promise<void>
  ariaSnapshot(options?: { timeout?: number }): Promise<string>
  hover(options?: { timeout?: number }): Promise<void>
  fill(value: string, options?: { timeout?: number }): Promise<void>
  clear(options?: { timeout?: number }): Promise<void>
  pressSequentially(text: string, options?: { delay?: number; timeout?: number }): Promise<void>
  type(text: string, options?: { delay?: number; timeout?: number }): Promise<void>
  press(key: string, options?: { timeout?: number }): Promise<void>
  check(options?: { timeout?: number }): Promise<void>
  uncheck(options?: { timeout?: number }): Promise<void>
  setChecked(checked: boolean, options?: { timeout?: number }): Promise<void>
  selectOption(values: null | string | { value?: string; label?: string; index?: number } | Array<string | { value?: string; label?: string; index?: number }>, options?: { force?: boolean; noWaitAfter?: boolean; timeout?: number }): Promise<string[]>
  setInputFiles(files: string | string[] | FilePayload | FilePayload[], options?: { timeout?: number }): Promise<void>
  dragTo(target: Locator, options?: { timeout?: number }): Promise<void>
  focus(options?: { timeout?: number }): Promise<void>
  blur(options?: { timeout?: number }): Promise<void>
  scrollIntoViewIfNeeded(options?: { timeout?: number }): Promise<void>
  waitFor(options?: { state?: 'attached' | 'detached' | 'visible' | 'hidden'; timeout?: number }): Promise<void>
  screenshot(options: { path: string }): Promise<void>
  evaluate<R, Arg = undefined>(pageFunction: (element: any, arg: Arg) => R | Promise<R>, arg?: Arg, options?: { timeout?: number }): Promise<R>
  count(): Promise<number>
  all(): Promise<Locator[]>
  textContent(options?: { timeout?: number }): Promise<null | string>
  innerText(options?: { timeout?: number }): Promise<string>
  innerHTML(options?: { timeout?: number }): Promise<string>
  inputValue(options?: { timeout?: number }): Promise<string>
  getAttribute(name: string, options?: { timeout?: number }): Promise<null | string>
  boundingBox(options?: { timeout?: number }): Promise<{ x: number; y: number; width: number; height: number }>
  allTextContents(): Promise<string[]>
  isVisible(): Promise<boolean>
  isHidden(): Promise<boolean>
  isEnabled(): Promise<boolean>
  isDisabled(): Promise<boolean>
  isChecked(): Promise<boolean>
  isEditable(): Promise<boolean>
}

export interface Keyboard {
  down(key: string): Promise<void>
  up(key: string): Promise<void>
  press(key: string): Promise<void>
  type(text: string, options?: { delay?: number }): Promise<void>
}

export interface Mouse {
  click(x: number, y: number, options?: { button?: 'left' | 'right' | 'middle'; clickCount?: number }): Promise<void>
  dblclick(x: number, y: number): Promise<void>
  down(options?: { button?: 'left' | 'right' | 'middle'; clickCount?: number }): Promise<void>
  up(options?: { button?: 'left' | 'right' | 'middle'; clickCount?: number }): Promise<void>
  move(x: number, y: number, options?: { steps?: number }): Promise<void>
  wheel(deltaX: number, deltaY: number): Promise<void>
}

export interface ConsoleMessage {
  type(): string
  text(): string
}

export interface Page extends Pick<Locator, 'locator' | 'getByRole' | 'getByText' | 'getByLabel' | 'getByPlaceholder' | 'getByTestId' | 'getByAltText' | 'getByTitle' | 'frameLocator' | 'ariaSnapshot'> {
  keyboard: Keyboard
  mouse: Mouse
  goto(url: string, options?: { timeout?: number; waitUntil?: 'load' | 'domcontentloaded' | 'networkidle' | 'commit' }): Promise<null>
  reload(): Promise<null>
  goBack(): Promise<null>
  goForward(): Promise<null>
  url(): string
  title(): Promise<string>
  content(): Promise<string>
  evaluate<R, Arg = undefined>(pageFunction: string | ((arg: Arg) => R | Promise<R>), arg?: Arg): Promise<R>
  setViewportSize(viewportSize: ViewportSize): Promise<void>
  screenshot(options: { path: string }): Promise<void>
  comment(target: string, text: string): Promise<Record<string, unknown>>
  waitForLoadState(): Promise<void>
  waitForTimeout(timeout: number): Promise<void>
  waitForURL(url: Pattern | ((url: URL) => boolean), options?: { timeout?: number }): Promise<void>
  waitForFunction<R, Arg = undefined>(pageFunction: string | ((arg: Arg) => R | Promise<R>), arg?: Arg, options?: { timeout?: number; polling?: number | 'raf' }): Promise<R>
  waitForResponse(urlOrPredicate: Pattern | ((response: Response) => boolean | Promise<boolean>), options?: { timeout?: number }): Promise<Response>
  waitForRequest(urlOrPredicate: Pattern | ((request: Request) => boolean | Promise<boolean>), options?: { timeout?: number }): Promise<Request>
  on(event: 'console', listener: (message: ConsoleMessage) => void): this
  on(event: 'pageerror', listener: (error: Error) => void): this
  on(event: 'request' | 'requestfinished' | 'requestfailed', listener: (request: Request) => void): this
  on(event: 'response', listener: (response: Response) => void): this
  clock: Clock
  context(): BrowserContext
  route(url: RouteMatch, handler: RouteHandler, options?: { times?: number }): Promise<void>
  unroute(url: RouteMatch, handler?: RouteHandler): Promise<void>
  unrouteAll(): Promise<void>
  routeFromHAR(har: string, options?: HarOptions): Promise<void>
  addInitScript(script: string | ((arg?: any) => unknown) | { content?: string }, arg?: unknown): Promise<void>
  exposeFunction(name: string, callback: (...args: any[]) => unknown): Promise<void>
  exposeBinding(name: string, callback: (source: BindingSource, ...args: any[]) => unknown): Promise<void>
  emulateMedia(options?: { colorScheme?: 'light' | 'dark'; reducedMotion?: 'reduce' | 'no-preference'; forcedColors?: 'active' | 'none' }): Promise<void>
  setExtraHTTPHeaders(headers: { [key: string]: string }): Promise<void>
  waitForEvent(event: 'dialog', options?: { timeout?: number; predicate?: (dialog: Dialog) => boolean | Promise<boolean> } | ((dialog: Dialog) => boolean | Promise<boolean>)): Promise<Dialog>
  waitForEvent(event: 'filechooser', options?: { timeout?: number; predicate?: (chooser: FileChooser) => boolean | Promise<boolean> } | ((chooser: FileChooser) => boolean | Promise<boolean>)): Promise<FileChooser>
  waitForEvent(event: 'popup', options?: { timeout?: number; predicate?: (popup: Popup) => boolean | Promise<boolean> } | ((popup: Popup) => boolean | Promise<boolean>)): Promise<Popup>
  waitForEvent(event: 'websocket', options?: { timeout?: number; predicate?: (socket: WebSocket) => boolean | Promise<boolean> } | ((socket: WebSocket) => boolean | Promise<boolean>)): Promise<WebSocket>
  waitForEvent(event: 'worker', options?: { timeout?: number; predicate?: (worker: Worker) => boolean | Promise<boolean> } | ((worker: Worker) => boolean | Promise<boolean>)): Promise<Worker>
  waitForEvent(event: 'console' | 'pageerror' | 'request' | 'response' | 'requestfinished' | 'requestfailed', options?: { timeout?: number; predicate?: (value: any) => boolean | Promise<boolean> } | ((value: any) => boolean | Promise<boolean>)): Promise<any>
  on(event: 'dialog', listener: (dialog: Dialog) => void): this
  on(event: 'filechooser', listener: (chooser: FileChooser) => void): this
  on(event: 'popup', listener: (popup: Popup) => void): this
  on(event: 'websocket', listener: (socket: WebSocket) => void): this
  on(event: 'worker', listener: (worker: Worker) => void): this
  once(event: 'dialog' | 'filechooser' | 'popup' | 'websocket' | 'worker' | 'console' | 'pageerror' | 'request' | 'response' | 'requestfinished' | 'requestfailed', listener: (value: any) => void): this
  off(event: string, listener: (value: any) => void): this
}

export interface Popup extends Page {
  openedURL(): string
  bringToFront(): Promise<void>
  close(): Promise<void>
}

export interface BrowserContext {
  request: APIRequestContext
  pages(): Page[]
  clock: Clock
  route(url: RouteMatch, handler: RouteHandler, options?: { times?: number }): Promise<void>
  unroute(url: RouteMatch, handler?: RouteHandler): Promise<void>
  unrouteAll(): Promise<void>
  routeFromHAR(har: string, options?: HarOptions): Promise<void>
  addInitScript(script: string | ((arg?: any) => unknown) | { content?: string }, arg?: unknown): Promise<void>
  exposeFunction(name: string, callback: (...args: any[]) => unknown): Promise<void>
  exposeBinding(name: string, callback: (source: BindingSource, ...args: any[]) => unknown): Promise<void>
  cookies(urls?: string | string[]): Promise<Cookie[]>
  addCookies(cookies: Cookie[]): Promise<void>
  clearCookies(options?: { name?: string | RegExp; domain?: string | RegExp; path?: string | RegExp }): Promise<void>
  storageState(options?: { path?: string; indexedDB?: boolean }): Promise<StorageState>
  setStorageState(state: string | StorageState): Promise<void>
  grantPermissions(permissions: string[], options?: {}): Promise<void>
  clearPermissions(): Promise<void>
  setGeolocation(geolocation: Geolocation): Promise<void>
  setExtraHTTPHeaders(headers: { [key: string]: string }): Promise<void>
  setOffline(offline: boolean): Promise<void>
  setHTTPCredentials(httpCredentials: HTTPCredentials): Promise<void>
  waitForEvent(event: string, options?: { timeout?: number; predicate?: (value: any) => boolean | Promise<boolean> } | ((value: any) => boolean | Promise<boolean>)): Promise<any>
  on(event: string, listener: (value: any) => void): this
  once(event: string, listener: (value: any) => void): this
  off(event: string, listener: (value: any) => void): this
}

export interface DesktopLocator {
  click(options?: { timeout?: number }): Promise<void>
  type(text: string): Promise<void>
  fill(text: string): Promise<void>
  press(key: string): Promise<void>
}

export interface DesktopWindow {
  getByRole(role: string, options?: { name?: string }): DesktopLocator
  getByText(text: string): DesktopLocator
  getByLabel(text: string): DesktopLocator
  type(text: string): Promise<void>
  press(key: string): Promise<void>
  menu(menu: string, item: string): Promise<void>
  comment(target: string, text: string): Promise<Record<string, unknown>>
}

export interface Desktop {
  window(app: string, title?: string): DesktopWindow
}

export interface TestInfo {
  title: string
  file: string
  titlePath: string[]
  project: { name: string }
  workerIndex: number
  parallelIndex: number
  retry: number
  timeout: number
  annotations: { type: string; description?: string }[]
  skip(condition?: boolean, description?: string): void
  fixme(condition?: boolean, description?: string): void
  fail(condition?: boolean, description?: string): void
  slow(condition?: boolean, description?: string): void
  setTimeout(timeout: number): void
  attach(name: string, options: { body: string; contentType?: string }): Promise<void>
}

export interface PlaywrightTestArgs {
  page: Page
  context: BrowserContext
  request: APIRequestContext
  desktop: Desktop
}

export interface PlaywrightTestOptions {
  baseURL: string | undefined
}

export interface UseOptions {
  baseURL?: string
  viewport?: ViewportSize
  screen?: ViewportSize
  userAgent?: string
  locale?: string
  timezoneId?: string
  geolocation?: Geolocation
  permissions?: string[]
  offline?: boolean
  httpCredentials?: HTTPCredentials
  extraHTTPHeaders?: { [key: string]: string }
  javaScriptEnabled?: boolean
  isMobile?: boolean
  hasTouch?: boolean
  deviceScaleFactor?: number
  colorScheme?: 'light' | 'dark'
  reducedMotion?: 'reduce' | 'no-preference'
  forcedColors?: 'active' | 'none'
  storageState?: string | StorageState
  defaultBrowserType?: 'chromium' | 'firefox' | 'webkit'
}

export type TestDetails = { tag?: string | string[]; annotation?: { type: string; description?: string } | { type: string; description?: string }[] }

type Fixtures<T extends object, W extends object, PT extends object, PW extends object> = {
  [K in keyof PW]?:
    | PW[K]
    | ((args: W & PW, use: (r: PW[K]) => Promise<void>, workerInfo: TestInfo) => any)
    | [PW[K] | ((args: W & PW, use: (r: PW[K]) => Promise<void>, workerInfo: TestInfo) => any), { scope: 'worker'; auto?: boolean; option?: boolean; timeout?: number }]
} & {
  [K in keyof PT]?:
    | PT[K]
    | ((args: T & W & PT & PW, use: (r: PT[K]) => Promise<void>, testInfo: TestInfo) => any)
    | [PT[K] | ((args: T & W & PT & PW, use: (r: PT[K]) => Promise<void>, testInfo: TestInfo) => any), { scope?: 'test'; auto?: boolean; option?: boolean; timeout?: number }]
} & {
  [K in Exclude<keyof W, keyof PW | keyof PT>]?:
    | [(args: Record<string, never>, use: (r: W[K]) => Promise<void>, workerInfo: TestInfo) => any, { scope: 'worker'; auto?: boolean; option?: boolean; timeout?: number }]
    | ((args: Record<string, never>, use: (r: W[K]) => Promise<void>, workerInfo: TestInfo) => any)
} & {
  [K in Exclude<keyof T, keyof PW | keyof PT>]?:
    | [(args: T & W & PT & PW, use: (r: T[K]) => Promise<void>, testInfo: TestInfo) => any, { scope?: 'test'; auto?: boolean; option?: boolean; timeout?: number }]
    | ((args: T & W & PT & PW, use: (r: T[K]) => Promise<void>, testInfo: TestInfo) => any)
}

export interface TestType<TestArgs extends object, WorkerArgs extends object> {
  (title: string, body: (args: TestArgs & WorkerArgs, testInfo: TestInfo) => Promise<void> | void): void
  (title: string, details: TestDetails, body: (args: TestArgs & WorkerArgs, testInfo: TestInfo) => Promise<void> | void): void
  only: TestType<TestArgs, WorkerArgs>
  describe: {
    (title: string, callback: () => void): void
    (callback: () => void): void
    only(title: string, callback: () => void): void
    skip(title: string, callback: () => void): void
    fixme(title: string, callback: () => void): void
    serial: { (title: string, callback: () => void): void }
    parallel: { (title: string, callback: () => void): void }
    configure(options: { mode?: 'default' | 'parallel' | 'serial'; timeout?: number }): void
  }
  skip(title: string, body: (args: TestArgs & WorkerArgs, testInfo: TestInfo) => Promise<void> | void): void
  skip(condition?: boolean, description?: string): void
  fixme(title: string, body: (args: TestArgs & WorkerArgs, testInfo: TestInfo) => Promise<void> | void): void
  fixme(condition?: boolean, description?: string): void
  fail(title: string, body: (args: TestArgs & WorkerArgs, testInfo: TestInfo) => Promise<void> | void): void
  fail(condition?: boolean, description?: string): void
  slow(condition?: boolean, description?: string): void
  setTimeout(timeout: number): void
  beforeEach(inner: (args: TestArgs & WorkerArgs, testInfo: TestInfo) => Promise<any> | any): void
  afterEach(inner: (args: TestArgs & WorkerArgs, testInfo: TestInfo) => Promise<any> | any): void
  beforeAll(inner: (args: WorkerArgs, testInfo: TestInfo) => Promise<any> | any): void
  afterAll(inner: (args: WorkerArgs, testInfo: TestInfo) => Promise<any> | any): void
  use(fixtures: UseOptions & { [key: string]: unknown }): void
  step<T>(title: string, body: () => T | Promise<T>): Promise<T>
  info(): TestInfo
  extend<T extends object, W extends object = object>(fixtures: Fixtures<T, W, TestArgs, WorkerArgs>): TestType<TestArgs & T, WorkerArgs & W>
}

export const test: TestType<PlaywrightTestArgs & PlaywrightTestOptions, object>

interface LocatorAssertions {
  toBeAttached(options?: { attached?: boolean; timeout?: number }): Promise<void>
  toBeChecked(options?: { checked?: boolean; indeterminate?: boolean; timeout?: number }): Promise<void>
  toBeEmpty(options?: { timeout?: number }): Promise<void>
  toBeInViewport(options?: { ratio?: number; timeout?: number }): Promise<void>
  toContainClass(expected: string, options?: { timeout?: number }): Promise<void>
  toHaveAccessibleDescription(description: Pattern, options?: { ignoreCase?: boolean; timeout?: number }): Promise<void>
  toHaveAccessibleName(name: Pattern, options?: { ignoreCase?: boolean; timeout?: number }): Promise<void>
  toHaveJSProperty(name: string, value: unknown, options?: { timeout?: number }): Promise<void>
  toHaveRole(role: string, options?: { timeout?: number }): Promise<void>
  toHaveValues(values: Pattern[], options?: { timeout?: number }): Promise<void>
  toMatchAriaSnapshot(expected: string, options?: { timeout?: number }): Promise<void>
  toBeDisabled(options?: { timeout?: number }): Promise<void>
  toBeEditable(options?: { timeout?: number }): Promise<void>
  toBeEnabled(options?: { enabled?: boolean; timeout?: number }): Promise<void>
  toBeFocused(options?: { timeout?: number }): Promise<void>
  toBeHidden(options?: { timeout?: number }): Promise<void>
  toBeVisible(options?: { visible?: boolean; timeout?: number }): Promise<void>
  toContainText(expected: Pattern | Pattern[], options?: { ignoreCase?: boolean; timeout?: number; useInnerText?: boolean }): Promise<void>
  toHaveAttribute(name: string, value: Pattern, options?: { ignoreCase?: boolean; timeout?: number }): Promise<void>
  toHaveAttribute(name: string, options?: { timeout?: number }): Promise<void>
  toHaveClass(expected: Pattern, options?: { timeout?: number }): Promise<void>
  toHaveCount(count: number, options?: { timeout?: number }): Promise<void>
  toHaveCSS(name: string, value: Pattern, options?: { timeout?: number }): Promise<void>
  toHaveId(id: Pattern, options?: { timeout?: number }): Promise<void>
  toHaveScreenshot(name: string, options?: ScreenshotAssertionOptions): Promise<void>
  toHaveText(expected: Pattern | Pattern[], options?: { ignoreCase?: boolean; timeout?: number; useInnerText?: boolean }): Promise<void>
  toHaveValue(value: Pattern, options?: { timeout?: number }): Promise<void>
}

interface ScreenshotAssertionOptions {
  animations?: 'disabled' | 'allow'
  mask?: Locator[]
  maxDiffPixelRatio?: number
  maxDiffPixels?: number
  threshold?: number
  timeout?: number
}

interface PageAssertions {
  toHaveScreenshot(name: string, options?: ScreenshotAssertionOptions): Promise<void>
  toHaveTitle(titleOrRegExp: Pattern, options?: { timeout?: number }): Promise<void>
  toHaveURL(urlOrRegExp: Pattern, options?: { ignoreCase?: boolean; timeout?: number }): Promise<void>
  toMatchAriaSnapshot(expected: string, options?: { timeout?: number }): Promise<void>
}

interface DesktopAssertions {
  toBeAttached(options?: { timeout?: number }): Promise<void>
  toBeDisabled(options?: { timeout?: number }): Promise<void>
  toBeEnabled(options?: { timeout?: number }): Promise<void>
  toBeHidden(options?: { timeout?: number }): Promise<void>
  toBeVisible(options?: { timeout?: number }): Promise<void>
  toContainText(expected: Pattern, options?: { timeout?: number }): Promise<void>
  toHaveText(expected: Pattern, options?: { timeout?: number }): Promise<void>
}

interface ResponseAssertions {
  toBeOK(): Promise<void>
}

interface GenericAssertions<R> {
  toBe(expected: unknown): R
  toEqual(expected: unknown): R
  toStrictEqual(expected: unknown): R
  toBeTruthy(): R
  toBeFalsy(): R
  toBeNull(): R
  toBeUndefined(): R
  toBeDefined(): R
  toBeNaN(): R
  toBeGreaterThan(expected: number): R
  toBeGreaterThanOrEqual(expected: number): R
  toBeLessThan(expected: number): R
  toBeLessThanOrEqual(expected: number): R
  toBeCloseTo(expected: number, digits?: number): R
  toBeInstanceOf(expected: Function): R
  toContain(expected: unknown): R
  toContainEqual(expected: unknown): R
  toHaveLength(expected: number): R
  toMatch(expected: string | RegExp): R
  toMatchObject(expected: object): R
  toHaveProperty(path: string | string[], value?: unknown): R
  toThrow(expected?: string | RegExp | Function | Error): R
  toThrowError(expected?: string | RegExp | Function | Error): R
}

interface AsymmetricMatcher {
  asymmetricMatch(other: unknown): boolean
}

type Negatable<M> = M & { not: M }

type Assertions<T, R = void> = 0 extends 1 & T
  ? Negatable<GenericAssertions<R>>
  : T extends Locator
    ? Negatable<LocatorAssertions>
    : T extends Page
      ? Negatable<PageAssertions>
      : T extends DesktopLocator
        ? Negatable<DesktopAssertions>
        : T extends Response | APIResponse
          ? Negatable<ResponseAssertions>
          : T extends () => unknown
            ? { toPass(options?: { timeout?: number; intervals?: number[] }): Promise<void> }
            : T extends PromiseLike<unknown>
              ? Negatable<GenericAssertions<R>> & { resolves: Negatable<GenericAssertions<Promise<void>>>; rejects: Negatable<GenericAssertions<Promise<void>>> }
              : Negatable<GenericAssertions<R>>

export interface Expect {
  <T>(subject: T, message?: string): Assertions<T>
  soft: Expect
  poll<T>(probe: () => T | Promise<T>, options?: { timeout?: number; intervals?: number[]; message?: string }): Negatable<GenericAssertions<Promise<void>>>
  any(classType: unknown): AsymmetricMatcher
  anything(): AsymmetricMatcher
  arrayContaining(sample: unknown[]): AsymmetricMatcher
  objectContaining(sample: Record<string, unknown>): AsymmetricMatcher
  stringContaining(sample: string): AsymmetricMatcher
  stringMatching(sample: string | RegExp): AsymmetricMatcher
  closeTo(sample: number, precision?: number): AsymmetricMatcher
}

export const expect: Expect

export interface FilePayload {
  name: string
  mimeType: string
  buffer: Uint8Array
}

export interface PlaywrightTestProject {
  name?: string
  testDir?: string
  testMatch?: string | RegExp | (string | RegExp)[]
  testIgnore?: string | RegExp | (string | RegExp)[]
  dependencies?: string[]
  retries?: number
  timeout?: number
  expect?: { timeout?: number }
  use?: UseOptions & { [key: string]: unknown }
}

export interface PlaywrightTestConfig extends PlaywrightTestProject {
  projects?: PlaywrightTestProject[]
  globalSetup?: string | string[]
  globalTeardown?: string | string[]
  webServer?: TestConfigWebServer | TestConfigWebServer[]
}

export interface TestConfigWebServer {
  command: string
  url?: string
  port?: number
  reuseExistingServer?: boolean
  env?: { [key: string]: string }
  cwd?: string
  timeout?: number
}

export interface DeviceDescriptor {
  userAgent: string
  screen?: ViewportSize
  viewport: ViewportSize
  deviceScaleFactor: number
  isMobile: boolean
  hasTouch: boolean
  defaultBrowserType: 'chromium' | 'firefox' | 'webkit'
}

export function defineConfig<T extends PlaywrightTestConfig>(config: T): T
export const devices: { [name: string]: DeviceDescriptor }

export function fileURLToPath(url: string | URL): string
export function pathToFileURL(path: string): URL

export default test

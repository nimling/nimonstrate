import { beforeEach, describe, expect as check, it } from 'vitest'
import { Desktop } from '../src/client/desktop'
import { expect, softFailures } from '../src/client/expect'
import { Locator } from '../src/client/locator'
import { APIRequestContext, Page } from '../src/client/page'
import { connect, use } from '../src/client/rpc'
import { close, defineConfig, devices, fixtureNames, list, run, test } from '../src/client/test'

interface Sent {
  guid: string
  method: string
  params: any
}

let sent: Sent[] = []
let answers: Record<string, (params: any) => unknown> = {}

beforeEach(() => {
  sent = []
  answers = {}
  use(async (guid, method, params) => {
    sent.push({ guid, method, params })
    const answer = answers[method]
    if (answer) return answer(params)
    return {}
  })
})

const last = () => sent[sent.length - 1]

describe('locators', () => {
  const page = new Page(() => 'http://app.test')

  it('build the target grammar the engine reads', () => {
    check(page.getByRole('button', { name: 'Save', exact: true, disabled: false }).target).toBe('role=button[name="Save"][exact][disabled=false]')
    check(page.getByRole('heading', { name: 'It\'s "x"', level: 2 }).target).toBe(`role=heading[name='It's "x"'][level=2]`)
    check(page.getByText('Apply').target).toBe('text="Apply"i')
    check(page.getByText('Apply', { exact: true }).target).toBe('text="Apply"')
    check(page.getByText(/^Ap/i).target).toBe('text=/^Ap/i')
    check(page.getByLabel('Email').target).toBe('label="Email"i')
    check(page.getByTestId('search').target).toBe('testid="search"')
    check(page.locator('nav').getByRole('link', { name: 'Pages' }).first().target).toBe('css=nav >> role=link[name="Pages"] >> first')
    check(page.locator('li.row').filter({ hasText: 'Alerts', visible: true }).nth(2).target).toBe('css=li.row >> has-text=Alerts >> visible=true >> nth=2')
    check(page.locator('//main//h2').target).toBe('xpath=//main//h2')
    check(page.locator('li', { has: page.getByText('x', { exact: true }) }).target).toBe('css=li >> has=text="x"')
  })

  it('fail with the name of what the engine cannot do', () => {
    check(() => page.locator('a').and(page.locator('b'))).toThrow('locator.and is not supported by nimon')
    check(() => page.getByRole('button', { name: /sa.e/ })).toThrow('getByRole name as a RegExp is not supported by nimon')
    check(() => page.getByRole('button', { colour: 'red' } as never)).toThrow('getByRole option colour is not supported by nimon')
  })

  it('send an action as one op with the target and the timeout', async () => {
    await page.getByRole('button', { name: 'Go' }).click({ button: 'right', timeout: 1500 })
    check(last()).toEqual({ guid: 'page', method: 'click', params: { target: 'role=button[name="Go"]', button: 'right', count: undefined, timeout: '1500ms' } })
    await page.getByLabel('Email').fill('a@b.c')
    check(last().method).toBe('fill')
    check(last().params.value).toBe('a@b.c')
    await check(page.locator('a').click({ colour: 'red' } as never)).rejects.toThrow('click option colour is not supported by nimon')
  })

  it('sends Playwright\'s action options and the actions the daemon owns', async () => {
    const save = page.getByRole('button', { name: 'Save' })
    await save.click({ modifiers: ['Shift', 'ControlOrMeta'], position: { x: 4, y: 2 }, clickCount: 3, delay: 50, force: true, trial: true })
    check(last().params).toMatchObject({ target: 'role=button[name="Save"]', modifiers: ['Shift', 'ControlOrMeta'], position: { x: 4, y: 2 }, count: 3, delay: '50ms', force: true, trial: true })
    await save.tap({ position: { x: 1, y: 1 } })
    check(last()).toMatchObject({ method: 'tap', params: { position: { x: 1, y: 1 } } })
    await save.focus()
    check(last()).toMatchObject({ method: 'focus', params: { target: 'role=button[name="Save"]' } })
    await save.blur()
    check(last().method).toBe('blur')
    await save.dispatchEvent('click', { detail: 2 })
    check(last()).toMatchObject({ method: 'dispatch', params: { type: 'click', init: '{"detail":2}' } })
    answers.select = () => ({ selected: ['s', 'l'] })
    check(await page.getByLabel('Sizes').selectOption(['s', { label: 'Large' }, { index: 2 }])).toEqual(['s', 'l'])
    check(last().params.options).toEqual([{ valueOrLabel: 's' }, { label: 'Large' }, { index: 2 }])
    await page.getByLabel('Avatar').setInputFiles([{ name: 'a.png', mimeType: 'image/png', buffer: new Uint8Array([0x89, 0x50, 0x4e, 0x47]) }, 'b.png'])
    check(last().params).toMatchObject({ files: ['b.png'], payloads: [{ name: 'a.png', mimeType: 'image/png', buffer: 'iVBORw==' }] })
    await page.keyboard.down('Shift')
    check(last()).toMatchObject({ method: 'keyboard', params: { action: 'down', key: 'Shift' } })
    await page.keyboard.up('Shift')
    check(last().params.action).toBe('up')
    await page.mouse.move(10, 20, { steps: 5 })
    check(last()).toMatchObject({ method: 'mouse', params: { action: 'move', x: 10, y: 20, steps: 5 } })
    await page.mouse.down({ button: 'right' })
    check(last().params).toMatchObject({ action: 'down', button: 'right' })
    await page.mouse.up()
    await page.mouse.wheel(0, 300)
    check(last().params).toMatchObject({ action: 'wheel', dx: 0, dy: 300 })
  })

  it('enter a frame through enter-frame', () => {
    check(page.frameLocator('#pay').getByRole('button', { name: 'Pay' }).target).toBe('css=#pay >> enter-frame >> role=button[name="Pay"]')
    check(page.locator('iframe').first().contentFrame().locator('input').target).toBe('css=iframe >> first >> enter-frame >> css=input')
    check(page.frameLocator('#outer').frameLocator('#inner').getByText('Hi').target).toBe('css=#outer >> enter-frame >> css=#inner >> enter-frame >> text="Hi"i')
    check(page.frameLocator('iframe').nth(1).owner().target).toBe('css=iframe >> nth=1')
    check(page.locator('iframe >> internal:control=enter-frame >> h1').target).toBe('css=iframe >> enter-frame >> css=h1')
  })

  it('reads the aria snapshot', async () => {
    answers.aria = () => '- heading "Shop" [level=1]'
    check(await page.locator('main').ariaSnapshot()).toBe('- heading "Shop" [level=1]')
    check(last()).toMatchObject({ method: 'aria', params: { target: 'css=main' } })
  })

  it('read through eval on the element and count through expect', async () => {
    answers.eval = () => 'Tea'
    answers.expect = () => ({ actual: '3 matches' })
    check(await page.locator('li').first().textContent()).toBe('Tea')
    check(last().params.target).toBe('css=li >> first')
    check(await page.locator('li').count()).toBe(3)
    check((await page.locator('li').all()).map((one) => one.target)).toEqual(['css=li >> nth=0', 'css=li >> nth=1', 'css=li >> nth=2'])
  })
})

describe('expect', () => {
  const page = new Page(() => 'http://app.test')
  const row = page.locator('li')

  it('runs locator matchers on the retried expect op', async () => {
    await expect(row).toBeVisible()
    check(last().params).toMatchObject({ target: 'css=li', kind: 'visible', not: false })
    await expect(row).not.toBeEnabled({ timeout: 900 })
    check(last().params).toMatchObject({ kind: 'enabled', not: true, timeout: '900ms' })
    await expect(row).toBeEnabled({ enabled: false })
    check(last().params.kind).toBe('disabled')
    await expect(row).toHaveText('Tea')
    check(last().params).toMatchObject({ kind: 'text', arg: 'Tea' })
    await expect(row).toHaveText(/te/i)
    check(last().params).toMatchObject({ kind: 'text', arg: '/te/i' })
    await expect(row).toHaveText(['Tea', /milk/], { ignoreCase: true, useInnerText: true })
    check(last().params).toMatchObject({ kind: 'text', arg: '["Tea","/milk/"]', ignoreCase: true, useInnerText: true })
    await expect(row).toContainText('ea')
    check(last().params).toMatchObject({ kind: 'contain-text', arg: 'ea' })
    await expect(row).toBeChecked({ indeterminate: true })
    check(last().params).toMatchObject({ kind: 'checked', arg: 'indeterminate' })
    await expect(row).toBeEmpty()
    check(last().params.kind).toBe('empty')
    await expect(row).toBeInViewport({ ratio: 0.5 })
    check(last().params).toMatchObject({ kind: 'in-viewport', arg: '0.5' })
    await expect(row).toHaveRole('listitem')
    check(last().params).toMatchObject({ kind: 'role', arg: 'listitem' })
    await expect(row).toHaveAccessibleName(/tea/i)
    check(last().params).toMatchObject({ kind: 'accessible-name', arg: '/tea/i' })
    await expect(row).toHaveAccessibleDescription('Hot')
    check(last().params).toMatchObject({ kind: 'accessible-description', arg: 'Hot' })
    await expect(row).toHaveJSProperty('dataset', { state: 'open' })
    check(last().params).toMatchObject({ kind: 'js-property', arg: 'dataset={"state":"open"}' })
    await expect(row).toHaveValues(['s', /l/])
    check(last().params).toMatchObject({ kind: 'values', arg: '["s","/l/"]' })
    await expect(row).toHaveId('first')
    check(last().params).toMatchObject({ kind: 'id', arg: 'first' })
    await expect(row).toContainClass('row active')
    check(last().params).toMatchObject({ kind: 'contain-class', arg: 'row active' })
    await expect(row).toMatchAriaSnapshot('- listitem: Tea')
    check(last().params).toMatchObject({ kind: 'aria', arg: '- listitem: Tea' })
    await expect(row).toHaveScreenshot('row.png', { mask: [page.locator('img')], maxDiffPixels: 3, threshold: 0.1, animations: 'disabled' })
    check(last().params).toMatchObject({ kind: 'screenshot', arg: 'row', mask: ['css=img'], maxDiffPixels: 3, threshold: 0.1, animations: 'disabled' })
    await expect(row).toHaveCount(2)
    check(last().params).toMatchObject({ kind: 'count', arg: '=2' })
    await expect(row).toHaveAttribute('href', '/x')
    check(last().params).toMatchObject({ kind: 'attr', arg: 'href=/x' })
    await expect(row).toBeAttached({ attached: false })
    check(last().params).toMatchObject({ kind: 'count', arg: '=0' })
  })

  it('anchors the page matchers and resolves them against the base', async () => {
    await expect(page).toHaveURL('/pages')
    check(last().params).toMatchObject({ target: 'page', kind: 'url', arg: 'http://app.test/pages' })
    await expect(page).toHaveURL(/pages/, { ignoreCase: true })
    check(last().params).toMatchObject({ arg: '/pages/', ignoreCase: true })
    await expect(page).toHaveTitle('Shop')
    check(last().params).toMatchObject({ kind: 'title', arg: 'Shop' })
    await expect(page).toMatchAriaSnapshot('- heading "Shop"')
    check(last().params).toMatchObject({ target: 'page', kind: 'aria' })
  })

  it('carries a failure of the engine and names what it cannot match', async () => {
    answers.expect = () => {
      throw new Error('expect css=li does not hold: not on the page')
    }
    await check(expect(row).toBeVisible()).rejects.toThrow('not on the page')
    answers.expect = () => ({})
    await check(expect(row).toBeSorted()).rejects.toThrow('expect(locator).toBeSorted is not supported by nimon')
    await check(expect(row).toContainClass(['a', 'b'] as never)).rejects.toThrow('toContainClass with an array is not supported by nimon')
  })

  it('compares values, softly, by polling and with toPass', async () => {
    await expect({ a: [1, 2] }).toEqual({ a: [1, 2] })
    await expect(1).not.toBe(2)
    await expect('hello').toMatch(/ell/)
    check(() => expect(1, 'the count').toBe(2)).toThrow('the count\nexpected 1 toBe 2')
    check(() => expect([1, 2]).toHaveLength(3)).toThrow('expected [1,2] toHaveLength 3')
    expect.soft(1).toBe(2)
    check(softFailures.at(-1)?.message).toBe('expected 1 toBe 2')
    expect({ id: 7, name: 'Tea', tags: ['hot'] }).toEqual({ id: expect.any(Number), name: expect.stringMatching(/^T/), tags: expect.arrayContaining(['hot']) })
    expect({ a: { b: 1 } }).toMatchObject({ a: expect.objectContaining({ b: 1 }) })
    expect(0.1 + 0.2).toEqual(expect.closeTo(0.3, 5))
    expect(() => {
      throw new TypeError('bad input')
    }).toThrow(/bad/)
    expect(() => undefined).not.toThrow()
    await expect(Promise.resolve(3)).resolves.toBe(3)
    await expect(Promise.reject(new Error('gone'))).rejects.toThrow('gone')
    await check(expect(Promise.resolve(3)).rejects.toThrow('gone')).rejects.toThrow('expected a rejection, the promise resolved to 3')
    let tries = 0
    await expect.poll(() => ++tries, { timeout: 2000, intervals: [5] }).toBeGreaterThan(3)
    check(tries).toBeGreaterThan(3)
    let calls = 0
    await expect(async () => {
      if (++calls < 3) throw new Error('not yet')
    }).toPass({ timeout: 2000, intervals: [5] })
    check(calls).toBe(3)
  })
})

describe('page', () => {
  it('goes to a url against its base and keeps the url the daemon last reported', async () => {
    const page = new Page(() => 'http://app.test')
    await page.goto('/cart')
    check(last().params).toEqual({ target: 'http://app.test/cart' })
    await page.reload()
    check(last().params).toEqual({ target: '', history: 'reload' })
  })

  it('waits for a response by pattern on the server and by predicate on the log', async () => {
    const page = new Page(() => '')
    answers['network.wait'] = () => ({ method: 'GET', url: 'http://app.test/api/items', status: '200 OK', response_body: [{ name: 'Tea' }] })
    const waited = await page.waitForResponse(/api\/items/, { timeout: 800 })
    check(last().params).toMatchObject({ url: '/api\\/items/', request: false, timeout: '800ms' })
    check(waited.ok()).toBe(true)
    check(await waited.json()).toEqual([{ name: 'Tea' }])

    const now = new Date().toISOString()
    answers.network = () => [
      { at: new Date(Date.now() - 60000).toISOString(), method: 'GET', url: 'http://app.test/old', status: 200, response_body: '{}' },
      { at: now, method: 'POST', url: 'http://app.test/api/items', status: 201, response_body: '{"id":3}', request_body: '{"name":"Milk"}' },
    ]
    const posted = await page.waitForResponse((response) => response.request().method() === 'POST', { timeout: 1000 })
    check(posted.status()).toBe(201)
    check(await posted.json()).toEqual({ id: 3 })
    check(posted.request().postDataJSON()).toEqual({ name: 'Milk' })
    await check(page.waitForResponse(() => false, { timeout: 120 })).rejects.toThrow('waitForResponse timed out after 120ms')
  })

  it('runs a function in the page with its argument and refuses an event it cannot see', async () => {
    const page = new Page(() => '')
    await page.evaluate((n: number) => n + 1, 2)
    check(last().params.expression).toContain('(2)')
    check(() => page.on('popup' as never, () => undefined)).toThrow("page.on('popup') is not supported by nimon")
  })
})

describe('request', () => {
  it('sends over the request op against the base with json bodies', async () => {
    answers.request = () => ({ method: 'POST', url: 'http://app.test/api/items', status: 201, status_text: 'Created', response_body: { id: 3 } })
    const request = new APIRequestContext(() => 'http://app.test')
    const created = await request.post('/api/items', { data: { name: 'Milk' }, params: { a: 1 }, headers: { 'x-tenant': 'acme' } })
    check(last().params).toMatchObject({ method: 'POST', url: 'http://app.test/api/items?a=1', data: '{"name":"Milk"}', headers: { 'x-tenant': 'acme' } })
    check(created.status()).toBe(201)
    check(created.statusText()).toBe('Created')
    check(await created.json()).toEqual({ id: 3 })
    await check(request.post('/x', { data: 'not json' })).rejects.toThrow('a request body that is not json is not supported by nimon')
    answers.request = () => ({ method: 'GET', url: 'http://app.test/x', status: 500, response_body: null })
    await check(request.get('/x', { failOnStatusCode: true })).rejects.toThrow('answered 500')
  })
})

describe('desktop', () => {
  it('maps a window locator onto the desktop ops and its matchers onto the retried expect', async () => {
    const window = new Desktop().window('Calculator', 'Calc')
    await window.getByRole('button', { name: '5' }).click()
    check(last()).toEqual({ guid: 'page', method: 'desktop.click', params: { app: 'Calculator', window: 'Calc', target: 'button:5', timeout: '5000ms' } })
    await window.getByText('Hello').fill('typed')
    check(last().method).toBe('desktop.type')
    await window.press('Meta+Shift+K')
    check(last()).toEqual({ guid: 'page', method: 'desktop.press', params: { app: 'Calculator', window: 'Calc', keys: 'Meta+Shift+K' } })
    await expect(window.getByLabel('Display')).toHaveText('25')
    check(last()).toMatchObject({ method: 'desktop.expect', params: { target: 'Display', text: '25', exact: true, not: false } })
    await expect(window.getByLabel('Display')).toContainText(/2\d/)
    check(last().params).toMatchObject({ text: '/2\\d/', not: false })
    check(last().params.exact).toBeUndefined()
    await expect(window.getByRole('button', { name: 'AC' })).toBeDisabled()
    check(last().params).toMatchObject({ enabled: true, not: true })
    await window.menu('File', 'New')
    check(last().method).toBe('desktop.menu')
  })

  it('sends a comment on the window and on the page through the one comment op', async () => {
    await new Desktop().window('Calculator', 'Calc').comment('button:5', 'the key is too small')
    check(last()).toEqual({ guid: 'page', method: 'comment', params: { app: 'Calculator', window: 'Calc', target: 'button:5', text: 'the key is too small' } })
    await new Page(() => 'http://app.test').comment('@120,40', 'misaligned')
    check(last()).toEqual({ guid: 'page', method: 'comment', params: { target: '@120,40', text: 'misaligned' } })
  })
})

describe('the runner', () => {
  const base = test.extend({
    order: async ({}, use: (value: string[]) => Promise<void>) => {
      const log: string[] = []
      await use(log)
      log.push('order down')
      ran.push(...log)
    },
    account: async ({ order }: { order: string[] }, use: (value: { name: string }) => Promise<void>) => {
      order.push('account up')
      await use({ name: 'ada' })
      order.push('account down')
    },
    seat: [
      async ({}, use: (value: number) => Promise<void>) => {
        lifecycle.push('seat up')
        await use(lifecycle.length)
        lifecycle.push('seat down')
      },
      { scope: 'worker' },
    ],
  })
  const ran: string[] = []
  const lifecycle: string[] = []

  base.describe('cart', () => {
    base.use({ baseURL: 'http://app.test' })
    base.beforeAll(async ({ seat }: { seat: number }) => {
      lifecycle.push(`before all ${seat}`)
    })
    base.afterAll(async () => {
      lifecycle.push('after all')
    })
    base.beforeEach(async ({ order }: { order: string[] }) => {
      order.push('before each')
    })
    base('adds a thing', async ({ account, order, baseURL }: { account: { name: string }; order: string[]; baseURL: string }) => {
      order.push(`test ${account.name} ${baseURL}`)
    })
    base('fails', async () => {
      throw new Error('broke')
    })
    base.skip('is parked', async () => undefined)
    base('skips itself', async () => {
      base.skip(true, 'not here')
    })
    base('times out', async () => {
      base.setTimeout(30)
      await new Promise(() => undefined)
    })
    base('is expected to fail', async () => {
      base.fail()
      throw new Error('known')
    })
    base.describe.serial('steps', () => {
      base.beforeAll(async ({ page }: { page: unknown }) => void page)
      base('first', async () => undefined)
      base('second', async () => undefined)
    })
    base('uses the seat', async ({ seat }: { seat: number }) => {
      lifecycle.push(`seat ${seat}`)
    })
  })

  it('reads the fixtures a function asks for from its destructuring', () => {
    check(fixtureNames(async ({ page, request: api, other = 1 }: any, use: any) => use(page))).toEqual(['page', 'request', 'other'])
    check(fixtureNames(async () => undefined)).toEqual([])
  })

  it('lists every test with its path, skip flag and serial group', () => {
    const listed = list().tests
    check(listed.map((one) => one.titlePath.join(' > '))).toEqual(['cart > adds a thing', 'cart > fails', 'cart > is parked', 'cart > skips itself', 'cart > times out', 'cart > is expected to fail', 'cart > steps > first', 'cart > steps > second', 'cart > uses the seat'])
    check(listed.map((one) => one.skip)).toEqual([false, false, true, false, false, false, false, false, false])
    check(listed.map((one) => one.group)).toEqual([...Array(6).fill('file'), 'serial cart › steps', 'serial cart › steps', 'file'])
    check(listed.map((one) => one.serial)).toEqual([false, false, false, false, false, false, true, true, false])
  })

  it('runs hooks, resolves fixtures in order and tears them down after the test', async () => {
    const result = await run(0)
    check(result.status).toBe('passed')
    check(ran).toEqual(['before each', 'account up', 'test ada http://app.test', 'account down', 'order down'])
    check(lifecycle).toEqual(['seat up', 'before all 1'])
  })

  it('reports a failure, a skip, a timeout and an expected failure', async () => {
    check(await run(1)).toMatchObject({ status: 'failed', error: 'broke' })
    check(await run(2)).toMatchObject({ status: 'skipped' })
    check(await run(3)).toMatchObject({ status: 'skipped' })
    check(await run(4)).toMatchObject({ status: 'failed', error: 'Test timeout of 30ms exceeded.' })
    check(await run(5)).toMatchObject({ status: 'passed' })
  })

  it('runs before all once per file, shares worker fixtures and runs after all when the runner closes', async () => {
    check(await run(8)).toMatchObject({ status: 'passed' })
    check(lifecycle).toEqual(['seat up', 'before all 1', 'seat 1'])
    check(await run(6)).toMatchObject({ status: 'failed', error: '"context" and "page" fixtures are not supported in "beforeAll" since they are created on a per-test basis.' })
    check(await close()).toEqual({})
    check(lifecycle.slice(-2)).toEqual(['after all', 'seat down'])
    lifecycle.length = 0
    check(await run(8)).toMatchObject({ status: 'passed' })
    check(lifecycle).toEqual(['seat up', 'before all 1', 'seat 1'])
    await close()
  })

  it('refuses an option it does not know', () => {
    check(() => test.use({ locale: 'nb' } as never)).toThrow('test.use option locale is not supported by nimon')
  })
})

describe('the channel', () => {
  it('sends requests as id, guid, method and params and settles on id', async () => {
    const written: any[] = []
    class Socket {
      onopen?: () => void
      onmessage?: (event: { data: string }) => void
      onclose?: () => void
      onerror?: () => void
      constructor(readonly url: string) {
        queueMicrotask(() => this.onopen?.())
      }
      send(data: string) {
        const message = JSON.parse(data)
        written.push(message)
        queueMicrotask(() =>
          this.onmessage?.({ data: JSON.stringify(message.method === 'bad' ? { id: message.id, error: 'no way' } : { id: message.id, result: { ok: true }, url: 'http://app.test/x' }) }),
        )
      }
    }
    await connect('ws://127.0.0.1:1/channel?token=t', Socket as never)
    const { call, send } = await import('../src/client/rpc')
    check(await call('click', { target: 'css=a' })).toEqual({ ok: true })
    check(written[0]).toEqual({ id: 1, guid: 'page', method: 'click', params: { target: 'css=a' } })
    await check(send('page', 'bad')).rejects.toThrow('no way')
    await send('runner', 'done', { status: 'passed' })
    check(written[2]).toEqual({ id: 3, guid: 'runner', method: 'done', params: { status: 'passed' } })
    const { state } = await import('../src/client/rpc')
    check(state.url).toBe('http://app.test/x')
  })
})

describe('locator as a value', () => {
  it('is an instance the matchers recognise', () => {
    check(new Locator('css=a')).toBeInstanceOf(Locator)
  })
})

describe('server events', () => {
  it('reach the listener when a message carries a method and no id', async () => {
    const heard: unknown[] = []
    let socket!: { onmessage?: (event: { data: string }) => void }
    class Socket {
      onopen?: () => void
      onmessage?: (event: { data: string }) => void
      constructor() {
        socket = this
        queueMicrotask(() => this.onopen?.())
      }
      send() {}
    }
    await connect('ws://127.0.0.1:1/channel?token=t', Socket as never, (method, params) => heard.push([method, params]))
    socket.onmessage?.({ data: JSON.stringify({ guid: 'runner', method: 'run', params: { test: 2 } }) })
    check(heard).toEqual([['run', { test: 2 }]])
  })
})

describe('playwright parity for the portal', () => {
  it('lets an override of a built-in fixture build on the base one, with the run settings, file and attach', async () => {
    const order: string[] = []
    let seenInfo: any
    const wrapped = test.extend({
      page: async ({ page }: { page: Page }, use: (page: Page) => Promise<void>, info: any) => {
        order.push(`wrap ${page instanceof Page} ${info.file}`)
        await use(page)
        order.push('unwrap')
      },
    })
    wrapped('uses the wrapped page', async ({ page, baseURL }: { page: Page; baseURL: string }, info: any) => {
      seenInfo = info
      order.push(`test ${page instanceof Page} ${baseURL} ${info.project.name} ${info.timeout}`)
      await info.attach('api-coverage', { body: '<p>ok</p>', contentType: 'text/html' })
    })
    const index = list().tests.find((one) => one.title === 'uses the wrapped page')!.index
    const result = await run(index, { project: 'chromium', use: { baseURL: 'http://localhost:4201', viewport: { width: 1280, height: 720 }, trace: 'retain-on-failure' }, timeout: 90000, expect: 15000 })
    check(result.status).toBe('passed')
    check(order[0]).toMatch(/^wrap true \//)
    check(order.slice(1)).toEqual(['test true http://localhost:4201 chromium 90000', 'unwrap'])
    check(seenInfo.file.endsWith('.ts') || seenInfo.file.startsWith('/')).toBe(true)
    check(sent.find((one) => one.method === 'resize')?.params).toEqual({ viewport: '1280x720' })
    check(sent.find((one) => one.method === 'attach')).toEqual({ guid: 'runner', method: 'attach', params: { name: 'api-coverage', contentType: 'text/html', body: '<p>ok</p>' } })
    await close()
  })

  it('emits request and response events from the network log, each once, with headers and the full body', async () => {
    const page = new Page(() => 'http://localhost:4201')
    const now = new Date().toISOString()
    const rows = [
      { seq: 4, at: now, method: 'GET', url: 'http://localhost:4202/api/me', status: 200, response_headers: { 'content-type': 'application/json' }, response_body: '{"data":{"id":"u1"}}' },
      { seq: 5, at: now, method: 'PUT', url: 'http://localhost:4202/api/me', pending: true, request_body: '{"user_name":"x"}' },
    ]
    answers.network = () => rows
    answers.inspect = () => []
    const seen: string[] = []
    page.on('request', (request: any) => seen.push(`request ${request.method()} ${request.url()}`))
    page.on('response', async (response: any) => {
      seen.push(`response ${response.status()} ${response.headers()['content-type']} ${JSON.stringify(await response.json())} ${response.request().method()}`)
    })
    await page.dispose()
    check(sent.filter((one) => one.method === 'network').map((one) => one.params)).toEqual([{ since: 0, raw: true }])
    check(seen).toEqual(['request GET http://localhost:4202/api/me', 'request PUT http://localhost:4202/api/me', 'response 200 application/json {"data":{"id":"u1"}} GET'])
    rows[1] = { ...rows[1], pending: false, status: 200 } as never
    const again = new Page(() => '')
    const twice: string[] = []
    again.on('response', (response: any) => twice.push(response.url()))
    await again.dispose()
    check(twice).toEqual(['http://localhost:4202/api/me', 'http://localhost:4202/api/me'])
  })

  it('waits for a function in the page by polling it there', async () => {
    answers.eval = () => true
    const page = new Page(() => '')
    await page.waitForFunction(() => !document.querySelector('.svc-spinner'), undefined, { timeout: 4000 })
    const expression = String(last().params.expression)
    check(expression).toMatch(/document\.querySelector\(["']\.svc-spinner["']\)/)
    check(expression).toContain('requestAnimationFrame(tick)')
    check(expression).toContain('Timeout 4000ms exceeded')
  })

  it('reads a config through defineConfig and the desktop devices', () => {
    const config = defineConfig({ use: { ...devices['Desktop Chrome'], baseURL: 'http://localhost:4201' } })
    check(config.use.viewport).toEqual({ width: 1280, height: 720 })
    check(() => defineConfig({}, {})).toThrow('defineConfig with more than one config is not supported by nimon')
  })
})

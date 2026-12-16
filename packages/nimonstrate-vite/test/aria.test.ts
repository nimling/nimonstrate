import './layout'
import { beforeAll, beforeEach, describe, expect, it } from 'vitest'
import type { Api } from '../src/overlay/index'
import { parseAriaSnapshot } from '../src/overlay/aria'

let api: Api

beforeAll(async () => {
  await import('../src/overlay/index')
  api = (globalThis as unknown as { __nimonstrate: Api }).__nimonstrate
})

beforeEach(() => {
  document.body.innerHTML = `
    <main id="app">
      <h1>Shop</h1>
      <nav aria-label="Main"><ul><li><a href="/cart">Cart 3</a></li><li><a href="/help">Help</a></li></ul></nav>
      <label>Coupon <input id="coupon" placeholder="Code" value="SUMMER25"></label>
      <input type="checkbox" id="mixed" aria-label="All">
      <button id="save" aria-describedby="hint" class="primary big">Save</button>
      <p id="hint">Saves the cart</p>
      <select id="sizes" multiple aria-label="Sizes"><option value="s" selected>S</option><option value="m">M</option><option value="l" selected>L</option></select>
      <div id="blank">  </div>
      <iframe id="pay" title="Pay"></iframe>
      <iframe id="far" title="Far"></iframe>
    </main>`
  ;(document.getElementById('mixed') as HTMLInputElement).indeterminate = true
  const pay = (document.getElementById('pay') as HTMLIFrameElement).contentDocument!
  pay.body.innerHTML = '<form><label>Card <input id="card"></label><button id="go">Pay</button></form>'
  Object.defineProperty(document.getElementById('far'), 'contentDocument', { configurable: true, get: () => null })
})

describe('aria snapshot', () => {
  it('renders the tree as Playwright prints it', () => {
    expect(api.aria('css=nav')).toBe(['- navigation "Main":', '  - list:', '    - listitem:', '      - link "Cart 3":', '        - /url: /cart', '    - listitem:', '      - link "Help":', '        - /url: /help'].join('\n'))
    expect(api.aria('role=heading')).toBe('- heading "Shop" [level=1]')
    expect(api.aria('css=#mixed')).toBe('- checkbox "All" [checked=mixed]')
    expect(api.aria('css=#nothing')).toBeNull()
  })

  it('matches a partial template, a regex name and a text child', () => {
    const match = (target: string, yaml: string) => api.matchAria(target, yaml).matches
    expect(match('css=nav', '- link "Help"')).toBe(true)
    expect(match('css=nav', '- list:\n  - listitem:\n    - link /Cart \\d+/')).toBe(true)
    expect(match('css=nav', '- link "Cart"')).toBe(false)
    expect(match('css=nav', '- link "Cart 3":\n  - /url: /cart')).toBe(true)
    expect(match('css=nav', '- link "Cart 3":\n  - /url: /shop')).toBe(false)
    expect(match('page', '- heading [level=1]')).toBe(true)
    expect(match('page', '- heading "Shop" [level=2]')).toBe(false)
    expect(match('css=#hint', '- paragraph: Saves the cart')).toBe(true)
    expect(match('css=nav', '- list:\n  - /children: equal\n  - listitem:\n    - link "Help"')).toBe(false)
    expect(api.matchAria('css=#nothing', '- button')).toEqual({ found: false, matches: false, received: '' })
  })

  it('parses the template grammar and names a bad one', () => {
    expect(parseAriaSnapshot('  - button "Go" [pressed=mixed]')).toEqual({ kind: 'role', role: 'button', name: 'Go', pressed: 'mixed' })
    expect(parseAriaSnapshot(`- 'link "a: b"'`)).toMatchObject({ role: 'link', name: 'a: b' })
    expect(() => parseAriaSnapshot('- button [colour=red]')).toThrow('Unsupported attribute [colour]')
    expect(() => parseAriaSnapshot('button')).toThrow('Aria snapshot must be a YAML sequence')
  })
})

describe('frames', () => {
  it('enters a same origin frame through the overlay', () => {
    expect(api.resolve('css=#pay >> enter-frame >> role=button[name="Pay"]')).toMatchObject({ tag: 'button', name: 'Pay' })
    expect(api.count('css=#pay >> enter-frame >> label=Card')).toBe(1)
    expect(api.element('css=#pay >> enter-frame >> css=#card')?.id).toBe('card')
    expect(api.crossing('css=#pay >> enter-frame >> css=#card')).toBeNull()
    expect(() => api.count('css=#save >> enter-frame >> css=#card')).toThrow('css=#save resolved to <button>, <iframe> was expected')
  })

  it('hands a cross origin frame back to the driver with what is left of the target', () => {
    expect(api.crossing('css=#far >> enter-frame >> role=button >> nth=0')).toEqual({ owner: 'css=#far', rest: 'role=button >> nth=0', x: 2, y: 2 })
    expect(api.count('css=#far >> enter-frame >> role=button')).toBe(0)
  })

  it('shifts boxes inside a frame by the offset the driver sets', () => {
    api.offset(40, 60)
    expect(api.resolve('css=#save')).toMatchObject({ box: { x: 40, y: 60 } })
    api.offset(0, 0)
  })
})

describe('probes', () => {
  it('reads what the Playwright matchers compare', async () => {
    const value = async (target: string, what: string, arg = '') => (await api.probe(target, what, arg)).value
    expect(await value('css=#save', 'role')).toBe('button')
    expect(await value('css=#save', 'accessible-name')).toBe('Save')
    expect(await value('css=#save', 'accessible-description')).toBe('Saves the cart')
    expect(await value('css=#save', 'js-property', 'dataset.missing')).toBeNull()
    expect(await value('css=#coupon', 'js-property', 'value')).toBe('SUMMER25')
    expect(await value('css=#sizes', 'values')).toEqual(['s', 'l'])
    expect(await value('css=#save', 'id')).toBe('save')
    expect(await value('css=#blank', 'empty')).toBe(true)
    expect(await value('css=#coupon', 'empty')).toBe(false)
    expect(await value('css=#mixed', 'indeterminate')).toBe(true)
    expect(await value('css=#mixed', 'checked')).toBe(false)
    expect(await value('css=#save', 'checked')).toBe('error')
    await expect(api.probe('css=#save', 'values', '')).rejects.toThrow('Not a select element with a multiple attribute')
    expect(api.texts('css=li', false)).toEqual(['Cart 3', 'Help'])
    expect(api.classes('css=#save')).toEqual(['primary big'])
  })

  it('masks every element a target matches', () => {
    expect(api.mask(['css=li', 'css=#save'], '#FF00FF')).toBe(3)
    expect(api.mask([], '#FF00FF')).toBe(0)
  })
})

import './layout'
import { beforeAll, describe, expect, it } from 'vitest'
import type { Api } from '../src/overlay/index'
import { arg } from '../src/overlay/codegen'

let api: Api

beforeAll(async () => {
  document.body.innerHTML = `
    <header><h1>Pages</h1><nav aria-label="Breadcrumb"><a href="/">Home</a><a href="/pages">Pages</a></nav></header>
    <main>
      <h2>Recent</h2>
      <ul>
        <li class="row"><span>Ingest</span><button>Open</button></li>
        <li class="row"><span>Alerts</span><button>Open</button></li>
        <li class="row"><span>Traces</span><button disabled>Open</button></li>
      </ul>
      <input placeholder="Search pages" data-testid="search">
      <img alt="Site logo" src="logo.svg">
      <label><input type="checkbox" id="live" checked> Live</label>
      <p class="note warn" title="Heads up" data-state="open">Two pages need attention</p>
    </main>`
  await import('../src/overlay/index')
  api = (globalThis as unknown as { __nimonstrate: Api }).__nimonstrate
})

describe('locators', () => {
  it('finds by test id, placeholder, alt, title and xpath', () => {
    expect(api.resolve('testid=search')).toMatchObject({ tag: 'input' })
    expect(api.resolve('placeholder="Search pages"')).toMatchObject({ tag: 'input' })
    expect(api.resolve('placeholder=search')).toMatchObject({ tag: 'input' })
    expect(api.resolve('alt="Site logo"')).toMatchObject({ tag: 'img' })
    expect(api.resolve('title="Heads up"')).toMatchObject({ tag: 'p' })
    expect(api.resolve('xpath=//main//h2')).toMatchObject({ tag: 'h2', name: 'Recent' })
  })

  it('takes a heading level', () => {
    expect(api.resolve('role=heading[level=1]')).toMatchObject({ tag: 'h1', name: 'Pages' })
    expect(api.resolve('role=heading[level=2]')).toMatchObject({ tag: 'h2' })
    expect(api.resolve('role=heading[name="Pages"][exact]')).toMatchObject({ tag: 'h1' })
    expect(api.resolve('role=heading[name="Page"][exact]')).toBeNull()
  })

  it('chains and filters', async () => {
    expect(api.count('css=li.row')).toBe(3)
    expect(api.count('css=li.row >> has-text=alerts')).toBe(1)
    expect(api.count('css=li.row >> has-not-text=alerts')).toBe(2)
    expect(api.count('css=li.row >> has=role=button[name="Open"]')).toBe(3)
    expect(api.resolve('css=li.row >> has-text=Alerts >> role=button')).toMatchObject({ name: 'Open', tag: 'button' })
    expect(api.resolve('css=nav >> text=Pages')).toMatchObject({ tag: 'a' })
    expect(await api.probe('css=li.row >> nth=1 >> css=span', 'text', '')).toEqual({ found: true, value: 'Alerts' })
    expect(await api.probe('css=li.row >> last >> role=button', 'enabled', '')).toEqual({ found: true, value: false })
    expect(await api.probe('css=li.row >> first >> role=button', 'enabled', '')).toEqual({ found: true, value: true })
    expect(api.count('css=li.row >> nth=-1')).toBe(1)
    expect(api.count('css=li.row >> nth=7')).toBe(0)
    expect(api.count('css=li.row >> text=Nothing here')).toBe(0)
  })

  it('reads what an assertion compares', async () => {
    expect(await api.probe('css=p.note', 'attr', 'data-state')).toEqual({ found: true, value: 'open' })
    expect(await api.probe('css=p.note', 'class', '')).toEqual({ found: true, value: 'note warn' })
    expect(await api.probe('label=Live', 'checked', '')).toEqual({ found: true, value: true })
    expect(await api.probe('testid=search', 'value', '')).toEqual({ found: true, value: '' })
    expect(await api.probe('css=#missing', 'text', '')).toEqual({ found: false, value: null })
  })

  it('writes the best locator for an element', () => {
    const at = (selector: string) => document.querySelector(selector)!
    expect(api.locator(at('input[data-testid]'))).toBe('testid="search"')
    expect(api.locator(at('h1'))).toBe('role=heading[name="Pages"]')
    expect(api.locator(at('#live'))).toBe('role=checkbox[name="Live"]')
    expect(api.locator(at('li.row:nth-child(2) span'))).toBe('text="Alerts"')
    expect(api.locator(at('li.row:nth-child(2) button'))).toMatch(/^css=/)
  })

  it('quotes a codegen argument the way the command line splits it', () => {
    expect(arg('Save')).toBe('Save')
    expect(arg('role=button[name="Save it"]')).toBe(`'role=button[name="Save it"]'`)
    expect(arg("it's")).toBe('"it\'s"')
    expect(arg('')).toBe("''")
  })
})

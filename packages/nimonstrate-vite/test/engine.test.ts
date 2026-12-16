import './layout'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { Api } from '../src/overlay/index'

let api: Api

beforeAll(async () => {
  await import('../src/overlay/index')
  api = (globalThis as unknown as { __nimonstrate: Api }).__nimonstrate
})

afterEach(() => {
  vi.restoreAllMocks()
  Reflect.deleteProperty(document, 'elementsFromPoint')
  Reflect.deleteProperty(document, 'elementFromPoint')
})

function page(html: string) {
  document.body.innerHTML = html
}

function id(target: string): string | undefined {
  return api.element(target)?.id
}

function hitAt(list: Element[], root: Document | ShadowRoot = document) {
  Object.defineProperty(root, 'elementsFromPoint', { configurable: true, value: () => list })
  Object.defineProperty(root, 'elementFromPoint', { configurable: true, value: () => list[0] ?? null })
}

describe('implicit roles and accessible names', () => {
  it('follows the aria role table of the tag, its landmarks and its presentation rules', () => {
    page(`
      <header id="top"><h1>Console</h1></header>
      <article><header id="inner">Post</header></article>
      <section id="named" aria-label="Billing"><p>Charges</p></section>
      <section id="plain"><p>Notes</p></section>
      <details><summary id="more">More</summary><p>Body</p></details>
      <div id="editor" contenteditable>Draft</div>
      <input id="pw" type="password" aria-label="Secret">
      <input id="pick" list="opts" aria-label="Pick"><datalist id="opts"><option>A</option></datalist>
      <table><tr><th id="col" scope="col">Name</th></tr><tr><td id="cell">Ada</td></tr></table>
      <img id="logo" alt="Site logo" src="logo.svg">
      <img id="decor" alt="" src="dot.svg">
      <ul role="presentation"><li id="bare">Item</li></ul>`)
    const role = (target: string) => api.resolve(target)?.role
    expect(role('css=#top')).toBe('banner')
    expect(role('css=#inner')).toBe('generic')
    expect(role('css=#named')).toBe('region')
    expect(role('css=#plain')).toBe('generic')
    expect(role('css=#more')).toBe('generic')
    expect(role('css=#editor')).toBe('generic')
    expect(role('css=#pw')).toBe('textbox')
    expect(role('css=#pick')).toBe('combobox')
    expect(role('css=#col')).toBe('columnheader')
    expect(role('css=#cell')).toBe('cell')
    expect(role('css=#logo')).toBe('img')
    expect(role('css=#decor')).toBe('presentation')
    expect(role('css=#bare')).toBe('presentation')
    expect(api.count('role=region')).toBe(1)
    expect(api.count('role=banner')).toBe(1)
    expect(api.count('role=columnheader[name="Name"]')).toBe(1)
  })

  it('computes names from labelledby, labels, legends, alt, title and the content of a name from content role', () => {
    page(`
      <span id="wired">Wired name</span><button id="by" aria-labelledby="wired">x</button>
      <label>Wrapped <input id="wrapped" type="checkbox"></label>
      <fieldset><legend>Shipping</legend><input id="ship"></fieldset>
      <button id="titled" title="Hint"><svg></svg></button>
      <a id="link" href="/a"><img alt="Home icon" src="h.svg"> Home</a>
      <input id="go" type="submit">
      <button id="long">Save<span style="display:block">draft</span></button>`)
    expect(api.resolve('css=#by')).toMatchObject({ role: 'button', name: 'Wired name' })
    expect(api.resolve('css=#wrapped')).toMatchObject({ role: 'checkbox', name: 'Wrapped' })
    expect(api.resolve('role=group[name="Shipping"]')).toMatchObject({ tag: 'fieldset' })
    expect(api.resolve('css=#titled')).toMatchObject({ name: 'Hint' })
    expect(api.resolve('css=#link')).toMatchObject({ role: 'link', name: 'Home icon Home' })
    expect(api.resolve('css=#go')).toMatchObject({ role: 'button', name: 'Submit' })
    expect(api.resolve('css=#long')).toMatchObject({ name: 'Save draft' })
  })

  it('leaves hidden elements out of a role query unless include-hidden is given', () => {
    page(`
      <button id="shown">Shown</button>
      <div aria-hidden="true"><button id="aria">Ghost</button></div>
      <button id="sight" style="visibility:hidden">Unseen</button>
      <div style="display:none"><button id="gone">Gone</button></div>`)
    expect(id('role=button[name="Shown"]')).toBe('shown')
    expect(api.count('role=button[name="Ghost"]')).toBe(0)
    expect(api.count('role=button[name="Unseen"]')).toBe(0)
    expect(api.count('role=button[name="Gone"]')).toBe(0)
    expect(id('role=button[name="Ghost"][include-hidden]')).toBe('aria')
    expect(id('role=button[name="Unseen"][include-hidden=true]')).toBe('sight')
    expect(id('role=button[name="Gone"][include-hidden]')).toBe('gone')
    expect(api.count('role=button[include-hidden=false]')).toBe(1)
  })
})

describe('role options', () => {
  it('filters on checked, pressed, expanded, selected and disabled', () => {
    page(`
      <div id="box">
        <input id="c1" type="checkbox" checked aria-label="Terms">
        <input id="c2" type="checkbox" aria-label="News">
        <div id="c3" role="checkbox" aria-checked="mixed" aria-label="Partial" tabindex="0"></div>
        <button id="p1" aria-pressed="true">Bold</button>
        <button id="p2" aria-pressed="false">Italic</button>
        <button id="x1" aria-expanded="true">Menu</button>
        <button id="x2" aria-expanded="false">Help</button>
        <div role="tablist"><div id="t1" role="tab" aria-selected="true">One</div><div id="t2" role="tab">Two</div></div>
        <button id="d1" disabled>Locked</button>
        <div id="d2" role="button" aria-disabled="true" tabindex="0">Soft</div>
        <button id="d3">Open</button>
      </div>`)
    const within = (selector: string) => `css=#box >> ${selector}`
    expect(id(within('role=checkbox[checked]'))).toBe('c1')
    expect(id(within('role=checkbox[checked=true]'))).toBe('c1')
    expect(id(within('role=checkbox[checked=false]'))).toBe('c2')
    expect(id(within('role=checkbox[checked=mixed]'))).toBe('c3')
    expect(api.count(within('role=checkbox'))).toBe(3)
    expect(id(within('role=button[pressed]'))).toBe('p1')
    expect(id(within('role=button[pressed=false][name="Italic"]'))).toBe('p2')
    expect(id(within('role=button[expanded=true]'))).toBe('x1')
    expect(id(within('role=button[expanded=false]'))).toBe('x2')
    expect(id(within('role=tab[selected]'))).toBe('t1')
    expect(id(within('role=tab[selected=false]'))).toBe('t2')
    expect(api.count(within('role=button[disabled]'))).toBe(2)
    expect(api.count(within('role=button[disabled=false][name="Open"]'))).toBe(1)
    expect(id(within('role=button[disabled][name="Soft"]'))).toBe('d2')
  })

  it('rejects an option the role does not take and a value it does not know', () => {
    page('<button>Save</button>')
    expect(() => api.resolve('role=button[checked]')).toThrow('"checked" attribute is only supported for roles')
    expect(() => api.resolve('role=checkbox[checked=maybe]')).toThrow('"checked" must be one of')
    expect(() => api.resolve('role=button[bogus]')).toThrow('Unknown attribute "bogus"')
    expect(() => api.resolve('role=button[level=2]')).toThrow('"level" attribute is only supported for roles')
    expect(api.resolve('role=button[name="Save"][exact]')).toMatchObject({ name: 'Save' })
  })
})

describe('text matching', () => {
  const body = `
    <p id="a">Save   the
      draft</p>
    <p id="b">Save</p>
    <p id="c">save draft now</p>
    <input id="ph" placeholder="Email address">
    <label for="mail">Email address</label><input id="mail">`

  it('matches an unquoted value as a case insensitive substring with whitespace normalised', () => {
    page(body)
    expect(id('text=save the draft')).toBe('a')
    expect(id('text=DRAFT NOW')).toBe('c')
    expect(id('text=Save')).toBe('b')
    expect(api.count('text=draft')).toBe(2)
  })

  it('matches a quoted value exactly and a slashed value by regular expression', () => {
    page(body)
    expect(id('text="Save"')).toBe('b')
    expect(id(`text='Save'`)).toBe('b')
    expect(api.count('text="save"')).toBe(0)
    expect(api.count('text="Save the"')).toBe(0)
    expect(id('text="Save the draft"')).toBe('a')
    expect(id('text=/draft now$/')).toBe('c')
    expect(id('text=/^Save$/')).toBe('b')
    expect(api.count('text=/SAVE/')).toBe(0)
    expect(api.count('text=/SAVE/i')).toBe(3)
    expect(api.count('text="save"i')).toBe(3)
    expect(api.count('text="Save"s')).toBe(1)
  })

  it('filters with has-text and has-not-text the same way', () => {
    page(body)
    expect(api.count('css=p >> has-text=SAVE')).toBe(3)
    expect(id('css=p >> has-text="Save"')).toBe('b')
    expect(id('css=p >> has-text=/draft$/')).toBe('a')
    expect(api.count('css=p >> has-not-text="Save"')).toBe(2)
    expect(api.count('css=p >> has-not-text=draft')).toBe(1)
  })

  it('matches a label on its own text and never on a placeholder', () => {
    page(body)
    expect(id('label=Email')).toBe('mail')
    expect(id('label="Email address"')).toBe('mail')
    expect(api.count('label="Email"')).toBe(0)
    expect(api.count('label=/^email/i')).toBe(1)
    page('<input id="only" placeholder="Search">')
    expect(api.count('label=Search')).toBe(0)
    page('<span id="name">Coupon code</span><input id="by" aria-labelledby="name"><input id="aria" aria-label="Coupon code">')
    expect(api.count('label=coupon')).toBe(2)
  })
})

describe('shadow dom', () => {
  it('chains into an open shadow root from its host', () => {
    page('<div id="host"></div><button id="outer">Outer</button>')
    const host = document.getElementById('host')!
    const shadow = host.attachShadow({ mode: 'open' })
    shadow.innerHTML = '<button id="inner">Inner</button><p id="deep">deep text</p><div id="nest"></div>'
    const nested = shadow.getElementById('nest')!.attachShadow({ mode: 'open' })
    nested.innerHTML = '<a id="far" href="/x">Far link</a>'
    expect(api.count('css=#host >> css=button')).toBe(1)
    expect(id('css=#host >> role=button[name="Inner"]')).toBe('inner')
    expect(id('css=#host >> text=deep text')).toBe('deep')
    expect(api.count('css=#host >> has-text=deep')).toBe(1)
    expect(id('css=#host >> css=#nest >> role=link')).toBe('far')
    expect(id('css=#host >> role=link[name="Far link"]')).toBe('far')
    expect(api.count('css=#host >> css=#outer')).toBe(0)
    expect(api.count('css=div >> has-text=deep')).toBe(1)
  })
})

describe('visibility', () => {
  it('counts an element with visibility hidden as not visible', async () => {
    page('<button id="seen">Seen</button><button id="ghost" style="visibility:hidden">Ghost</button><button id="collapsed" hidden>Collapsed</button><p style="visibility:hidden"><span id="child">Child</span></p>')
    expect(await api.probe('css=#seen', 'visible', '')).toEqual({ found: true, value: true })
    expect(await api.probe('css=#ghost', 'visible', '')).toEqual({ found: true, value: false })
    expect(await api.probe('css=#collapsed', 'visible', '')).toEqual({ found: true, value: false })
    expect(await api.probe('css=#child', 'visible', '')).toEqual({ found: true, value: false })
    expect(api.count('css=button >> visible=false')).toBe(2)
    expect(api.count('css=button >> visible')).toBe(1)
    expect(api.count('text=Ghost')).toBe(0)
    expect(api.snapshot({ marks: false }).map((m) => m.name)).toEqual(['Seen'])
  })
})

describe('editable', () => {
  it('honours readonly and aria-readonly', async () => {
    page(`
      <input id="e1">
      <input id="e2" readonly>
      <div id="e3" role="textbox" aria-readonly="true" tabindex="0"></div>
      <div id="e4" role="textbox" tabindex="0"></div>
      <div id="e5">plain</div>
      <select id="e6"></select>
      <input id="e7" disabled>
      <textarea id="e8" readonly></textarea>`)
    const editable = async (n: number) => (await api.probe(`css=#e${n}`, 'editable', '')).value
    expect(await Promise.all([1, 2, 3, 4, 5, 6, 7, 8].map(editable))).toEqual([true, false, false, true, false, true, false, false])
  })
})

describe('stable', () => {
  it('reports an element whose box is the same over two animation frames', async () => {
    page('<button id="still">Still</button><button id="moving">Moving</button>')
    hitAt([document.getElementById('still')!, document.getElementById('moving')!])
    const original = Element.prototype.getBoundingClientRect
    let tick = 0
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      const rect = original.call(this)
      if (this.id !== 'moving') return rect
      tick += 5
      return { ...rect, x: tick, left: tick, right: tick + rect.width }
    })
    const still = await api.state('css=#still')
    const moving = await api.state('css=#moving')
    expect(still).toMatchObject({ stable: true, visible: true, tag: 'button' })
    expect(moving).toMatchObject({ stable: false, visible: true })
    expect(await api.state('css=#missing')).toBeNull()
  })
})

describe('hit target', () => {
  it('names the element that would receive the click', async () => {
    page('<button id="target">Pay</button><div id="curtain"></div>')
    const target = document.getElementById('target')!
    const curtain = document.getElementById('curtain')!
    hitAt([curtain, document.body, document.documentElement])
    expect(await api.state('css=#target')).toMatchObject({ receives: false, covered: '#curtain' })
    hitAt([target, document.body, document.documentElement])
    expect(await api.state('css=#target')).toMatchObject({ receives: true, covered: '' })
    hitAt([])
    expect(await api.state('css=#target')).toMatchObject({ receives: false, covered: 'html' })
  })

  it('accepts a descendant, the control of a label, and the button around the target', async () => {
    page('<button id="btn"><span id="in">Go</span></button><label id="lab"><input id="chk" type="checkbox"> Agree</label>')
    const btn = document.getElementById('btn')!
    const lab = document.getElementById('lab')!
    hitAt([btn])
    expect(await api.state('css=#in')).toMatchObject({ receives: true })
    expect(await api.state('css=#btn')).toMatchObject({ receives: true })
    hitAt([document.getElementById('in')!, btn])
    expect(await api.state('css=#btn')).toMatchObject({ receives: true })
    hitAt([lab])
    expect(await api.state('css=#chk')).toMatchObject({ receives: true })
    hitAt([document.body])
    expect(await api.state('css=#chk')).toMatchObject({ receives: false, covered: 'body' })
  })

  it('walks into a shadow root to find what is under the point', async () => {
    page('<div id="host"></div><div id="curtain"></div>')
    const host = document.getElementById('host')!
    const shadow = host.attachShadow({ mode: 'open' })
    shadow.innerHTML = '<button id="deep">Deep</button><div id="veil"></div>'
    const deep = shadow.getElementById('deep')!
    const veil = shadow.getElementById('veil')!
    hitAt([host, document.body], document)
    hitAt([deep], shadow)
    expect(await api.state('css=#host >> css=#deep')).toMatchObject({ receives: true })
    hitAt([veil, deep], shadow)
    expect(await api.state('css=#host >> css=#deep')).toMatchObject({ receives: false })
    hitAt([document.getElementById('curtain')!, host, document.body], document)
    expect(await api.state('css=#host >> css=#deep')).toMatchObject({ receives: false, covered: '#curtain' })
  })

  it('checks the point again when the interceptor is set up for a click', () => {
    page('<button id="target">Pay</button><div id="curtain"></div>')
    const target = document.getElementById('target')!
    hitAt([document.getElementById('curtain')!, target])
    expect(api.setupHitTargetInterceptor('css=#target', 50, 10)).toBe('another element, #curtain, would receive the click')
    hitAt([target])
    expect(api.setupHitTargetInterceptor('css=#target', 50, 10)).toBe('')
    expect(api.stopHitTargetInterceptor()).toBe('')
    expect(api.setupHitTargetInterceptor('css=#missing', 50, 10)).toBe('it is gone')
  })
})

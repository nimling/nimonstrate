import './layout'
import { beforeAll, describe, expect, it } from 'vitest'
import type { Api } from '../src/overlay/index'

let api: Api

beforeAll(async () => {
  document.body.innerHTML = `
    <main>
      <h1>Checkout</h1>
      <label for="email">Email</label>
      <input id="email" type="email">
      <input data-nim="checkout/coupon#1 type:'SUMMER25'" data-nim-name="checkout.coupon" data-nim-label="Enter a coupon" data-nim-start="/checkout" placeholder="Coupon">
      <button data-nim="checkout/coupon#2 click -> text:'Discount applied'">Apply</button>
      <button>Save</button>
      <a href="/help">Help</a>
      <div role="button" tabindex="0">Custom</div>
      <span data-nim-ignore tabindex="0">Skip</span>
      <aside data-nim="checkout/coupon#3 zoom">Total</aside>
    </main>`
  await import('../src/overlay/index')
  api = (globalThis as unknown as { __nimonstrate: Api }).__nimonstrate
})

describe('overlay', () => {
  it('sets the global with the version', () => {
    expect(api.version).toBe('0.1.0')
    expect(document.querySelector('[data-nimonstrate-overlay]')).not.toBeNull()
  })

  it('resolves role, label, nim, text and css targets', () => {
    expect(api.resolve('role=button[name="Save"]')).toMatchObject({ role: 'button', name: 'Save', tag: 'button' })
    expect(api.resolve('role=button[name=apply]')).toMatchObject({ name: 'Apply' })
    expect(api.resolve('label="Email"')).toMatchObject({ tag: 'input', role: 'textbox', name: 'Email' })
    expect(api.resolve('nim=checkout.coupon')).toMatchObject({ tag: 'input', name: 'Coupon' })
    expect(api.resolve('text="Help"')).toMatchObject({ tag: 'a', role: 'link' })
    expect(api.resolve('css=#email')).toMatchObject({ tag: 'input' })
    expect(api.resolve('step=coupon#2')).toMatchObject({ name: 'Apply' })
    expect(api.resolve('role=button[name="Missing"]')).toBeNull()
    expect(api.resolve('nope')).toBeNull()
  })

  it('snapshots every clickable and answers ref=N', () => {
    const marks = api.snapshot({ marks: false })
    expect(marks.map((m) => [m.ref, m.tag, m.name])).toEqual([
      [1, 'input', 'Email'],
      [2, 'input', 'Coupon'],
      [3, 'button', 'Apply'],
      [4, 'button', 'Save'],
      [5, 'a', 'Help'],
      [6, 'div', 'Custom'],
    ])
    expect(api.resolve('ref=4')).toMatchObject({ name: 'Save' })
    expect(api.resolve('ref=9')).toBeNull()
    expect(api.a11y().map((a) => a.named)).toEqual([true, true, true, true, true, true])
  })

  it('parses the tagged tests', () => {
    expect(api.tests()).toEqual([
      {
        id: 'checkout/coupon',
        start: '/checkout',
        steps: [
          { order: 1, action: 'type', arg: 'SUMMER25', expect: null, label: 'Enter a coupon', handle: 'checkout.coupon', css: 'body > main:nth-of-type(1) > input:nth-of-type(2)' },
          { order: 2, action: 'click', arg: null, expect: { kind: 'text', arg: 'Discount applied', op: null, n: null }, label: null, handle: null, css: 'body > main:nth-of-type(1) > button:nth-of-type(1)' },
          { order: 3, action: 'zoom', arg: null, expect: null, label: null, handle: null, css: 'body > main:nth-of-type(1) > aside:nth-of-type(1)' },
        ],
      },
    ])
    expect(api.resolve(`css=${api.tests()[0].steps[1].css}`)).toMatchObject({ name: 'Apply' })
  })

  it('keeps state through configure, caption, spotlight, keys and hide', () => {
    expect(api.configure({ cursorStyle: 'ring', keysPosition: 'top' })).toMatchObject({ cursorStyle: 'ring', keysPosition: 'top', spotlightDim: 0.6, tagPrefix: 'data-nim' })
    api.cursor(10, 10)
    api.press(10, 10)
    api.release()
    api.key('⌘ K')
    api.typed('a')
    api.caption('Hello', 0)
    api.spotlight({ x: 0, y: 0, w: 10, h: 10 })
    api.spotlight(null)
    expect(api.rects(['button']).length).toBe(2)
    expect(api.hide(true)).toBe(true)
    expect(api.show(true)).toBe(true)
    expect(api.raise()).toBe(true)
    api.clear()
  })

  it('bursts confetti or emoji on clicks and keys, and stays off by default', () => {
    expect(api.configure({})).toMatchObject({ burst: 'none', burstWhen: 'click' })
    expect(api.configure({ burst: 'confetti', burstWhen: 'click,keys' })).toMatchObject({ burst: 'confetti', burstWhen: 'click,keys' })
    api.press(20, 20)
    api.key('Enter')
    api.typed('a')
    expect(api.configure({ burst: 'emoji', burstEmoji: '👍🏽 🎉' })).toMatchObject({ burst: 'emoji', burstEmoji: '👍🏽 🎉' })
    api.burst(40, 40, 8)
    api.configure({ burst: 'none' })
  })

  it('clicks every target look lists by role and name, text, bare text and ref', async () => {
    document.title = 'Example'
    const shell = document.createElement('nav')
    shell.innerHTML = `
      <a href="/">Example</a>
      <a href="/schedule"><span>Schedule</span></a>
      <button aria-label="Notifications"><svg></svg></button>
      <div class="profile" style="cursor: pointer"><span>DU</span><span>Debug User</span></div>`
    document.body.append(shell)
    await Promise.resolve()
    const listed = api.snapshot({ marks: false })
    for (const m of listed) {
      expect(api.resolve(`role=${m.role}[name="${m.name}"]`)).toMatchObject({ role: m.role, name: m.name })
      expect(api.resolve(`ref=${m.ref}`)).toMatchObject({ role: m.role, name: m.name })
    }
    expect(listed.find((m) => m.tag === 'div' && m.name.includes('Debug User'))).toMatchObject({ role: 'generic' })
    expect(api.resolve('text="Example"')).toMatchObject({ tag: 'a', role: 'link' })
    expect(api.resolve('text="Notifications"')).toMatchObject({ tag: 'button', name: 'Notifications' })
    expect(api.resolve('Schedule')).toMatchObject({ tag: 'span', name: 'Schedule' })
    const schedule = listed.find((m) => m.name === 'Schedule')!
    const fresh = shell.cloneNode(true) as HTMLElement
    shell.replaceWith(fresh)
    await Promise.resolve()
    expect(api.resolve(`ref=${schedule.ref}`)).toMatchObject({ role: 'link', name: 'Schedule' })
    fresh.remove()
  })
})

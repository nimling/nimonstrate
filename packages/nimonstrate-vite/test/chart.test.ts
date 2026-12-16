import './layout'
import { describe, expect, it } from 'vitest'
import '../src/overlay/index'

describe('chart', () => {
  it('maps regions, forms, links and design of a page', () => {
    document.body.innerHTML = `
      <header><nav aria-label="Main"><a href="/">Home</a><a href="/settings">Settings</a><a href="https://example.com">Docs</a></nav></header>
      <main><h1>Coupon</h1><form aria-label="Coupon form"><label for="c">Coupon</label><input id="c" required><select id="s"><option>Small</option><option>Large</option></select><button type="submit">Apply</button></form>
      <p>Some words here.</p></main>
      <footer><a href="/about">About</a></footer>`
    const api = (globalThis as unknown as { __nimonstrate: { chart: () => any } }).__nimonstrate
    const chart = api.chart()
    const roles = chart.regions.map((r: { role: string }) => r.role)
    expect(roles).toContain('navigation')
    expect(roles).toContain('main')
    expect(roles).toContain('contentinfo')
    const main = chart.regions.find((r: { role: string }) => r.role === 'main')
    expect(main.headings).toEqual(['Coupon'])
    expect(main.forms[0].name).toBe('Coupon form')
    expect(main.forms[0].fields[0]).toMatchObject({ label: 'Coupon', type: 'text', required: true })
    expect(main.forms[0].fields[1].options).toEqual(['Small', 'Large'])
    expect(main.forms[0].submit).toBe('Apply')
    expect(chart.links.filter((l: { internal: boolean }) => l.internal).map((l: { href: string }) => l.href)).toEqual(['/', '/settings', '/about'])
    expect(chart.links.find((l: { text: string }) => l.text === 'Docs').internal).toBe(false)
    expect(chart.counts.buttons).toBe(1)
    expect(['light', 'dark']).toContain(chart.design.theme)
  })
})

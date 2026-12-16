import './layout'
import { describe, expect, it } from 'vitest'
import '../src/overlay/index'

describe('collect', () => {
  it('finds a table, a definition list and repeated cards', () => {
    document.body.innerHTML = `
      <main>
        <h2>Orders</h2>
        <table class="orders"><thead><tr><th>Item</th><th>Qty</th></tr></thead><tbody><tr><td>Coffee</td><td>2</td></tr><tr><td>Tea</td><td>1</td></tr></tbody></table>
        <dl><dt>Status</dt><dd>Open</dd><dt>Owner</dt><dd>Kim</dd></dl>
        <h2>People</h2>
        <ul class="people">
          <li class="card"><span class="name">Ada</span><span class="role">CTO</span></li>
          <li class="card"><span class="name">Bo</span><span class="role">Dev</span></li>
          <li class="card"><span class="name">Cy</span><span class="role">QA</span></li>
        </ul>
      </main>`
    const api = (globalThis as unknown as { __nimonstrate: { collect: () => any[] } }).__nimonstrate
    const found = api.collect()
    const table = found.find((c) => c.kind === 'table')
    expect(table.name).toBe('Orders')
    expect(table.fields).toEqual(['Item', 'Qty'])
    expect(table.items).toEqual([{ Item: 'Coffee', Qty: '2' }, { Item: 'Tea', Qty: '1' }])
    const pairs = found.find((c) => c.kind === 'pairs')
    expect(pairs.items[1]).toEqual({ label: 'Owner', value: 'Kim' })
    const list = found.find((c) => c.kind === 'list')
    expect(list.name).toBe('People')
    expect(list.component).toBe('li.card')
    expect(list.region).toBe('main')
    expect(list.items[2]).toEqual({ name: 'Cy', role: 'QA' })
  })
})

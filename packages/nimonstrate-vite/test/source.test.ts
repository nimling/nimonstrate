import './layout'
import { beforeAll, describe, expect, it } from 'vitest'
import type { Api } from '../src/overlay/index'

let api: Api

beforeAll(async () => {
  document.body.innerHTML = `
    <main data-nim-src="src/App.vue:3:5">
      <button id="save" aria-label="Save draft" data-nim-src="src/Editor.vue:12:7">Save</button>
      <p class="note warn"><span>Plain</span></p>
      <div data-v-file="src/Legacy.vue:40"><em>Old</em></div>
      <section hidden><b>Gone</b></section>
    </main>`
  const em = document.querySelector('em') as unknown as { __svelte_meta?: unknown }
  em.__svelte_meta = { loc: { file: 'src/Em.svelte', line: 2, column: 4 } }
  document.elementsFromPoint = () => [document.querySelector('#save') as Element, document.body]
  await import('../src/overlay/index')
  api = (globalThis as unknown as { __nimonstrate: Api }).__nimonstrate
})

describe('source', () => {
  it('reads data-nim-src first, then the svelte meta, then data-v-file, walking up', () => {
    expect(api.sourceOf('css=#save')).toEqual({ file: 'src/Editor.vue', line: 12, column: 7 })
    expect(api.sourceOf('css=p span')).toEqual({ file: 'src/App.vue', line: 3, column: 5 })
    expect(api.sourceOf('css=em')).toEqual({ file: 'src/Em.svelte', line: 2, column: 4 })
    expect(api.sourceOf('css=div[data-v-file]')).toEqual({ file: 'src/Legacy.vue', line: 40, column: 0 })
    expect(api.sourceOf('css=.missing')).toBeNull()
  })

  it('describes an element by target or by point in the lcp-inspect shape', () => {
    const save = api.describe('role=button[name="Save draft"]')
    expect(save).toMatchObject({ label: 'button#save', text: 'Save', source: { file: 'src/Editor.vue', line: 12 }, attrs: { id: 'save', 'aria-label': 'Save draft' }, ancestors: ['main'] })
    expect(save?.selector).toBe('#save')
    expect(save?.rect).toEqual({ x: 0, y: 0, w: 100, h: 20 })
    expect(api.describe('@10,10')?.label).toBe('button#save')
    expect(api.describe('css=p')?.label).toBe('p.note.warn')
    expect(api.describe('css=.missing')).toBeNull()
  })

  it('maps every visible element and leaves the hidden out', () => {
    const labels = api.targets().map((t) => t.label)
    expect(labels).toEqual(expect.arrayContaining(['body', 'main', 'button#save', 'p.note.warn', 'span', 'em']))
    expect(labels).not.toContain('b')
    expect(labels).not.toContain('section')
  })
})

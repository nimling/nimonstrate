import { describe, expect, it } from 'vitest'
import { leakCheck } from '../src/plugin'

describe('leakCheck', () => {
  it('throws naming the file and the first offending line', () => {
    const bundle = {
      'assets/index.js': { type: 'chunk', code: 'const a = 1\nel.setAttribute("data-nim", "x")\n' },
      'index.html': { type: 'asset', source: '<div></div>' },
    }
    expect(() => leakCheck(bundle, 'data-nim')).toThrow('assets/index.js:2')
  })

  it('passes a clean bundle', () => {
    expect(() => leakCheck({ 'a.js': { type: 'chunk', code: 'const a = 1' }, 'b.png': { type: 'asset', source: new Uint8Array([1]) } }, 'data-nim')).not.toThrow()
  })
})

describe('leakCheck source', () => {
  it('catches a data-nim-src left in a chunk', () => {
    expect(() => leakCheck({ 'assets/app.js': { type: 'chunk', code: 'h("div", { "data-nim-src": "src/App.vue:3:5" })' } }, 'data-nim')).toThrow('assets/app.js:1')
  })
})

import { describe, expect, it } from 'vitest'
import { parseTags } from '../src/overlay/tags'

describe('parseTags', () => {
  it('parses the documented example', () => {
    expect(parseTags("checkout/coupon#1 type:'SUMMER25'")).toEqual([
      { test: 'checkout/coupon', order: 1, action: 'type', arg: 'SUMMER25', expect: null },
    ])
    expect(parseTags("checkout/coupon#2 click -> text:'Discount applied'")).toEqual([
      { test: 'checkout/coupon', order: 2, action: 'click', arg: null, expect: { kind: 'text', arg: 'Discount applied', op: null, n: null } },
    ])
    expect(parseTags('checkout/coupon#3 zoom')).toEqual([{ test: 'checkout/coupon', order: 3, action: 'zoom', arg: null, expect: null }])
  })

  it('keeps quoted strings with spaces and reads a count expect', () => {
    const [a, b] = parseTags(`search#1 type:"hello world" -> value:'hello world'; search#2 press:Enter -> count >= 3`)
    expect(a).toEqual({ test: 'search', order: 1, action: 'type', arg: 'hello world', expect: { kind: 'value', arg: 'hello world', op: null, n: null } })
    expect(b).toEqual({ test: 'search', order: 2, action: 'press', arg: 'Enter', expect: { kind: 'count', arg: null, op: '>=', n: 3 } })
  })

  it('accepts a test without order or action and several clauses', () => {
    expect(parseTags('a; b#4; c hover -> visible')).toEqual([
      { test: 'a', order: null, action: null, arg: null, expect: null },
      { test: 'b', order: 4, action: null, arg: null, expect: null },
      { test: 'c', order: null, action: 'hover', arg: null, expect: { kind: 'visible', arg: null, op: null, n: null } },
    ])
    expect(parseTags('')).toEqual([])
  })
})

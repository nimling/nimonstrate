import { compile } from '@vue/compiler-dom'
import { describe, expect, it } from 'vitest'
import { vueNodeTransform } from '../src/vue'

const template = `<div><input data-nim="checkout/coupon#1 type:'SUMMER25'" data-nim-label="Enter a coupon" :data-nim-name="handle" v-bind:data-nim-start="'/checkout'" placeholder="Code">
<button @click="apply" data-nim="checkout/coupon#2 click -> text:'Discount applied'">Apply</button><span v-on:click="x">Row</span></div>`

describe('vueNodeTransform', () => {
  it('strips static and bound props carrying the prefix', () => {
    const { code } = compile(template, { nodeTransforms: [vueNodeTransform('data-nim', 'strip')] })
    expect(code).not.toContain('data-nim')
    expect(code).toContain('placeholder')
    expect(code).toContain('apply')
  })

  it('adds the click marker to elements with a click handler', () => {
    const { code } = compile(template, { nodeTransforms: [vueNodeTransform('data-nim', 'tag')] })
    expect(code.match(/"data-nim-click"/g)).toHaveLength(2)
    expect(code).toContain('data-nim-label')
  })
})

describe('vueNodeTransform source', () => {
  it('adds the source of every element relative to the root, and the strip drops it', async () => {
    const { setVueMode } = await import('../src/vue')
    setVueMode('tag', '/repo')
    const tagged = compile(template, { filename: '/repo/src/Coupon.vue', nodeTransforms: [vueNodeTransform('data-nim', 'tag')] }).code
    expect(tagged).toContain('"data-nim-src": "src/Coupon.vue:1:1"')
    expect(tagged).toContain('"data-nim-src": "src/Coupon.vue:2:1"')
    const stripped = compile(template, { filename: '/repo/src/Coupon.vue', nodeTransforms: [vueNodeTransform('data-nim', 'strip')] }).code
    expect(stripped).not.toContain('data-nim')
  })

  it('leaves components without a source', async () => {
    const { setVueMode } = await import('../src/vue')
    setVueMode('tag', '/repo')
    const { code } = compile('<div><Child /><span>x</span></div>', { filename: '/repo/src/A.vue', nodeTransforms: [vueNodeTransform('data-nim', 'tag')] })
    expect(code.match(/data-nim-src/g)).toHaveLength(2)
  })
})

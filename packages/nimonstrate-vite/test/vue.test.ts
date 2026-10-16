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

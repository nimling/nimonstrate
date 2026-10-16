import { describe, expect, it } from 'vitest'
import { sveltePreprocess } from '../src/svelte'

const markup = `<script>let open = false</script>
<input data-nim="checkout/coupon#1 type:'SUMMER25'" data-nim-label='Enter a coupon' data-nim-name={handle} {data-nim-start} placeholder="Code" />
<button on:click={() => (open = !open)} data-nim="menu#1 click">Menu</button>
<a href="/x" onclick={go} class={cls}>Go</a>
<style>.a { color: red }</style>`

describe('sveltePreprocess', () => {
  it('removes every attribute carrying the prefix', () => {
    const { code, map } = sveltePreprocess('data-nim', 'strip').markup({ content: markup, filename: 'Menu.svelte' })
    expect(code).not.toContain('data-nim')
    expect(code).toContain('placeholder="Code"')
    expect(code).toContain('on:click={() => (open = !open)}')
    expect(code).toContain('<style>.a { color: red }</style>')
    expect(map).toBeDefined()
  })

  it('adds the click marker for on:click and onclick', () => {
    const { code } = sveltePreprocess('data-nim', 'tag').markup({ content: markup })
    expect(code).toContain('<button data-nim-click on:click')
    expect(code).toContain('<a data-nim-click href="/x" onclick={go}')
    expect(code.match(/data-nim-click/g)).toHaveLength(2)
  })
})

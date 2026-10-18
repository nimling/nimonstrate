import { beforeEach, describe, expect, it } from 'vitest'
import '../src/overlay/index'

const api = (globalThis as unknown as { __nimonstrate: { audit: () => { check: string; severity: string }[] } }).__nimonstrate

describe('audit', () => {
  beforeEach(() => {
    localStorage.clear()
    document.body.innerHTML = ''
  })

  it('flags a token in localStorage, an id reference and hidden privileged UI', () => {
    localStorage.setItem('access_token', 'eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0In0.abcdefabcdef')
    localStorage.setItem('theme', 'dark')
    document.body.innerHTML = `
      <a href="/users/42/edit">Edit</a>
      <a href="/profile/9f8a7b6c-1d2e-3f4a-5b6c-7d8e9f0a1b2c">Profile</a>
      <div hidden>Admin: delete all users</div>`
    const signals = api.audit()
    expect(signals.some((s) => s.check.includes('JWT') && s.severity === 'high')).toBe(true)
    expect(signals.some((s) => s.check.includes('theme'))).toBe(false)
    expect(signals.some((s) => s.check.includes('object id'))).toBe(true)
    expect(signals.some((s) => s.check.includes('privileged UI hidden'))).toBe(true)
  })
})

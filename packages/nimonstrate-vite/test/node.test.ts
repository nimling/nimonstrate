import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { Buffer, basename, process, dirname, existsSync, extname, fileURLToPath, installNode, join, normalize, pathToFileURL, readFileSync, relative, resolve, tempFile, writeFileSync } from '../src/client/node'
import { config, use } from '../src/client/rpc'

const sent: { op: string; path?: string; data?: string; recursive?: boolean; url: string }[] = []
let answer: (body: Record<string, unknown>) => unknown = () => ({})
const original = globalThis.XMLHttpRequest

class FakeRequest {
  status = 0
  responseText = ''
  private url = ''
  open(_: string, url: string, async: boolean) {
    if (async) throw new Error('fs must be synchronous')
    this.url = url
  }
  send(body: string) {
    const parsed = JSON.parse(body)
    sent.push({ ...parsed, url: this.url })
    this.status = 200
    this.responseText = JSON.stringify(answer(parsed))
  }
}

beforeEach(() => {
  sent.length = 0
  Object.assign(config, { root: '/project', node: 'http://127.0.0.1:9/@nimonstrate/node?token=t', base: 'http://app.test', timeout: 5000 })
  globalThis.XMLHttpRequest = FakeRequest as never
})

afterEach(() => {
  globalThis.XMLHttpRequest = original
})

describe('path', () => {
  it('joins, resolves and splits posix paths against the project root', () => {
    expect(join('/project/e2e', '..', 'typed-router.d.ts')).toBe('/project/typed-router.d.ts')
    expect(join('a', './b', '../c')).toBe('a/c')
    expect(normalize('/a//b/./c/..')).toBe('/a/b')
    expect(resolve('e2e', 'x.ts')).toBe('/project/e2e/x.ts')
    expect(resolve('/abs', 'x.ts')).toBe('/abs/x.ts')
    expect(dirname('/project/e2e/helpers.ts')).toBe('/project/e2e')
    expect(dirname('file.ts')).toBe('.')
    expect(basename('/project/e2e/helpers.ts', '.ts')).toBe('helpers')
    expect(extname('/project/e2e/global.setup.ts')).toBe('.ts')
    expect(relative('/project/e2e', '/project/src/api')).toBe('../src/api')
    expect(fileURLToPath('file:///project/e2e/a%20b.ts')).toBe('/project/e2e/a b.ts')
    expect(pathToFileURL('e2e/x.ts').href).toBe('file:///project/e2e/x.ts')
    expect(() => fileURLToPath('http://app.test/x')).toThrow('the url must be a file: url')
  })
})

describe('fs', () => {
  it('reads and writes synchronously through the runner, utf8 only', () => {
    answer = (body) => (body.op === 'read' ? { value: '{"org":"1"}' } : { value: true })
    expect(readFileSync('/project/e2e/.seed.json', 'utf8')).toBe('{"org":"1"}')
    writeFileSync('/project/e2e/.seed.json', '{}')
    expect(existsSync('/project/e2e/.seed.json')).toBe(true)
    expect(sent.map((one) => [one.op, one.path, one.data])).toEqual([
      ['read', '/project/e2e/.seed.json', undefined],
      ['write', '/project/e2e/.seed.json', '{}'],
      ['exists', '/project/e2e/.seed.json', undefined],
    ])
    expect(sent[0].url).toBe('http://127.0.0.1:9/@nimonstrate/node?token=t')
    expect(() => readFileSync('/project/x')).toThrow('readFileSync without the utf8 encoding is not supported by nimon')
    expect(() => writeFileSync('/project/x', new Uint8Array(1))).toThrow('writeFileSync of data that is not a string is not supported by nimon')
  })

  it('throws a node style error with its code', () => {
    answer = () => ({ error: 'ENOENT: open /project/missing: no such file or directory', code: 'ENOENT' })
    let caught: { code?: string; message?: string } = {}
    try {
      readFileSync('/project/missing', 'utf8')
    } catch (error) {
      caught = error as never
    }
    expect(caught.code).toBe('ENOENT')
    expect(caught.message).toContain('no such file or directory')
  })
})

describe('Buffer', () => {
  it('decodes base64 and utf8 and writes a payload to a temp file', () => {
    const png = Buffer.from('iVBORw0K', 'base64')
    expect(Array.from(png.slice(0, 4))).toEqual([0x89, 0x50, 0x4e, 0x47])
    expect(png.toString('base64')).toBe('iVBORw0K')
    expect(Buffer.from('hé').toString()).toBe('hé')
    expect(Buffer.isBuffer(png)).toBe(true)
    expect(() => Buffer.from('x', 'latin1')).toThrow('Buffer.from with the latin1 encoding is not supported by nimon')
    answer = () => ({ value: '/tmp/nimon-upload-1/e2e.png' })
    expect(tempFile('e2e.png', png)).toBe('/tmp/nimon-upload-1/e2e.png')
    expect(sent.at(-1)).toMatchObject({ op: 'temp', path: 'e2e.png', data: 'iVBORw0K' })
  })
})

describe('the runner globals', () => {
  it('give test code process.env, Buffer and a fetch that goes through the daemon without CORS', async () => {
    answer = () => ({ value: { E2E_API: 'http://localhost:4202/api' } })
    const calls: { method: string; params: any }[] = []
    use(async (_guid, method, params) => {
      calls.push({ method, params })
      return { status: 201, status_text: 'Created', headers: { 'content-type': 'application/json' }, body: '{"id":"7"}', url: 'http://localhost:4202/api/organization' }
    })
    installNode()
    expect(process.env.E2E_API).toBe('http://localhost:4202/api')
    expect(process.cwd()).toBe('/project')
    expect(Buffer.from('x')).toBeInstanceOf(Buffer)
    const response = await fetch('http://localhost:4202/api/organization', { method: 'POST', headers: { 'content-type': 'application/json' }, body: '{"name":"E2E Org"}' })
    expect(calls[0]).toEqual({ method: 'fetch', params: { method: 'POST', url: 'http://localhost:4202/api/organization', headers: { 'content-type': 'application/json' }, body: '{"name":"E2E Org"}', timeout: '5000ms' } })
    expect(response.status).toBe(201)
    expect(response.ok).toBe(true)
    expect(await response.json()).toEqual({ id: '7' })
    expect(response.url).toBe('http://localhost:4202/api/organization')
  })
})

import { call, config, unsupported } from './rpc'

interface NodeReply {
  value?: unknown
  error?: string
  code?: string
}

function node(op: string, path?: string, extra: Record<string, unknown> = {}): unknown {
  if (!config.node) throw new Error(`fs ${op} needs the nimon runner`)
  const request = new XMLHttpRequest()
  request.open('POST', config.node, false)
  request.send(JSON.stringify({ op, path, ...extra }))
  if (request.status !== 200) throw new Error(`fs ${op}: the runner answered ${request.status}`)
  const reply = JSON.parse(request.responseText) as NodeReply
  if (reply.error) throw Object.assign(new Error(reply.error), { code: reply.code })
  return reply.value
}

function text(data: unknown, what: string): string {
  if (typeof data === 'string') return data
  return unsupported(`${what} of data that is not a string`)
}

function encoding(options: unknown, what: string): void {
  const named = typeof options === 'string' ? options : (options as { encoding?: string } | undefined)?.encoding
  if (named !== 'utf8' && named !== 'utf-8') unsupported(`${what} without the utf8 encoding`)
}

export function readFileSync(path: string, options?: string | { encoding?: string }): string {
  encoding(options, 'readFileSync')
  return node('read', path) as string
}

export function writeFileSync(path: string, data: unknown): void {
  node('write', path, { data: text(data, 'writeFileSync') })
}

export function appendFileSync(path: string, data: unknown): void {
  node('append', path, { data: text(data, 'appendFileSync') })
}

export function mkdirSync(path: string, options?: { recursive?: boolean }): void {
  node('mkdir', path, { recursive: !!options?.recursive })
}

export function existsSync(path: string): boolean {
  return node('exists', path) as boolean
}

export function readdirSync(path: string): string[] {
  return node('readdir', path) as string[]
}

export function rmSync(path: string, options?: { recursive?: boolean; force?: boolean }): void {
  try {
    node('rm', path, { recursive: !!options?.recursive })
  } catch (error) {
    if (!(options?.force && (error as { code?: string }).code === 'ENOENT')) throw error
  }
}

export function unlinkSync(path: string): void {
  node('rm', path)
}

export const sep = '/'
export const delimiter = ':'

export function isAbsolute(path: string): boolean {
  return path.startsWith('/')
}

export function normalize(path: string): string {
  const absolute = isAbsolute(path)
  const parts: string[] = []
  for (const part of path.split('/')) {
    if (!part || part === '.') continue
    if (part === '..' && parts.length && parts[parts.length - 1] !== '..') parts.pop()
    else if (part !== '..' || !absolute) parts.push(part)
  }
  const joined = parts.join('/')
  return absolute ? `/${joined}` : joined || '.'
}

export function join(...parts: string[]): string {
  return normalize(parts.filter(Boolean).join('/'))
}

export function resolve(...parts: string[]): string {
  let path = ''
  for (const part of parts) path = isAbsolute(part) || !path ? part : `${path}/${part}`
  return normalize(isAbsolute(path) ? path : `${config.root}/${path}`)
}

export function dirname(path: string): string {
  const normal = normalize(path)
  const at = normal.lastIndexOf('/')
  if (at < 0) return '.'
  return at === 0 ? '/' : normal.slice(0, at)
}

export function basename(path: string, suffix?: string): string {
  const name = normalize(path).split('/').pop() ?? ''
  return suffix && name.endsWith(suffix) ? name.slice(0, -suffix.length) : name
}

export function extname(path: string): string {
  const name = basename(path)
  const at = name.lastIndexOf('.')
  return at > 0 ? name.slice(at) : ''
}

export function relative(from: string, to: string): string {
  const source = resolve(from).split('/').filter(Boolean)
  const target = resolve(to).split('/').filter(Boolean)
  let shared = 0
  while (shared < source.length && shared < target.length && source[shared] === target[shared]) shared++
  return [...source.slice(shared).map(() => '..'), ...target.slice(shared)].join('/')
}

export function fileURLToPath(url: string | URL): string {
  const parsed = typeof url === 'string' ? new URL(url) : url
  if (parsed.protocol !== 'file:') throw new TypeError('the url must be a file: url')
  return decodeURIComponent(parsed.pathname)
}

export function pathToFileURL(path: string): URL {
  return new URL(`file://${encodeURI(resolve(path))}`)
}

export const process = {
  env: {} as Record<string, string>,
  platform: 'darwin',
  argv: [] as string[],
  cwd: () => config.root,
}

async function fetchThroughRunner(input: string | URL | Request, init: RequestInit = {}): Promise<Response> {
  const request = input instanceof Request ? input : undefined
  const headers: Record<string, string> = {}
  new Headers(init.headers ?? request?.headers).forEach((value, name) => (headers[name] = value))
  const body = init.body ?? (request && request.method !== 'GET' && request.method !== 'HEAD' ? await request.text() : undefined)
  if (body !== undefined && body !== null && typeof body !== 'string') unsupported('fetch with a body that is not a string')
  const reply = await call<{ status: number; status_text: string; headers: Record<string, string>; body: string; url: string }>('fetch', {
    method: (init.method ?? request?.method ?? 'GET').toUpperCase(),
    url: new URL(request ? request.url : String(input), config.base || undefined).href,
    headers,
    body: body ?? undefined,
    timeout: `${config.timeout}ms`,
  })
  const empty = reply.status === 204 || reply.status === 205 || reply.status === 304
  const response = new Response(empty ? null : reply.body, { status: reply.status, statusText: reply.status_text, headers: reply.headers })
  Object.defineProperty(response, 'url', { value: reply.url })
  return response
}

export function installNode(): void {
  process.env = node('env') as Record<string, string>
  const scope = globalThis as unknown as { process?: unknown; Buffer?: unknown }
  scope.process ??= process
  scope.Buffer ??= Buffer
  globalThis.fetch = fetchThroughRunner as typeof fetch
}

class NodeBuffer extends Uint8Array {
  toString(encoding = 'utf8'): string {
    if (encoding === 'base64') return btoa(Array.from(this, (byte) => String.fromCharCode(byte)).join(''))
    if (encoding === 'utf8' || encoding === 'utf-8') return new TextDecoder().decode(this)
    return unsupported(`buffer.toString with the ${encoding} encoding`)
  }
}

export const Buffer = Object.assign(NodeBuffer, {
  from(value: string | ArrayLike<number>, encoding = 'utf8'): NodeBuffer {
    if (typeof value !== 'string') return new NodeBuffer(Array.from(value))
    if (encoding === 'base64') return new NodeBuffer(Array.from(atob(value), (char) => char.charCodeAt(0)))
    if (encoding === 'utf8' || encoding === 'utf-8') return new NodeBuffer(new TextEncoder().encode(value))
    return unsupported(`Buffer.from with the ${encoding} encoding`)
  },
  isBuffer(value: unknown): value is NodeBuffer {
    return value instanceof NodeBuffer
  },
})

export function tempFile(name: string, bytes: Uint8Array): string {
  return node('temp', name, { data: new NodeBuffer(bytes).toString('base64') }) as string
}

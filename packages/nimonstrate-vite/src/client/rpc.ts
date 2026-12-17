export interface Reply {
  id?: number
  method?: string
  params?: unknown
  result?: unknown
  error?: string
  url?: string
}

export type Transport = (guid: string, method: string, params?: unknown) => Promise<unknown>

export const config = { base: '', timeout: 5000, expect: 5000, worker: 0, root: '', node: '' }
export const state = { url: '' }

let transport: Transport = () => Promise.reject(new Error('the channel is not connected'))

export function use(next: Transport): void {
  transport = next
}

export function send(guid: string, method: string, params?: unknown): Promise<unknown> {
  return transport(guid, method, params)
}

export function ms(timeout?: number): string {
  return `${timeout ?? config.timeout}ms`
}

export function call<T = any>(method: string, params: Record<string, unknown> = {}): Promise<T> {
  return send('page', method, params) as Promise<T>
}

export type Listener = (method: string, params: any) => void

export function connect(url: string, Socket: typeof WebSocket = WebSocket, listen: Listener = () => undefined): Promise<void> {
  const pending = new Map<number, { resolve: (value: unknown) => void; reject: (error: Error) => void }>()
  const socket = new Socket(url)
  let seq = 0
  socket.onmessage = (event) => {
    const reply = JSON.parse(String(event.data)) as Reply
    if (reply.id === undefined) {
      if (reply.method) listen(reply.method, reply.params)
      return
    }
    const waiting = pending.get(reply.id)
    if (!waiting) return
    pending.delete(reply.id)
    if (reply.url) state.url = reply.url
    if (reply.error !== undefined) waiting.reject(new Error(reply.error))
    else waiting.resolve(reply.result)
  }
  socket.onclose = () => {
    for (const waiting of pending.values()) waiting.reject(new Error('the channel closed'))
    pending.clear()
  }
  use(
    (guid, method, params) =>
      new Promise((resolve, reject) => {
        const id = ++seq
        pending.set(id, { resolve, reject })
        socket.send(JSON.stringify({ id, guid, method, params }))
      }),
  )
  return new Promise((resolve, reject) => {
    socket.onopen = () => resolve()
    socket.onerror = () => reject(new Error('the channel did not open'))
  })
}

export function unsupported(name: string): never {
  throw new Error(`${name} is not supported by nimon`)
}

const bus = new Map<string, Set<(params: any) => void>>()

export function subscribe(name: string, handler: (params: any) => void): () => void {
  const handlers = bus.get(name) ?? new Set()
  handlers.add(handler)
  bus.set(name, handlers)
  return () => handlers.delete(handler)
}

export function publish(name: string, params: unknown): boolean {
  const handlers = bus.get(name)
  if (!handlers?.size) return false
  for (const handler of [...handlers]) handler(params)
  return true
}

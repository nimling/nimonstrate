import { HOST_ATTR } from './dom'

type Binding = (payload: string) => void

const TEXT_TYPES = new Set(['', 'text', 'email', 'password', 'search', 'tel', 'url', 'number', 'date', 'time', 'datetime-local', 'month', 'week'])

interface Recorder {
  listening: boolean
  recorded: WeakMap<Element, string>
  describe: (e: Element) => string
  prefix: string
  handlers?: Record<string, EventListener>
}

const shared = globalThis as { __nimonRecorder?: Recorder }
const state: Recorder = (shared.__nimonRecorder ??= { listening: false, recorded: new WeakMap(), describe: () => '', prefix: 'data-nim' })

function binding(): Binding | null {
  const fn = (globalThis as { __nimonCodegen?: Binding }).__nimonCodegen
  return typeof fn === 'function' ? fn : null
}

export function arg(value: string): string {
  if (value !== '' && !/[\s"'\\]/.test(value)) return value
  if (!value.includes("'")) return `'${value}'`
  return JSON.stringify(value)
}

function emit(...parts: string[]) {
  binding()?.(JSON.stringify({ line: parts.join(' '), url: location.href }))
}

function textField(e: Element): e is HTMLInputElement | HTMLTextAreaElement {
  return e instanceof HTMLTextAreaElement || (e instanceof HTMLInputElement && TEXT_TYPES.has(e.type))
}

function actionable(e: Element): Element {
  return e.closest(`a,button,input,select,textarea,summary,label,[role],[tabindex],[data-testid],[${state.prefix}-name]`) ?? e
}

function own(event: Event): Element | null {
  const target = event.composedPath()[0]
  if (!(target instanceof Element) || target.closest(`[${HOST_ATTR}]`)) return null
  return target
}

function flush(e: HTMLInputElement | HTMLTextAreaElement) {
  if (state.recorded.get(e) === e.value) return
  state.recorded.set(e, e.value)
  emit('fill', arg(state.describe(e)), arg(e instanceof HTMLInputElement && e.type === 'password' ? '<password>' : e.value))
}

function onClick(event: MouseEvent) {
  const target = event.isTrusted ? own(event) : null
  if (!target) return
  const e = actionable(target)
  if (textField(e) || e instanceof HTMLSelectElement) return
  if (e instanceof HTMLLabelElement && e.control instanceof HTMLInputElement && ['checkbox', 'radio'].includes(e.control.type)) return
  if (e instanceof HTMLInputElement && ['checkbox', 'radio'].includes(e.type)) {
    emit(e.checked ? 'check' : 'uncheck', arg(state.describe(e)))
    return
  }
  emit('click', arg(state.describe(e)))
}

function onChange(event: Event) {
  const target = event.isTrusted ? own(event) : null
  if (!target) return
  if (textField(target)) flush(target)
  if (target instanceof HTMLSelectElement) emit('select', arg(state.describe(target)), arg(target.value))
}

function onKey(event: KeyboardEvent) {
  const target = event.isTrusted ? own(event) : null
  if (!target || !['Enter', 'Escape'].includes(event.key)) return
  if (textField(target)) flush(target)
  emit('press', event.key)
}

export function codegen(on: boolean, locate?: (e: Element) => string, tagPrefix?: string): boolean {
  if (locate) state.describe = locate
  if (tagPrefix) state.prefix = tagPrefix
  if (on === state.listening) return state.listening
  const handlers = (state.handlers ??= { click: onClick as EventListener, change: onChange, keydown: onKey as EventListener })
  for (const [kind, handler] of Object.entries(handlers)) {
    if (on) document.addEventListener(kind, handler, true)
    else document.removeEventListener(kind, handler, true)
  }
  state.listening = on
  return state.listening
}

export function codegenWanted(): boolean {
  return binding() !== null
}

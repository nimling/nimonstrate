import { HOST_ATTR, collapse, uniqueSelector } from './dom'

export interface Signal {
  check: string
  severity: 'high' | 'medium' | 'low'
  detail: string
  where: string
}

const JWT = /\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{4,}\b/
const BEARER = /\bBearer\s+[A-Za-z0-9._-]{12,}\b/i
const APIKEY = /\b(?:sk|pk|ak|api|key|secret|token|pat)[-_][A-Za-z0-9]{16,}\b/i
const SECRET_KEY = /(secret|token|password|passwd|api[_-]?key|private[_-]?key|credential|auth|bearer|session|jwt)/i
const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i
const PRIVILEGED = /\b(admin|superuser|delete|destroy|remove all|all users|impersonat|sudo|root|god mode|internal|debug|feature.?flag|override|manage users|billing|payout|refund)\b/i

function looksSecret(key: string, value: string): string {
  if (JWT.test(value)) return 'JWT'
  if (BEARER.test(value)) return 'bearer token'
  if (APIKEY.test(value)) return 'API key shape'
  if (SECRET_KEY.test(key) && value.length >= 12 && !/^(true|false|null|\d+|light|dark|en|no|nb)$/i.test(value)) return 'secret-named value'
  return ''
}

function clip(text: string): string {
  const t = collapse(text)
  return t.length > 120 ? t.slice(0, 119) + '…' : t
}

function storage(kind: string, store: Storage | null): Signal[] {
  const out: Signal[] = []
  if (!store) return out
  for (let i = 0; i < store.length; i++) {
    const key = store.key(i)
    if (key === null) continue
    const value = store.getItem(key) ?? ''
    const what = looksSecret(key, value)
    if (what) out.push({ check: `${what} in ${kind}`, severity: 'high', detail: `${kind}["${key}"] holds a ${what}; anything running in the page, any script or extension, can read it`, where: `${kind}:${key}` })
  }
  return out
}

function globals(): Signal[] {
  const out: Signal[] = []
  const skip = new Set(['window', 'self', 'document', 'location', 'navigator', 'top', 'parent', 'frames', 'localStorage', 'sessionStorage', 'indexedDB', 'caches', 'crypto', 'history', 'customElements', 'cookieStore', 'credentialless'])
  for (const key of Object.getOwnPropertyNames(globalThis)) {
    if (skip.has(key) || key.startsWith('webkit') || key.startsWith('on')) continue
    let value: unknown
    try {
      value = (globalThis as Record<string, unknown>)[key]
    } catch {
      continue
    }
    if (typeof value === 'string') {
      const what = looksSecret(key, value)
      if (what) out.push({ check: `${what} in a global`, severity: 'high', detail: `window.${key} is a ${what}`, where: `window.${key}` })
    } else if (value && typeof value === 'object' && SECRET_KEY.test(key)) {
      out.push({ check: 'auth state in a global', severity: 'medium', detail: `window.${key} is an object named like auth state and reachable from any script`, where: `window.${key}` })
    }
  }
  return out
}

function cookies(): Signal[] {
  if (!document.cookie) return []
  const names = document.cookie.split(';').map((c) => c.split('=')[0].trim()).filter(Boolean)
  const sensitive = names.filter((n) => SECRET_KEY.test(n))
  const out: Signal[] = []
  if (sensitive.length) out.push({ check: 'session cookie readable by JavaScript', severity: 'high', detail: `document.cookie exposes ${sensitive.join(', ')}; a cookie holding auth must be HttpOnly so scripts cannot read it`, where: 'document.cookie' })
  return out
}

function domSecrets(): Signal[] {
  const out: Signal[] = []
  const seen = new Set<string>()
  const walk = (root: Document | ShadowRoot) => {
    for (const el of root.querySelectorAll('*')) {
      if (el.closest(`[${HOST_ATTR}]`)) continue
      if ((el as HTMLElement).shadowRoot) walk((el as HTMLElement).shadowRoot!)
      for (const attr of Array.from(el.attributes)) {
        const hit = JWT.test(attr.value) ? 'JWT' : BEARER.test(attr.value) ? 'bearer token' : APIKEY.test(attr.value) ? 'API key shape' : ''
        if (hit && !seen.has(attr.value)) {
          seen.add(attr.value)
          out.push({ check: `${hit} in the DOM`, severity: 'high', detail: `a ${hit} sits in @${attr.name} on <${el.tagName.toLowerCase()}>`, where: uniqueSelector(el) })
        }
      }
    }
    for (const node of root.querySelectorAll('script:not([src]), pre, code')) {
      const text = node.textContent ?? ''
      for (const m of [JWT, BEARER]) {
        const match = text.match(m)
        if (match && !seen.has(match[0])) {
          seen.add(match[0])
          out.push({ check: 'token in inline script or text', severity: 'high', detail: `a token is printed into ${node.tagName.toLowerCase()}: ${clip(match[0])}`, where: uniqueSelector(node) })
        }
      }
    }
  }
  walk(document)
  return out.slice(0, 20)
}

function idReferences(): Signal[] {
  const out: Signal[] = []
  const refs = new Map<string, { el: Element; attr: string; id: string }>()
  for (const el of document.querySelectorAll('[href], [action], form, [data-id], [data-user-id], [data-user], [data-account], [data-owner], [data-employee], [data-company], [data-org]')) {
    if (el.closest(`[${HOST_ATTR}]`)) continue
    for (const attr of Array.from(el.attributes)) {
      if (!/href|action|data-/.test(attr.name)) continue
      const uuid = attr.value.match(UUID)
      const num = attr.value.match(/(?:id=|\/)(\d{1,10})(?:$|[/?&#])/)
      const id = uuid ? uuid[0] : num ? num[1] : ''
      if (id && !refs.has(attr.value)) refs.set(attr.value, { el, attr: attr.name, id })
    }
  }
  const items = Array.from(refs.values()).slice(0, 25)
  for (const ref of items) {
    out.push({ check: 'object id in the markup (authorization to verify)', severity: 'medium', detail: `@${ref.attr} carries the id ${ref.id}; confirm the server refuses this object for a user who should not see it, rather than trusting the client`, where: uniqueSelector(ref.el) })
  }
  if (items.length) out[0].detail = `${refs.size} id-bearing references found; the first ${items.length} below. ` + out[0].detail
  return out
}

function hiddenPrivileged(): Signal[] {
  const out: Signal[] = []
  for (const el of document.querySelectorAll('[hidden], [aria-hidden="true"], [style*="display:none"], [style*="display: none"], [class*="hidden"]')) {
    if (el.closest(`[${HOST_ATTR}]`)) continue
    const text = collapse(el.textContent)
    if (text && text.length < 400 && PRIVILEGED.test(text)) {
      out.push({ check: 'privileged UI hidden client-side', severity: 'medium', detail: `an element hidden in the browser still holds "${clip(text)}"; if the only gate is this hiding, the action is reachable by removing it`, where: uniqueSelector(el) })
    }
    if (out.length >= 15) break
  }
  return out
}

function forms(): Signal[] {
  const out: Signal[] = []
  for (const form of document.querySelectorAll('form')) {
    if (form.closest(`[${HOST_ATTR}]`)) continue
    const action = form.getAttribute('action') ?? ''
    if (action.startsWith('http://')) out.push({ check: 'form posts over http', severity: 'high', detail: `a form submits to ${action} in the clear`, where: uniqueSelector(form) })
    const pwd = form.querySelector('input[type="password"]')
    if (pwd && location.protocol === 'http:') out.push({ check: 'password field on an http page', severity: 'high', detail: 'a password is entered on a page served over http', where: uniqueSelector(pwd) })
  }
  return out
}

function sourcemaps(): Signal[] {
  const out: Signal[] = []
  for (const s of document.querySelectorAll('script[src]')) {
    const src = (s as HTMLScriptElement).src
    if (src && !out.length) out.push({ check: 'source maps to probe', severity: 'low', detail: `scripts load from ${new URL(src).pathname}; check whether .map files are served in production, which hand an attacker the readable source`, where: uniqueSelector(s) })
  }
  return out
}

export function audit(): Signal[] {
  let ls: Storage | null = null
  let ss: Storage | null = null
  try {
    ls = localStorage
  } catch {
    ls = null
  }
  try {
    ss = sessionStorage
  } catch {
    ss = null
  }
  return [...storage('localStorage', ls), ...storage('sessionStorage', ss), ...globals(), ...cookies(), ...domSecrets(), ...idReferences(), ...hiddenPrivileged(), ...forms(), ...sourcemaps()]
}

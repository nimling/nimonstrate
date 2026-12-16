import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import type { HtmlTagDescriptor, Plugin, ResolvedConfig, ViteDevServer } from 'vite'
import { type Manifest, isSource, scanManifest, writeManifest } from './manifest'
import { stripMarkup } from './markup'
import { parseTags } from './overlay/tags'
import { setSvelteMode, sveltePreprocess } from './svelte'
import { setVueMode, vueNodeTransform } from './vue'

export interface NimonstrateOptions {
  prefix?: string
  overlay?: boolean
  autoTag?: boolean
  a11y?: 'report' | 'augment' | false
  strip?: boolean
  failOnLeak?: boolean
}

export const RUNTIME_PATH = '/@nimonstrate/runtime'
export const MANIFEST_PATH = '/@nimonstrate/manifest.json'
export const TEST_PATH = '/@nimonstrate/test'
export const SPEC_PATH = '/@nimonstrate/spec/'
const NODE_SOURCES = new Set(['fs', 'node:fs', 'path', 'node:path', 'url', 'node:url'])

export function specEntry(path: string): string {
  const source = JSON.stringify(path)
  return `export * from ${source}\nimport * as spec from ${source}\nexport default spec.default\n`
}

export function specWrapper(): string {
  return `<!doctype html><meta charset="utf-8"><script type="module">import { boot } from '${TEST_PATH}'; boot(location.pathname + location.search)</script>`
}

export function leakCheck(bundle: Record<string, { type: string; code?: string; source?: string | Uint8Array }>, prefix: string): void {
  for (const [file, item] of Object.entries(bundle)) {
    const text = item.type === 'chunk' ? item.code : typeof item.source === 'string' ? item.source : null
    if (!text || !text.includes(prefix)) continue
    const lines = text.split('\n')
    const at = lines.findIndex((l) => l.includes(prefix))
    throw new Error(`nimonstrate: ${prefix} leaked into ${file}:${at + 1}: ${lines[at].trim().slice(0, 200)}`)
  }
}

function augmentScript(prefix: string): string {
  const p = `${prefix}-label`
  return `(function(){var p=${JSON.stringify(p)};function named(e){if(e.hasAttribute('aria-label')||e.hasAttribute('aria-labelledby')||e.hasAttribute('title')||e.hasAttribute('placeholder')||e.hasAttribute('alt'))return true;if(e.id&&document.querySelector('label[for="'+e.id+'"]'))return true;if(e.closest('label'))return true;return (e.textContent||'').trim()!==''}function apply(){document.querySelectorAll('['+p+']').forEach(function(e){if(!named(e))e.setAttribute('aria-label',e.getAttribute(p))})}apply();new MutationObserver(apply).observe(document.documentElement,{childList:true,subtree:true,attributes:true,attributeFilter:[p]})})();`
}

function nimonstrate(options: NimonstrateOptions = {}): Plugin {
  const prefix = options.prefix ?? 'data-nim'
  const overlay = options.overlay ?? true
  const autoTag = options.autoTag ?? true
  const a11y = options.a11y ?? 'report'
  const strip = options.strip ?? true
  const failOnLeak = options.failOnLeak ?? true
  let command: 'serve' | 'build' = 'serve'
  let root = process.cwd()
  let manifest: Manifest = { files: {}, tests: {} }

  const runtime = () => readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'overlay.iife.js'), 'utf8')
  const client = () => readFileSync(join(dirname(fileURLToPath(import.meta.url)), 'client.js'), 'utf8')
  const runnerModules = new Set<string>()
  const rescan = () => {
    manifest = scanManifest(root, prefix)
    writeManifest(root, manifest)
  }

  return {
    name: 'nimonstrate',
    enforce: 'pre',
    config(_, env) {
      command = env.command
    },
    configResolved(config: ResolvedConfig) {
      root = config.root
      const mode = command === 'build' ? (strip ? 'strip' : 'off') : autoTag ? 'tag' : 'off'
      setVueMode(mode, root)
      setSvelteMode(mode, root)
      const vue = config.plugins.find((p) => p.name === 'vite:vue') as { api?: { options?: { template?: { compilerOptions?: { nodeTransforms?: unknown[] } } } } } | undefined
      const opts = vue?.api?.options
      if (!opts) return
      const template = (opts.template ??= {})
      const compilerOptions = (template.compilerOptions ??= {})
      const transforms = (compilerOptions.nodeTransforms ??= [])
      if (!transforms.some((t) => (t as { nimonstrate?: boolean }).nimonstrate)) {
        const transform = Object.assign(vueNodeTransform(prefix), { nimonstrate: true })
        transforms.push(transform)
      }
    },
    async resolveId(source, importer) {
      if (command !== 'serve') return null
      const path = source.split('?')[0]
      if (path === TEST_PATH || path === '@playwright/test') return TEST_PATH
      if (path.startsWith(SPEC_PATH)) return path
      if (!importer || !runnerModules.has(importer.split('?')[0])) return null
      if (NODE_SOURCES.has(path)) return TEST_PATH
      const resolved = await this.resolve(source, importer, { skipSelf: true })
      if (resolved && !resolved.external) runnerModules.add(resolved.id.split('?')[0])
      return resolved
    },
    load(id) {
      if (id === TEST_PATH) return client()
      if (!id.startsWith(SPEC_PATH)) return null
      runnerModules.add(id)
      return specEntry('/' + id.slice(SPEC_PATH.length))
    },
    transform(code, id) {
      const file = id.split('?')[0]
      if (!runnerModules.has(file) || !code.includes('import.meta.url')) return null
      return code.replaceAll('import.meta.url', JSON.stringify(pathToFileURL(file).href))
    },
    transformIndexHtml: {
      order: 'pre',
      handler(html) {
        if (command === 'build') return strip ? stripMarkup(html, prefix) : html
        const tags: HtmlTagDescriptor[] = []
        if (overlay) tags.push({ tag: 'script', attrs: { src: RUNTIME_PATH }, injectTo: 'head' })
        if (a11y === 'augment') tags.push({ tag: 'script', children: augmentScript(prefix), injectTo: 'head' })
        return { html, tags }
      },
    },
    configureServer(server: ViteDevServer) {
      rescan()
      const onChange = (file: string) => {
        if (isSource(root, file)) rescan()
      }
      server.watcher.on('add', onChange)
      server.watcher.on('change', onChange)
      server.watcher.on('unlink', onChange)
      server.middlewares.use((req, res, next) => {
        const url = (req.url ?? '').split('?')[0]
        if (url === RUNTIME_PATH) {
          res.setHeader('Content-Type', 'application/javascript')
          res.setHeader('Cache-Control', 'no-store')
          res.end(runtime())
          return
        }
        if (url.startsWith(SPEC_PATH) && (req.headers.accept ?? '').includes('text/html')) {
          res.setHeader('Content-Type', 'text/html')
          res.setHeader('Cache-Control', 'no-store')
          res.end(specWrapper())
          return
        }
        if (url === MANIFEST_PATH) {
          res.setHeader('Content-Type', 'application/json')
          res.setHeader('Cache-Control', 'no-store')
          res.end(JSON.stringify(manifest))
          return
        }
        next()
      })
    },
    generateBundle(_, bundle) {
      if (command !== 'build' || !strip || !failOnLeak) return
      leakCheck(bundle as Parameters<typeof leakCheck>[0], prefix)
    },
  }
}

nimonstrate.vueNodeTransform = vueNodeTransform
nimonstrate.sveltePreprocess = sveltePreprocess

export { parseTags, scanManifest, stripMarkup, sveltePreprocess, vueNodeTransform }
export default nimonstrate

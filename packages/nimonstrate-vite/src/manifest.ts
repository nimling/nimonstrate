import { mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, sep } from 'node:path'
import { attributeValue, tags } from './markup'
import { parseTags } from './overlay/tags'

export interface ManifestEntry {
  test: string
  order: number | null
  handle: string | null
  start: string | null
}

export interface Manifest {
  files: Record<string, ManifestEntry[]>
  tests: Record<string, { files: string[]; start: string | null }>
}

const EXTENSIONS = new Set(['.vue', '.svelte', '.html', '.ts', '.js'])

export function manifestFile(root: string): string {
  return join(root, '.nimonstrate', 'manifest.json')
}

export function isSource(root: string, file: string): boolean {
  const rel = relative(root, file)
  if (!rel || rel.startsWith('..') || rel.includes(`${sep}node_modules${sep}`)) return false
  const [head] = rel.split(sep)
  return head === 'src' && EXTENSIONS.has(rel.slice(rel.lastIndexOf('.')))
}

function walk(dir: string, out: string[]): void {
  let names: string[]
  try {
    names = readdirSync(dir)
  } catch {
    return
  }
  for (const n of names) {
    if (n === 'node_modules' || n.startsWith('.')) continue
    const file = join(dir, n)
    const st = statSync(file)
    if (st.isDirectory()) walk(file, out)
    else if (EXTENSIONS.has(n.slice(n.lastIndexOf('.')))) out.push(file)
  }
}

export function scanSource(content: string, prefix: string): ManifestEntry[] {
  const out: ManifestEntry[] = []
  for (const tag of tags(content)) {
    let value: string | null = null
    let handle: string | null = null
    let start: string | null = null
    for (const attr of tag.attributes) {
      if (attr.name === prefix) value = attributeValue(content, attr)
      else if (attr.name === `${prefix}-name`) handle = attributeValue(content, attr)
      else if (attr.name === `${prefix}-start`) start = attributeValue(content, attr)
    }
    if (value === null) continue
    for (const c of parseTags(value)) out.push({ test: c.test, order: c.order, handle, start })
  }
  return out
}

export function scanManifest(root: string, prefix: string): Manifest {
  const files: string[] = []
  walk(join(root, 'src'), files)
  const manifest: Manifest = { files: {}, tests: {} }
  for (const file of files.sort()) {
    const entries = scanSource(readFileSync(file, 'utf8'), prefix)
    if (!entries.length) continue
    const rel = relative(root, file).split(sep).join('/')
    manifest.files[rel] = entries
    for (const e of entries) {
      const t = (manifest.tests[e.test] ??= { files: [], start: null })
      if (!t.files.includes(rel)) t.files.push(rel)
      if (e.start && !t.start) t.start = e.start
    }
  }
  return manifest
}

export function writeManifest(root: string, manifest: Manifest): string {
  const file = manifestFile(root)
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, JSON.stringify(manifest, null, 2) + '\n')
  return file
}

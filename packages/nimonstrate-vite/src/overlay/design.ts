import { HOST_ATTR } from './dom'

export interface Design {
  found: boolean
  box: { x: number; y: number; w: number; h: number }
  tag: string
  text: string
  font: string
  size: string
  weight: string
  lineHeight: string
  letterSpacing: string
  color: string
  background: string
  backgroundImage: string
  border: string
  radius: string
  shadow: string
  padding: string
  margin: string
  gap: string
  display: string
  flex: string
  width: string
  height: string
  opacity: string
  cursor: string
  transition: string
  tokens: Record<string, string>
}

function first(selector: string): Element | null {
  try {
    for (const el of document.querySelectorAll(selector)) {
      if (!el.closest(`[${HOST_ATTR}]`)) return el
    }
  } catch {
    return null
  }
  return null
}

export function styleAt(x: number, y: number): Design {
  const stack = document.elementsFromPoint(x, y).filter((e) => !e.closest(`[${HOST_ATTR}]`))
  return describe(stack[0] ?? null)
}

export function style(selector: string): Design {
  return describe(first(selector))
}

function describe(el: Element | null): Design {
  if (!el) return { found: false } as Design
  const s = getComputedStyle(el)
  const r = el.getBoundingClientRect()
  const fam = s.fontFamily.split(',')[0].replace(/["']/g, '').trim()
  const tokens: Record<string, string> = {}
  const rootStyle = getComputedStyle(document.documentElement)
  for (const prop of ['color', 'background-color', 'border-color', 'font-family', 'font-size', 'border-radius']) {
    const v = s.getPropertyValue(prop)
    const match = v.match(/var\((--[^,)]+)/)
    if (match) tokens[prop] = match[1] + ' = ' + rootStyle.getPropertyValue(match[1]).trim()
  }
  return {
    found: true,
    box: { x: r.x, y: r.y, w: r.width, h: r.height },
    tag: el.tagName.toLowerCase(),
    text: (el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 80),
    font: fam,
    size: s.fontSize,
    weight: s.fontWeight,
    lineHeight: s.lineHeight,
    letterSpacing: s.letterSpacing,
    color: s.color,
    background: s.backgroundColor,
    backgroundImage: s.backgroundImage === 'none' ? '' : s.backgroundImage,
    border: s.borderTopWidth === '0px' ? '' : `${s.borderTopWidth} ${s.borderTopStyle} ${s.borderTopColor}`,
    radius: s.borderRadius,
    shadow: s.boxShadow === 'none' ? '' : s.boxShadow,
    padding: s.padding,
    margin: s.margin,
    gap: s.gap === 'normal' ? '' : s.gap,
    display: s.display,
    flex: s.display === 'flex' || s.display === 'inline-flex' ? `${s.flexDirection} ${s.justifyContent} ${s.alignItems}`.trim() : '',
    width: s.width,
    height: s.height,
    opacity: s.opacity,
    cursor: s.cursor,
    transition: s.transition === 'all 0s ease 0s' ? '' : s.transition,
    tokens,
  }
}

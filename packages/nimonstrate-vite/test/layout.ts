function collapsed(el: Element): boolean {
  for (let cur: Element | null = el; cur; cur = cur.parentElement) {
    if (cur.hasAttribute('hidden') || getComputedStyle(cur).display === 'none') return true
  }
  return false
}

Element.prototype.getBoundingClientRect = function (this: Element) {
  const empty = collapsed(this)
  const width = empty ? 0 : 100
  const height = empty ? 0 : 20
  return { x: 0, y: 0, left: 0, top: 0, right: width, bottom: height, width, height, toJSON: () => ({}) } as DOMRect
}

const computed = window.getComputedStyle.bind(window)

window.getComputedStyle = (el: Element) => computed(el)

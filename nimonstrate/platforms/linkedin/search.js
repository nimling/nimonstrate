(() => {
  const main = document.querySelector('main') || document.body
  const kind = location.pathname.split('/')[3] || 'all'
  const wanted = { people: '/in/', companies: '/company/', schools: '/school/', jobs: '/jobs/view/', content: '/feed/update/', groups: '/groups/' }[kind]
  const seen = new Map()
  for (const link of main.querySelectorAll('a[href]')) {
    const href = link.href.split('?')[0].replace(/\/$/, '')
    const path = new URL(link.href).pathname
    const matches = wanted ? path.includes(wanted) : /^\/(in|company|school|jobs\/view|feed\/update)\//.test(path)
    if (!matches || /\/(company|school)\/[^/]+\/(posts|people|jobs|life)/.test(path)) continue
    const card = link.closest('li') || link.closest('[data-chameleon-result-urn], [data-urn]') || link.parentElement
    const lines = (card?.innerText || '').split('\n').map(line => line.trim()).filter((line, index, all) => line && line !== all[index - 1])
    const title = link.innerText.trim().split('\n')[0] || lines[0] || ''
    if (!title && !lines.length) continue
    const held = seen.get(href) || { title, kind: path.split('/')[1] === 'in' ? 'person' : path.split('/')[1], lines: [], url: href }
    if (!held.title) held.title = title
    if (lines.length > held.lines.length) held.lines = lines.filter(line => line !== held.title && !/^(connect|follow|message|save|koble til|følg|melding|lagre)$/i.test(line)).slice(0, 8)
    seen.set(href, held)
  }
  const total = (main.innerText.match(/(?:about\s+|ca\.\s+)?([\d\s,.\u00a0]+)\s+(results|resultater)/i) || [])[1] || ''
  return { url: location.href, kind, total: total.trim(), items: [...seen.values()] }
})()

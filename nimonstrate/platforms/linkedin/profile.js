(() => {
  const main = document.querySelector('main') || document.body
  const text = node => (node?.innerText || '').trim()
  const lines = node => text(node).split('\n').map(line => line.trim()).filter((line, index, all) => line && line !== all[index - 1])
  const name = text(main.querySelector('h1'))
  const top = main.querySelector('h1')?.closest('section') || main
  const head = lines(top)
  const sections = {}
  for (const section of main.querySelectorAll('section')) {
    const title = text(section.querySelector('h2, [id][class*="anchor"] ~ div h2')).split('\n')[0].toLowerCase()
    if (!title || section === top) continue
    const entries = [...section.querySelectorAll('li')].filter(entry => !entry.querySelector('li')).map(entry => lines(entry).join(' | ')).filter(Boolean)
    sections[title] = entries.length ? entries.slice(0, 60) : lines(section).slice(1).join('\n').slice(0, 6000)
  }
  const after = head.slice(head.indexOf(name) + 1).filter(line => !/^(he|she|they|han|hun|de)\/|^\(.*\)$|^·|degree connection|^(1st|2nd|3rd)/i.test(line))
  return {
    url: location.origin + location.pathname,
    handle: location.pathname.split('/')[2],
    name,
    headline: after[0] || '',
    location: after.find(line => /,/.test(line) && line.length < 80 && line !== after[0]) || '',
    connections: (text(top).match(/([\d+,.\s]+)\s+(connections|forbindelser)/i) || [])[1]?.trim() || '',
    followers: (text(top).match(/([\d+,.\s]+)\s+(followers|følgere)/i) || [])[1]?.trim() || '',
    company_urls: [...new Set([...main.querySelectorAll('a[href*="/company/"]')].map(link => link.href.split('?')[0]))].slice(0, 30),
    sections
  }
})()

(() => {
  const text = node => (node?.innerText || '').replace(/\s+\n/g, '\n').trim()
  const main = document.querySelector('main') || document.body
  const body = text(main)
  const lines = body.split('\n').map(line => line.trim()).filter(Boolean)
  const number = pattern => {
    const found = body.match(pattern)
    return found ? found[1].replace(/[\s,.\u00a0](?=\d{3})/g, '') : ''
  }
  const facts = {}
  for (const term of main.querySelectorAll('dt')) {
    const value = []
    for (let next = term.nextElementSibling; next && next.tagName === 'DD'; next = next.nextElementSibling) value.push(text(next))
    if (text(term)) facts[text(term).toLowerCase()] = value.join('\n')
  }
  const heading = [...main.querySelectorAll('h2, h3')].find(node => /^(overview|about|oversikt|om)\b/i.test(text(node)))
  const section = heading?.closest('section')
  const description = section ? text(section.querySelector('p')) || text(section).split('\n').slice(1).find(line => line.length > 80) || '' : ''
  const meta = [...document.querySelectorAll('meta[property="og:description"], meta[name="description"]')].map(node => node.content).join(' ')
  const title = text(main.querySelector('h1')) || document.title.split('|')[0].trim()
  const website = [...main.querySelectorAll('a[href^="http"]')].map(link => link.href).find(href => !/linkedin\.com|lnkd\.in/.test(href) || /linkedin\.com\/redir/.test(href)) || ''
  return {
    url: location.origin + location.pathname,
    handle: location.pathname.split('/')[2],
    name: title,
    tagline: lines[lines.indexOf(title) + 1] || '',
    description,
    followers: number(/([\d\s,.\u00a0]+[KMkm]?)\s+(followers|følgere)/),
    employees_on_linkedin: number(/([\d\s,.\u00a0]+)\s+(associated members|employees on linkedin|tilknyttede medlemmer)/i),
    website,
    facts,
    meta
  }
})()

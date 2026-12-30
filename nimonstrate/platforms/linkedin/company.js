(() => {
  const main = document.querySelector('main') || document.body
  const lines = (main.innerText || '').split('\n').map(line => line.trim()).filter(Boolean)
  const body = lines.join('\n')
  const first = pattern => ((body.match(pattern) || [])[1] || '').trim()
  const labels = {
    website: /^(website|nettsted)$/i,
    industry: /^(industry|bransje)$/i,
    size: /^(company size|bedriftsstørrelse)$/i,
    headquarters: /^(headquarters|hovedkontor)$/i,
    founded: /^(founded|grunnlagt)$/i,
    type: /^(type)$/i,
    specialties: /^(specialties|spesialiteter|spesialområder)$/i,
    phone: /^(phone|telefon)$/i
  }
  const isLabel = line => Object.values(labels).some(pattern => pattern.test(line))
  const facts = {}
  lines.forEach((line, index) => {
    for (const [key, pattern] of Object.entries(labels)) {
      if (pattern.test(line) && !facts[key] && lines[index + 1] && !isLabel(lines[index + 1])) facts[key] = lines[index + 1]
    }
  })
  const start = lines.findIndex(line => /^(overview|oversikt)$/i.test(line))
  const about = []
  for (let index = start + 1; start >= 0 && index < lines.length && !isLabel(lines[index]); index++) about.push(lines[index])
  const outside = [...main.querySelectorAll('a[href]')].map(link => {
    try {
      const url = new URL(link.href)
      if (/linkedin\.com$/.test(url.hostname) && url.pathname.startsWith('/safety/go')) return url.searchParams.get('url') || ''
      return /linkedin\.com$|lnkd\.in$/.test(url.hostname) ? '' : link.href
    } catch { return '' }
  }).filter(Boolean)
  const name = (main.querySelector('h1')?.innerText || '').trim() || lines[0] || document.title.split(':')[0].trim()
  return {
    url: location.origin + location.pathname,
    handle: location.pathname.split('/')[2],
    name,
    tagline: lines[lines.indexOf(name) + 1] || '',
    description: about.join('\n'),
    followers: first(/(\d[\d\s,.\u00a0]*(?:\s?(?:K|M|k|m|mill\.?|tusen))?\+?)\s+(?:followers|følgere)/),
    employees: first(/(\d[\d\s,.\u00a0]*[KMkm]?\+?)\s+(?:employees|ansatte)/),
    employees_on_linkedin: first(/(\d[\d\s,.\u00a0]*)\s+(?:associated members|tilknyt\S*\s+medlemmer|employees on linkedin)/i).replace(/[\s\u00a0]/g, ''),
    website: facts.website && /\./.test(facts.website) ? facts.website : outside[0] || '',
    facts
  }
})()

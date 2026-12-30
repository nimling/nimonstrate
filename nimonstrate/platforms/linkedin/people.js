(() => {
  const main = document.querySelector('main') || document.body
  const seen = new Map()
  for (const link of main.querySelectorAll('a[href*="/in/"]')) {
    const url = link.href.split('?')[0].replace(/\/$/, '')
    const card = link.closest('li') || link.parentElement
    const lines = (card?.innerText || link.innerText).split('\n').map(line => line.trim()).filter(Boolean)
    const name = (link.innerText.trim().split('\n')[0] || lines[0] || '').replace(/\s+View .*$/i, '')
    if (!name || /linkedin member|linkedin-medlem|kolleg|coworker|works? here|jobber her/i.test(name)) continue
    const held = seen.get(url) || { name: name.trim(), headline: '', degree: '', url }
    held.headline = held.headline || lines.find(line => line !== name && line.length > 12 && !/^(connect|follow|message|koble til|følg|melding)$/i.test(line) && !/mutual connection|felles forbindelse/i.test(line)) || ''
    held.degree = held.degree || (lines.find(line => /^[·•\s]*(1st|2nd|3rd\+?|1\.|2\.|3\.\+?)/.test(line)) || '').replace(/^[·•\s]+/, '')
    seen.set(url, held)
  }
  const total = (main.innerText.match(/([\d\s,.\u00a0]+)\s+(associated members|tilknyttede medlemmer|members|medlemmer)/i) || [])[1] || ''
  return { url: location.href, company: location.pathname.split('/')[2], total: total.trim(), items: [...seen.values()] }
})()

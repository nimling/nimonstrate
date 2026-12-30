(() => {
  const text = node => (node?.innerText || '').trim()
  const main = document.querySelector('[role="main"]') || document.body
  const kind = location.pathname.split('/')[2] || 'top'
  const seen = new Map()
  for (const card of main.querySelectorAll('[role="article"], [role="feed"] > div')) {
    const link = [...card.querySelectorAll('a[href]')].find(a => text(a) && /facebook\.com\/(?!search|hashtag|l\.php)/.test(a.href))
    if (!link) continue
    const url = link.href.split('?__')[0].split('&__')[0]
    const lines = text(card).split('\n').map(line => line.trim()).filter((line, index, all) => line && line !== all[index - 1])
    const title = text(link).split('\n')[0]
    if (!seen.has(url)) seen.set(url, { title, lines: lines.filter(line => line !== title && !/^(follow|like|join|add friend|message|følg|liker|bli med|legg til venn|melding)$/i.test(line)).slice(0, 10), url })
  }
  return { url: location.href, kind, query: new URLSearchParams(location.search).get('q') || '', items: [...seen.values()] }
})()

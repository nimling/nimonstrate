(async () => {
  const seen = new Set()
  const items = []
  const within = document.querySelector('main') || document
  for (const link of within.querySelectorAll('a[href*="/comments/"]')) {
    const url = new URL(link.href, location.origin)
    if (!/^\/r\/[^/]+\/comments\/[^/]+\/[^/]+\/?$/.test(url.pathname)) continue
    const title = (link.getAttribute('aria-label') || link.innerText || '').trim()
    if (!title || /thumbnail image$/.test(title) || seen.has(url.pathname)) continue
    seen.add(url.pathname)
    let card = link.parentElement
    for (let up = 0; up < 8 && card.parentElement && !card.querySelector('time'); up++) card = card.parentElement
    const time = card.querySelector('time')
    const counts = [...card.querySelectorAll('faceplate-number')].map(shown => Number(shown.getAttribute('number')))
    const parts = url.pathname.split('/')
    items.push({
      id: 't3_' + parts[4],
      title,
      subreddit: parts[2],
      score: counts.length > 0 ? counts[0] : null,
      comments: counts.length > 1 ? counts[1] : null,
      created: time ? time.getAttribute('datetime') || '' : '',
      url: url.origin + url.pathname
    })
  }
  return { url: location.href, after: '', items }
})()

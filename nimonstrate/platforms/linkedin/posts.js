(() => {
  const main = document.querySelector('main') || document.body
  const text = node => (node?.innerText || '').trim()
  const cards = [...main.querySelectorAll('[data-urn^="urn:li:activity"], [data-id^="urn:li:activity"], [data-urn^="urn:li:share"], [data-urn^="urn:li:ugcPost"]')]
  const count = (body, pattern) => ((body.match(pattern) || [])[1] || '').trim()
  const items = cards.map(card => {
    const urn = card.getAttribute('data-urn') || card.getAttribute('data-id')
    const body = text(card)
    const author = card.querySelector('a[href*="/in/"], a[href*="/company/"], a[href*="/school/"]')
    const said = card.querySelector('.update-components-text, .feed-shared-update-v2__description, [class*="commentary"], [dir="ltr"]')
    const lines = body.split('\n').map(line => line.trim()).filter(Boolean)
    return {
      id: urn,
      author: (text(author).split('\n')[0] || lines[0] || '').trim(),
      author_url: author ? author.href.split('?')[0] : '',
      age: lines.find(line => /^\d+\s?(s|m|h|d|w|mo|yr|t|u|md|år)\b/.test(line)) || '',
      text: (text(said) || lines.slice(1).sort((a, b) => b.length - a.length)[0] || '').slice(0, 6000),
      reactions: count(body, /(?:^|\n)([\d\s,.\u00a0]+)\n?(?:reactions?|reaksjoner)?(?=\n)/),
      comments: count(body, /([\d\s,.\u00a0]+)\s+(?:comments?|kommentarer)/i),
      reposts: count(body, /([\d\s,.\u00a0]+)\s+(?:reposts?|delinger)/i),
      url: 'https://www.linkedin.com/feed/update/' + urn + '/'
    }
  }).filter(item => item.text || item.author)
  return { url: location.href, items }
})()

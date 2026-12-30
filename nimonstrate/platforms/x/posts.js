(() => {
  const text = node => (node?.innerText || '').trim()
  const count = (card, name) => {
    const label = card.querySelector('[data-testid="' + name + '"], [data-testid="un' + name + '"]')?.getAttribute('aria-label') || ''
    return (label.match(/[\d.,\s]+[KMkm]?/) || [''])[0].trim()
  }
  const items = [...document.querySelectorAll('article[data-testid="tweet"]')].map(card => {
    const stamp = card.querySelector('time')
    const link = stamp?.closest('a')?.href || ''
    const names = text(card.querySelector('[data-testid="User-Name"]')).split('\n').map(line => line.trim()).filter(Boolean)
    return {
      id: (link.match(/status\/(\d+)/) || [])[1] || '',
      author: names[0] || '',
      handle: (names.find(line => line.startsWith('@')) || '').slice(1),
      created: stamp?.getAttribute('datetime') || '',
      text: text(card.querySelector('[data-testid="tweetText"]')),
      replies: count(card, 'reply'),
      reposts: count(card, 'retweet'),
      likes: count(card, 'like'),
      views: ((card.querySelector('a[href$="/analytics"]')?.getAttribute('aria-label') || '').match(/[\d.,\s]+[KMkm]?/) || [''])[0].trim(),
      reposted_by: text(card.querySelector('[data-testid="socialContext"]')),
      links: [...new Set([...card.querySelectorAll('[data-testid="tweetText"] a[href], [data-testid="card.wrapper"] a[href]')].map(a => a.href))],
      media: card.querySelectorAll('[data-testid="tweetPhoto"], [data-testid="videoPlayer"]').length,
      url: link
    }
  }).filter(item => item.id || item.text)
  const accounts = [...document.querySelectorAll('[data-testid="UserCell"], button[data-testid="UserCell"]')].map(cell => {
    const lines = text(cell).split('\n').map(line => line.trim()).filter(Boolean)
    const handle = (lines.find(line => line.startsWith('@')) || '').slice(1)
    return { name: lines[0] || '', handle, bio: lines.filter(line => line !== lines[0] && !line.startsWith('@') && !/^(follow|following|follows you)$/i.test(line)).join(' '), url: handle ? 'https://x.com/' + handle : '' }
  }).filter(account => account.handle)
  return { url: location.href, accounts, items: items.length || !accounts.length ? items : accounts }
})()

(() => {
  const text = node => (node?.innerText || '').trim()
  const part = name => text(document.querySelector('[data-testid="' + name + '"]'))
  const handle = location.pathname.split('/')[1]
  const names = part('UserName').split('\n').map(line => line.trim()).filter(Boolean)
  const tally = suffix => text(document.querySelector('a[href$="/' + suffix + '" i]')).split(/\s/)[0]
  const count = (card, name) => ((card.querySelector('[data-testid="' + name + '"], [data-testid="un' + name + '"]')?.getAttribute('aria-label') || '').match(/[\d.,\s]+[KMkm]?/) || [''])[0].trim()
  const items = [...document.querySelectorAll('article[data-testid="tweet"]')].map(card => {
    const stamp = card.querySelector('time')
    const link = stamp?.closest('a')?.href || ''
    return {
      id: (link.match(/status\/(\d+)/) || [])[1] || '',
      own: link.toLowerCase().includes('/' + handle.toLowerCase() + '/status/'),
      pinned: /pinned|festet/i.test(text(card.querySelector('[data-testid="socialContext"]'))),
      created: stamp?.getAttribute('datetime') || '',
      text: text(card.querySelector('[data-testid="tweetText"]')),
      replies: count(card, 'reply'),
      reposts: count(card, 'retweet'),
      likes: count(card, 'like'),
      url: link
    }
  }).filter(item => item.id).sort((a, b) => (b.created || '').localeCompare(a.created || ''))
  return {
    url: 'https://x.com/' + handle,
    handle,
    name: names[0] || '',
    verified: !!document.querySelector('[data-testid="UserName"] [data-testid="icon-verified"]'),
    bio: part('UserDescription'),
    location: part('UserLocation'),
    link: document.querySelector('[data-testid="UserUrl"]')?.href || part('UserUrl'),
    joined: part('UserJoinDate'),
    category: part('UserProfessionalCategory'),
    following: tally('following'),
    followers: tally('verified_followers') || tally('followers'),
    posts: (text(document.querySelector('[data-testid="primaryColumn"] h2')?.parentElement?.parentElement).match(/([\d.,\s]+[KMkm]?)\s+(posts|innlegg)/i) || [])[1]?.trim() || '',
    items
  }
})()

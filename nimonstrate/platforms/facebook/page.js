(() => {
  const text = node => (node?.innerText || '').trim()
  const main = document.querySelector('[role="main"]') || document.body
  const body = text(main)
  const figure = pattern => ((body.match(pattern) || [])[1] || '').trim()
  const head = text(main.querySelector('h1')).split('\n')[0]
  const top = body.slice(0, 1500).split('\n').map(line => line.trim()).filter(Boolean)
  const items = [...main.querySelectorAll('[role="article"]')].filter(card => !card.parentElement?.closest('[role="article"]')).map(card => {
    const whole = text(card)
    const said = [...card.querySelectorAll('[data-ad-preview="message"], [data-ad-comet-preview="message"], [dir="auto"]')].map(text).filter(Boolean).sort((a, b) => b.length - a.length)[0] || ''
    const author = card.querySelector('h2 a, h3 a, h4 a, strong a') || [...card.querySelectorAll('a[href]')].find(link => text(link).length > 1 && !/^\d+\s?[smhdwy]$|^\d+\s?(min|hr|t|u|d)/i.test(text(link)))
    const stamp = [...card.querySelectorAll('a[href*="/posts/"], a[href*="/permalink"], a[href*="story_fbid"], a[href*="/videos/"], a[href*="/photos/"], a[href*="/reel/"]')][0]
    const counts = whole.split('\n').map(line => line.trim())
    return {
      author: text(author).split('\n')[0],
      author_url: author ? author.href.split('?')[0] : '',
      text: said.slice(0, 8000),
      reactions: (card.querySelector('[aria-label*="reaction" i], [aria-label*="reaksjon" i]')?.getAttribute('aria-label') || '').trim() || counts.find(line => /^[\d.,\s]+[KMkm]?$/.test(line)) || '',
      comments: (whole.match(/([\d.,\s]+[KMkm]?)\s+(comments?|kommentarer)/i) || [])[1]?.trim() || '',
      shares: (whole.match(/([\d.,\s]+[KMkm]?)\s+(shares?|delinger)/i) || [])[1]?.trim() || '',
      links: [...new Set([...card.querySelectorAll('a[href^="http"]')].map(a => a.href).filter(href => !/facebook\.com|fb\.com/.test(new URL(href).hostname) || href.includes('l.facebook.com/l.php')))].slice(0, 10),
      url: stamp ? stamp.href.split('&__')[0].split('?__')[0] : ''
    }
  }).filter(item => item.text || item.url)
  return {
    url: location.origin + location.pathname,
    name: head || top[0] || document.title.split('|')[0].trim(),
    category: top.slice(0, 12).find(line => line.length < 60 && /(company|organi[sz]ation|business|brand|community|media|news|shop|store|service|agency|school|university|artist|public figure|nonprofit|government|selskap|bedrift|organisasjon)/i.test(line) && !/followers|følgere/i.test(line)) || '',
    followers: figure(/([\d.,\s]+[KMkm]?)\s+(followers|følgere)/i),
    likes: figure(/([\d.,\s]+[KMkm]?)\s+(likes|liker)/i),
    members: figure(/([\d.,\s]+[KMkm]?)\s+(members|medlemmer)/i),
    intro: top.slice(0, 25),
    links: [...new Set([...main.querySelectorAll('a[href*="l.facebook.com/l.php"]')].map(a => { try { return new URL(a.href).searchParams.get('u') || a.href } catch { return a.href } }))].slice(0, 20),
    items
  }
})()

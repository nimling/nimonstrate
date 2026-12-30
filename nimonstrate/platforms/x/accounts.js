(() => {
  const text = node => (node?.innerText || '').trim()
  const seen = new Map()
  for (const cell of document.querySelectorAll('[data-testid="UserCell"]')) {
    const lines = text(cell).split('\n').map(line => line.trim()).filter(Boolean)
    const handle = (lines.find(line => line.startsWith('@')) || '').slice(1)
    if (!handle || seen.has(handle)) continue
    seen.set(handle, {
      name: lines[0] || '',
      handle,
      follows_you: lines.some(line => /^follows you$|^følger deg$/i.test(line)),
      bio: lines.filter(line => line !== lines[0] && !line.startsWith('@') && !/^(follow|following|follows you|følg|følger|følger deg)$/i.test(line)).join(' '),
      url: 'https://x.com/' + handle
    })
  }
  return { url: location.href, of: location.pathname.split('/')[1], list: location.pathname.split('/')[2], items: [...seen.values()] }
})()

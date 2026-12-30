(() => {
  const main = document.querySelector('main') || document.body
  const seen = new Map()
  for (const link of main.querySelectorAll('a[href*="/jobs/view/"]')) {
    const url = link.href.split('?')[0].replace(/\/$/, '')
    const card = link.closest('li') || link.parentElement
    const lines = (card?.innerText || '').split('\n').map(line => line.trim()).filter((line, index, all) => line && line !== all[index - 1])
    const title = link.innerText.trim().split('\n')[0] || lines[0] || ''
    if (title && !seen.has(url)) seen.set(url, { title, lines: lines.filter(line => line !== title).slice(0, 6), url })
  }
  return { url: location.href, company: location.pathname.split('/')[2], items: [...seen.values()] }
})()

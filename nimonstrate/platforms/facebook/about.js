(() => {
  const text = node => (node?.innerText || '').trim()
  const main = document.querySelector('[role="main"]') || document.body
  const lines = text(main).split('\n').map(line => line.trim()).filter((line, index, all) => line && line !== all[index - 1])
  const outside = [...new Set([...main.querySelectorAll('a[href*="l.facebook.com/l.php"]')].map(a => { try { return new URL(a.href).searchParams.get('u') || a.href } catch { return a.href } }))]
  return {
    url: location.origin + location.pathname,
    name: text(main.querySelector('h1')).split('\n')[0] || document.title.split('|')[0].trim(),
    emails: [...new Set(text(main).match(/[\w.+-]+@[\w-]+\.[\w.-]+/g) || [])],
    phones: [...new Set(text(main).match(/\+?\d[\d\s()-]{6,}\d/g) || [])].slice(0, 10),
    links: outside,
    items: lines.slice(0, 200).map(line => ({ line }))
  }
})()

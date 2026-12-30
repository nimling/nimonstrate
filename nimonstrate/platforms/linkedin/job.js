(() => {
  const main = document.querySelector('main') || document.body
  const text = node => (node?.innerText || '').trim()
  const company = main.querySelector('a[href*="/company/"]')
  const described = main.querySelector('#job-details, [class*="jobs-description__content"], [class*="description__text"], article')
  const head = text(main.querySelector('h1')?.closest('div')?.parentElement).split('\n').map(line => line.trim()).filter(Boolean)
  return {
    url: location.origin + location.pathname,
    id: location.pathname.split('/')[3],
    title: text(main.querySelector('h1')),
    company: text(company).split('\n')[0],
    company_url: company ? company.href.split('?')[0] : '',
    details: head.slice(0, 12),
    description: text(described).slice(0, 20000)
  }
})()

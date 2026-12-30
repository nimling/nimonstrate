(async () => {
  const path = location.pathname.replace(/\/$/, '').replace(/\/about$/, '')
  const answer = await fetch(path + '/about.json?raw_json=1', { credentials: 'include', headers: { accept: 'application/json' } })
  if (!answer.ok) return { error: 'the subreddit answered ' + answer.status }
  const { data } = await answer.json()
  const rules = await fetch(path + '/about/rules.json?raw_json=1', { credentials: 'include', headers: { accept: 'application/json' } })
  const listed = rules.ok ? (await rules.json()).rules || [] : []
  return {
    url: 'https://www.reddit.com' + data.url,
    name: data.display_name,
    title: data.title,
    description: data.public_description,
    sidebar: (data.description || '').slice(0, 8000),
    members: data.subscribers,
    online: data.accounts_active ?? null,
    created: new Date(data.created_utc * 1000).toISOString(),
    kind: data.subreddit_type,
    nsfw: data.over18,
    items: listed.map(rule => ({ rule: rule.short_name, text: rule.description || '' }))
  }
})()

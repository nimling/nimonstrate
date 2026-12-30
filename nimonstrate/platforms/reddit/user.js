(async () => {
  const name = location.pathname.split('/')[2]
  const get = path => fetch(path, { credentials: 'include', headers: { accept: 'application/json' } })
  const about = await get('/user/' + name + '/about.json?raw_json=1')
  if (!about.ok) return { error: 'the user answered ' + about.status }
  const { data } = await about.json()
  const feed = await get('/user/' + name + '.json?raw_json=1&limit=50')
  const children = feed.ok ? (await feed.json()).data.children : []
  return {
    url: 'https://www.reddit.com/user/' + data.name + '/',
    name: data.name,
    created: new Date(data.created_utc * 1000).toISOString(),
    post_karma: data.link_karma,
    comment_karma: data.comment_karma,
    about: data.subreddit?.public_description || '',
    moderator: data.is_mod,
    employee: data.is_employee,
    hidden: feed.ok && !children.length && /keep their posts hidden|holder innleggene sine skjult/i.test(document.body.innerText),
    items: children.map(({ kind, data: entry }) => ({
      kind: kind === 't3' ? 'post' : 'comment',
      id: entry.name,
      subreddit: entry.subreddit,
      title: entry.title || entry.link_title || '',
      score: entry.score,
      created: new Date(entry.created_utc * 1000).toISOString(),
      text: (entry.selftext || entry.body || '').slice(0, 4000),
      url: 'https://www.reddit.com' + entry.permalink
    }))
  }
})()

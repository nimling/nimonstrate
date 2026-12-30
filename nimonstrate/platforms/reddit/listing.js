(async () => {
  const query = new URLSearchParams(location.search)
  query.set('raw_json', '1')
  if (!query.has('limit')) query.set('limit', '50')
  const path = location.pathname.replace(/\/$/, '')
  const answer = await fetch(path + '.json?' + query, { credentials: 'include', headers: { accept: 'application/json' } })
  if (!answer.ok) return { error: 'the listing answered ' + answer.status }
  const held = await answer.json()
  const items = (held.data?.children || []).filter(child => child.kind === 't3').map(({ data }) => ({
    id: data.name,
    title: data.title,
    subreddit: data.subreddit,
    author: data.author,
    score: data.score,
    upvote_ratio: data.upvote_ratio,
    comments: data.num_comments,
    created: new Date(data.created_utc * 1000).toISOString(),
    flair: data.link_flair_text || '',
    nsfw: data.over_18,
    pinned: data.stickied,
    link: data.is_self ? '' : data.url,
    domain: data.domain,
    text: (data.selftext || '').slice(0, 4000),
    url: 'https://www.reddit.com' + data.permalink
  }))
  return { url: location.href, after: held.data?.after || '', items }
})()

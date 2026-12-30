(async () => {
  const path = location.pathname.replace(/\/$/, '')
  const answer = await fetch(path + '.json?raw_json=1&limit=500', { credentials: 'include', headers: { accept: 'application/json' } })
  if (!answer.ok) return { error: 'the thread answered ' + answer.status }
  const [posts, replies] = await answer.json()
  const data = posts.data.children[0].data
  const items = []
  let more = 0
  const walk = (children, depth) => {
    for (const child of children || []) {
      if (child.kind === 'more') { more += child.data.count || 0; continue }
      if (child.kind !== 't1') continue
      const comment = child.data
      items.push({
        id: comment.name,
        parent: comment.parent_id,
        depth,
        author: comment.author,
        score: comment.score,
        created: new Date(comment.created_utc * 1000).toISOString(),
        op: comment.is_submitter,
        text: comment.body || '',
        url: 'https://www.reddit.com' + comment.permalink
      })
      walk(comment.replies?.data?.children, depth + 1)
    }
  }
  walk(replies.data.children, 0)
  return {
    url: 'https://www.reddit.com' + data.permalink,
    post: {
      id: data.name,
      title: data.title,
      subreddit: data.subreddit,
      author: data.author,
      score: data.score,
      upvote_ratio: data.upvote_ratio,
      comments: data.num_comments,
      created: new Date(data.created_utc * 1000).toISOString(),
      flair: data.link_flair_text || '',
      link: data.is_self ? '' : data.url,
      text: data.selftext || ''
    },
    not_loaded: more,
    items
  }
})()

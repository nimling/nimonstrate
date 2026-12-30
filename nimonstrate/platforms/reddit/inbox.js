(async () => {
  const answer = await fetch('/message/inbox.json?raw_json=1&limit=50', { credentials: 'include', headers: { accept: 'application/json' } })
  if (!answer.ok) return { error: 'the inbox answered ' + answer.status + ', which it does when the account is not signed in' }
  const held = await answer.json()
  return {
    url: location.href,
    items: held.data.children.map(({ kind, data }) => ({
      kind: kind === 't4' ? 'message' : 'reply',
      id: data.name,
      from: data.author,
      subject: data.subject,
      subreddit: data.subreddit || '',
      unread: data.new,
      created: new Date(data.created_utc * 1000).toISOString(),
      text: data.body || '',
      url: data.context ? 'https://www.reddit.com' + data.context : ''
    }))
  }
})()

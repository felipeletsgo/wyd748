interface Revision {
  feed: number;
  date: string;
  receipt: string;
  news: string;
}

interface Manifest {
  feedVersion: number;
  publishedAt: string | null;
  clientVersion: string;
  patch: { url: string };
}

export function checkReleases(index: readonly Revision[],
  changes: readonly { date: string; title: string }[],
  posts: readonly { date: string; slug: string }[], manifest: Manifest) {
  const clients = changes.filter(entry => entry.title.startsWith('Client 7.48.'));
  const articles = new Map(posts.filter(post => post.slug.startsWith('client-7-48-')).map(post => [post.slug, post.date]));
  if (!index.length || clients.length !== index.length) throw new Error('Unindexed or missing client release');
  const latest = index[0];
  if (latest.feed !== manifest.feedVersion || latest.date !== manifest.publishedAt ||
    manifest.patch.url !== '/patch/patch-' + latest.feed + '.zip') throw new Error('Latest portal receipt differs');
  for (const [i, row] of index.entries()) {
    const suffix = row.feed === 48200 ? '2' : String(row.feed - 48000).padStart(3, '0');
    const version = '7.48.' + suffix;
    if (!Number.isSafeInteger(row.feed) || !row.receipt.trim() || (i && row.feed >= index[i - 1].feed) ||
      !clients[i].title.startsWith('Client ' + version + ' ') || clients[i].date !== row.date ||
      (i === 0 && version !== manifest.clientVersion)) throw new Error('Invalid changelog revision ' + row.feed);
    const slug = 'client-7-48-' + suffix;
    if (row.news === 'article') {
      if (articles.get(slug) !== row.date) throw new Error('Missing or misdated article ' + slug);
      articles.delete(slug);
    } else if (!['hold', 'changelog-only'].includes(row.news) || articles.has(slug)) {
      throw new Error('Conflicting news disposition ' + row.feed);
    }
  }
  if (articles.size) throw new Error('Unindexed client news article');
}

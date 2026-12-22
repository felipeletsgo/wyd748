import { orderNews, parseNewsPost, type NewsPost } from './news-format';

// Loaded at build time; a malformed post fails the build.
const files = import.meta.glob('../content/news/*.md', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;

export const news = orderNews(Object.entries(files).map(([file, raw]) => parseNewsPost(file, raw)));

export function localNews(post: NewsPost, lang: string) {
  const translation = lang === 'pt-BR' ? post.portuguese : undefined;
  return { ...post, ...translation, lang: translation ? 'pt-BR' : 'en' };
}

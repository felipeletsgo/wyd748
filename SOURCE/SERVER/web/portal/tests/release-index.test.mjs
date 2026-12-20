import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { portalDist } from '../build-paths.mjs';
import ts from 'typescript';

const compiled = ts.transpileModule(readFileSync(new URL('../src/data/release-index.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
}).outputText;
const { checkReleases } = await import('data:text/javascript;base64,' + Buffer.from(compiled).toString('base64'));

const rows = JSON.parse(readFileSync(new URL('../src/data/release-index.json', import.meta.url), 'utf8'));
const root = fileURLToPath(new URL('../../../../../', import.meta.url));
const dist = process.env.WYD_TEST_RELEASE_DIST || fileURLToPath(portalDist);
const manifest = JSON.parse(readFileSync(resolve(dist, 'client-manifest.json'), 'utf8'));
const version = feed => feed === 48200 ? '2' : String(feed - 48000).padStart(3, '0');

test('every launcher revision has dated release evidence and a public disposition', () => {
  const page = readFileSync(resolve(dist, 'changelog/index.html'), 'utf8');
  const feeds = new Set(rows.map(row => row.feed));
  for (const [start, end] of [[48001, 48018], [48100, 48118], [48200, manifest.feedVersion]]) {
    for (let feed = start; feed <= end; ++feed) assert.ok(feeds.has(feed), String(feed));
  }
  assert.deepEqual(rows.filter(row => row.news === 'hold').map(row => row.feed), [48101, 48100, 48018]);
  for (const { feed, date, receipt, news } of rows) {
    const [name, heading] = receipt.split('#');
    let proof = readFileSync(resolve(root, '.agents/research', name), 'utf8');
    if (heading) {
      const section = proof.split(/^#+ /m).filter(section => section.startsWith(heading));
      assert.equal(section.length, 1, receipt);
      proof = section[0];
      assert.ok(heading.includes(String(feed)) || heading.includes('7.48.' + version(feed)), receipt);
    } else {
      assert.ok(proof.includes(String(feed)), receipt);
    }
    assert.ok(proof.includes(date) || (name + proof).includes(date.replaceAll('-', '')), receipt);
    const title = 'Client 7.48.' + version(feed) + ' ';
    const matches = page.split('<article').filter(entry => entry.includes(title));
    assert.equal(matches.length, 1, title);
    assert.ok(matches[0].includes('datetime="' + date + '"'), title);
    const article = resolve(dist, 'news/client-7-48-' + version(feed) + '/index.html');
    assert.equal(existsSync(article), news === 'article', title);
  }
});

test('the publication check rejects incomplete or inconsistent history', () => {
  const changes = rows.map(row => ({ date: row.date, title: 'Client 7.48.' + version(row.feed) + ' release' }));
  const posts = rows.filter(row => row.news === 'article').map(row => ({
    date: row.date, slug: 'client-7-48-' + version(row.feed),
  }));
  assert.throws(() => checkReleases(rows, changes.slice(1), posts, manifest), /missing client release/);
  assert.throws(() => checkReleases(rows, changes, posts.slice(1), manifest), /misdated article/);
  assert.throws(() => checkReleases(rows, changes, [...posts, { date: '2026-11-02', slug: 'client-7-48-018' }], manifest), /Conflicting/);
  assert.throws(() => checkReleases(rows, changes, posts, { ...manifest, feedVersion: 48200 }), /Latest/);
});

test('a duplicate feed or an empty evidence reference prevents publication', () => {
  const changes = rows.map(row => ({ date: row.date, title: 'Client 7.48.' + version(row.feed) + ' release' }));
  const posts = rows.filter(row => row.news === 'article').map(row => ({
    date: row.date, slug: 'client-7-48-' + version(row.feed),
  }));
  for (const change of [{ receipt: '' }, { feed: rows[0].feed }]) {
    const broken = rows.map((row, i) => i === 1 ? { ...row, ...change } : row);
    assert.throws(() => checkReleases(broken, changes, posts, manifest), /Invalid changelog revision/);
  }
});

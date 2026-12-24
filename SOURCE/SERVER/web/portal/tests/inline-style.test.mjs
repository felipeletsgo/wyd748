import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import test from 'node:test';

// The site policy is style-src 'self'. The browser ignores a style attribute.
test('page sources have no inline style attribute', () => {
  const root = new URL('../src/', import.meta.url);
  const files = readdirSync(root, { recursive: true }).map(String).filter((name) => /\.(astro|ts)$/.test(name));
  assert.ok(files.length > 20);
  const found = files.filter((name) => /\sstyle\s*=\s*["'{]/.test(readFileSync(new URL(name.replaceAll('\\', '/'), root), 'utf8')));
  assert.deepEqual(found, []);
});

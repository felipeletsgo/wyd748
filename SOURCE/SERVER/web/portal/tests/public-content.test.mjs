import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { resolve, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { portalDist } from '../build-paths.mjs';
const dist = fileURLToPath(portalDist);
const html = path => readFileSync(resolve(dist, path), 'utf8');
function pages(folder) {
  return readdirSync(folder, { withFileTypes: true }).flatMap(entry => entry.isDirectory() ? pages(resolve(folder, entry.name)) : entry.name.endsWith('.html') ? [resolve(folder, entry.name)] : []);
}
test('public content ships real static routes with valid internal links and no inline execution', () => {
  for (const path of ['guilds', 'play', 'play/getting-started', 'play/classes', 'play/server', 'play/rules', 'play/faq', 'news', 'news/account-protection', 'news/client-7-48-001', 'news/client-7-48-002', 'news/client-7-48-013', 'news/client-7-48-014', 'changelog', 'roadmap']) {
    assert.match(html(`${path}/index.html`), /<html lang="en"/);
  }
  for (const path of pages(dist).filter(path => !relative(dist, path).startsWith(`admin${sep}`))) {
    const source = readFileSync(path, 'utf8');
    const navigation = source.match(/<nav aria-label="Main navigation">([\s\S]*?)<\/nav>/)?.[1];
    assert.ok(navigation, `${path}: missing main navigation`);
    assert.equal(navigation.includes('/database/'), false, `${path}: database navigation must remain hidden`);
    assert.equal(navigation.includes('/play/'), false, `${path}: play navigation must remain hidden`);
    assert.match(navigation, /href="\/guilds\/"[^>]*>Guilds<\/a>/, `${path}: missing guild directory navigation`);
    assert.equal(/\son(?:click|load|error)=/i.test(source), false, path);
    assert.equal(/<script(?![^>]*\bsrc=)[^>]*>\s*\S/i.test(source), false, path);
    for (const match of source.matchAll(/(?:href|src)="(\/[^"?#]*)(?:[?#][^"]*)?"/g)) {
      const link = match[1]; if (link.startsWith('/patch/')) continue;
      assert.ok(existsSync(resolve(dist, `.${link}`, ...(link.endsWith('/') ? ['index.html'] : []))), `${path}: broken ${link}`);
    }
  }
});
test('download receipt identifies the current patch and full installation', () => {
  const receipt = JSON.parse(html('client-manifest.json'));
  const [latest] = JSON.parse(readFileSync(new URL('../src/data/release-index.json', import.meta.url), 'utf8'));
  const version = latest.feed === 48200 ? '2' : String(latest.feed - 48000).padStart(3, '0');
  assert.equal(receipt.version, 2);
  assert.equal(receipt.feedVersion, latest.feed);
  assert.equal(receipt.clientVersion, `7.48.${version}`);
  assert.equal(receipt.patch.url, `/patch/patch-${receipt.feedVersion}.zip`);
  assert.equal(receipt.fullClient.clientVersion, '7.48.2');
  assert.equal(receipt.updateFeed, '/patch/update.htm');
  assert.equal(receipt.fullClient.sha256, '331ccfe480143cfa20921c02007ca0dd50ecb54aa3ba16644c1b8ae2370bc94d');
  assert.equal(receipt.fullClient.sizeBytes, 261362963);
  assert.equal(receipt.minimumLauncherVersion, null);
  assert.equal(receipt.fullClient.url, 'https://drive.google.com/file/d/1VNzYivklX0UkRxIBRGOOsEmv6jn42k6-/view?usp=drive_link');
  assert.equal(new URL(receipt.fullClient.url).hostname, 'drive.google.com');
  assert.match(html('download/index.html'), /adapted native launcher/);
  assert.match(html('download/index.html'), /launcher nativo adaptado/);
  assert.equal(html('download/index.html').includes('HTTPS launcher'), false);
  assert.ok(html('download/index.html').includes(receipt.fullClient.url), 'download page does not link the full client');
  assert.ok(html('index.html').includes(`Client ${receipt.clientVersion}`));
  assert.match(html('download/index.html'), /Full installation: 7\.48\.2/);
  assert.equal(html('download/index.html').includes('href="/patch/patch-48018.zip"'), false);
  assert.ok(html('download/index.html').includes(`Clients from before the ${receipt.fullClient.clientVersion} baseline must download the full client.`));
  assert.equal(/patch-1\d{4}\.zip/.test(html('download/index.html')), false, 'retired patch ZIP still linked');
  assert.match(html('changelog/index.html'), /Client 7\.48\.001 — new full client/);
  assert.match(html('changelog/index.html'), /Client 7\.48\.017/);
  assert.match(html('news/client-7-48-002/index.html'), /Every client update is mandatory/);
  assert.equal(/Patch 100\d\d/.test(html('changelog/index.html')), false, 'retired patch history still listed');
  assert.match(html('news/client-7-48-001/index.html'), /choose the game language/);
  assert.match(html('news/client-7-48-013/index.html'), /Master.*Elite/s);
  assert.match(html('news/client-7-48-017/index.html'), /Cube.*Mystic Land/s);
  assert.match(html('news/server-stability-2026-11-01/index.html'), /database delay.*No client update is needed/s);
  assert.match(html('changelog/index.html'), /Server update — fewer disconnects/);
  assert.ok(html('changelog/index.html').includes(receipt.clientVersion));
  assert.ok(html('news/index.html').includes('client-7-48-206'));
  assert.match(html('news/client-7-48-206/index.html'), /28 skills.*28 habilidades/s);
  assert.match(html('news/client-7-48-205/index.html'), /ClientSettings\.txt.*2130, 2102/s);
  const questNews = html('news/client-7-48-204/index.html');
  assert.match(questNews, /online Mortals.*same channel and gameplay space.*up to 10%.*server rate.*displayed level 351.*only 1 EXP/s);
  assert.match(questNews, /Mortais.*online no mesmo canal e espaço de jogo.*até 10%.*taxa do servidor.*nível 351.*só 1 EXP/s);
  assert.match(html('news/index.html'), /client-7-48-108/);
  assert.match(html('news/client-7-48-109/index.html'), /Asder.*Sophia/s);
  assert.match(html('news/client-7-48-110/index.html'), /Asder.*Sophia/s);
  assert.match(html('news/client-7-48-111/index.html'), /HTTPS/);
  assert.match(html('news/client-7-48-112/index.html'), /Party and Drop list/);
  assert.match(html('news/client-7-48-113/index.html'), /Party layout/);
  assert.match(html('news/client-7-48-115/index.html'), /Character icon.*ícone de Personagem/s);
  assert.match(html('news/client-7-48-116/index.html'), /Drop list.*Lista de drops/s);
  assert.match(html('news/client-7-48-118/index.html'), /Direct3D 11.*salas de instância/s);
  assert.equal(existsSync(resolve(dist, 'news/client-7-48-018/index.html')), false, 'review draft must not be published');
  assert.equal(html('news/index.html').includes('client-7-48-018'), false);
  assert.match(html('roadmap/index.html'), /Planned/);
  assert.match(html('player/index.html'), /id="profile-panel" hidden/);
  assert.match(html('player/index.html'), /id="sessions-revoke-all"/);
  assert.match(html('player/index.html'), /not live game state/);
});

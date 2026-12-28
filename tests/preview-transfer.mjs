// Selalu jalankan salinan preview di direktori sementara, terpisah dari data pengguna.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createHash, randomBytes } from 'node:crypto';
import { once } from 'node:events';
import { copyFileSync, cpSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createInterface } from 'node:readline';

const work = mkdtempSync(join(tmpdir(), 'kidea-preview-test-'));
const entry = join(work, 'server.mjs');
const inspect = process.argv.includes('--ui');
let child;
try {
  copyFileSync(new URL('../kidea-preview-server.mjs', import.meta.url), entry);
  copyFileSync(new URL('../preview-appstore.mjs', import.meta.url), join(work, 'preview-appstore.mjs'));
  cpSync(new URL('../kidead/internal/apps/bundled/', import.meta.url), join(work, 'kidead/internal/apps/bundled'), { recursive: true });
  const catalogFile = join(work, 'kidead/internal/apps/bundled/catalog.json');
  const catalog = JSON.parse(readFileSync(catalogFile, 'utf8'));
  const otherArch = process.arch === 'arm64' ? 'amd64' : 'arm64';
  for (const installed of [false, true]) {
    catalog.apps.push({ ...catalog.apps[0], id: installed ? 'uji-terpasang' : 'uji-katalog', architectures: [otherArch], installed });
  }
  writeFileSync(catalogFile, JSON.stringify(catalog));
  if (inspect) {
    const dist = join(work, 'web/dist');
    cpSync(new URL('../web/dist/', import.meta.url), dist, { recursive: true });
    writeFileSync(join(dist, 'mobile.html'), '<!doctype html><title>KIDEA 390 × 844</title><style>body{margin:0;background:#444}iframe{display:block;margin:auto;border:0}</style><iframe src="/" title="KIDEA" width="390" height="844"></iframe>');
  }
  child = spawn(process.execPath, [entry], {
    cwd: work, env: { ...process.env, KIDEA_PREVIEW_PORT: '0', KIDEA_STORE_REPO_URL: '' }, stdio: ['ignore', 'pipe', 'inherit'],
  });
  const lines = createInterface({ input: child.stdout });
  let base;
  for await (const line of lines) {
    const port = line.match(/http:\/\/localhost:(\d+)/)?.[1];
    if (port) {
      base = 'http://127.0.0.1:' + port;
      break;
    }
  }
  assert.ok(base, 'Preview tidak aktif.');
  const { apps, hostArch, store } = await (await fetch(base + '/api/apps')).json();
  assert.ok(!apps.some((app) => app.id === 'uji-katalog'));
  assert.equal(apps.find((app) => app.id === 'uji-terpasang')?.archCompatible, false);
  assert.equal(store.appCount, apps.filter((app) => app.archCompatible).length);
  const install = await fetch(base + '/api/appstore/install', {
    method: 'POST', body: JSON.stringify({ id: 'uji-katalog' }),
  });
  assert.equal(install.status, 400);
  assert.ok((await install.json()).error.includes(hostArch));
  console.log('PASS preview: filter katalog, instalasi lama dan penolakan pemasangan');
  const overview = await (await fetch(base + '/api/storage/overview')).json();
  assert.ok(overview.nasVolume && overview.nasVolume.totalBytes > 0, 'nasVolume tidak tersedia');
  assert.ok(overview.nasVolume.uploadBytes <= overview.nasVolume.freeBytes, 'uploadBytes melebihi freeBytes');
  assert.ok(overview.nasVolume.reserveBytes <= 512 * 1024 * 1024, 'reserveBytes melebihi batas');
  const listing = await (await fetch(base + '/api/storage/files?path=%2FMedia')).json();
  assert.ok(listing.volume && listing.volume.deviceId === overview.nasVolume.deviceId && listing.volume.uploadBytes > 0, 'volume folder tujuan tidak valid');
  const path = '/Media/Foto keluarga #1 日本.bin';
  const url = base + '/api/storage/transfer?path=' + encodeURIComponent(path);
  const body = randomBytes(4 * 1024 ** 2 + 17);
  const hash = createHash('sha256').update(body).digest('hex');
  const put = data => fetch(url, { method: 'PUT', headers: { 'Content-Type': 'application/octet-stream' }, body: data });
  const uploaded = await put(body);
  assert.equal(uploaded.status, 201);
  assert.deepEqual(await uploaded.json(), { path, sizeBytes: body.length, sha256: hash });
  assert.equal((await put('ganti')).status, 409);
  const meta = await fetch(url, { method: 'HEAD' });
  assert.equal(meta.headers.get('content-length'), String(body.length));
  assert.match(meta.headers.get('content-disposition'), /^attachment/);
  const range = await fetch(url, { headers: { Range: 'bytes=5-21' } });
  assert.equal(range.status, 206);
  assert.deepEqual(Buffer.from(await range.arrayBuffer()), body.subarray(5, 22));
  for (const action of ['read', 'write']) {
    const editor = await fetch(base + '/api/storage/files', {
      method: 'POST', body: JSON.stringify({ action, path, content: 'potongan' }),
    });
    assert.equal(editor.status, 400);
  }
  const downloaded = await fetch(url);
  assert.equal(createHash('sha256').update(Buffer.from(await downloaded.arrayBuffer())).digest('hex'), hash);
  assert.equal((await fetch(base + '/api/storage/transfer?path=/../users.json')).status, 400);
  assert.equal(readdirSync(join(work, 'kidea-preview-data/nas-storage/Media')).length, 1);
  console.log('PASS preview: unggah, konflik, HEAD, Range, editor, SHA-256, jalur NAS');
  if (inspect) {
    console.log(base + '/mobile.html');
    console.log('Tekan Enter untuk menutup preview uji.');
    await once(process.stdin, 'data');
    process.stdin.pause();
  }
} finally {
  if (child && child.exitCode === null && child.signalCode === null) {
    const ended = once(child, 'exit');
    child.kill();
    await ended;
  }
  rmSync(work, { recursive: true, force: true });
}

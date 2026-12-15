// Paket uji Debian terpisah dari ISO dan paket yang sudah dirilis.
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, cpSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const iso = fileURLToPath(new URL('.', import.meta.url));
const web = join(iso, '../web');
const output = join(iso, 'dev');
const archive = 'KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz';
const work = mkdtempSync(join(tmpdir(), 'kidea-bundle-'));
const stage = join(work, 'kidea');
const check = join(work, 'check');
const sha256 = file => createHash('sha256').update(readFileSync(file)).digest('hex');

try {
  mkdirSync(stage);
  mkdirSync(check);
  execFileSync(process.execPath, ['node_modules/typescript/bin/tsc', '--noEmit'], { cwd: web, stdio: 'inherit' });
  execFileSync(process.execPath, ['node_modules/vite/bin/vite.js', 'build'], { cwd: web, stdio: 'inherit' });
  cpSync(join(web, 'dist'), join(stage, 'web'), { recursive: true });
  execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', join(stage, 'kidead'), '.'], {
    cwd: join(iso, '../kidead'), stdio: 'inherit',
    env: { ...process.env, GOOS: 'linux', GOARCH: 'amd64', CGO_ENABLED: '0' },
  });
  for (const name of ['install-debian.sh', 'kidead.service']) {
    writeFileSync(join(stage, name), readFileSync(join(iso, name), 'utf8').replaceAll('\r\n', '\n'));
  }
  execFileSync('tar', ['-czf', archive, 'kidea'], { cwd: work });
  execFileSync('tar', ['-xzf', archive, '-C', 'check'], { cwd: work });
  const files = readdirSync(stage, { recursive: true, withFileTypes: true }).filter(e => e.isFile());
  for (const file of files) {
    const original = join(file.parentPath, file.name);
    if (sha256(original) !== sha256(join(check, original.slice(work.length + 1)))) {
      throw new Error('Hasil ekstraksi berbeda untuk ' + file.name);
    }
  }
  mkdirSync(output, { recursive: true });
  copyFileSync(join(work, archive), join(output, archive));
  const digest = sha256(join(output, archive));
  writeFileSync(join(output, archive + '.sha256'), digest + '  ' + archive + '\n');
  console.log('Paket terverifikasi (' + files.length + ' berkas)', join(output, archive));
  console.log('SHA-256', digest);
} finally {
  rmSync(work, { recursive: true, force: true });
}

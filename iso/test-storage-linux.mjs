// Jalankan tes Go di kernel installer Debian, tanpa disk, NIC atau data pengguna.
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const iso = fileURLToPath(new URL('.', import.meta.url));
const useBundle = process.argv.includes('--bundle');
const installer = resolve(process.env.KIDEA_INSTALLER_DIR || join(iso, 'tools/install.amd'));
const bundled = join(iso, 'tools/qemu/qemu-system-x86_64.exe');
const qemu = process.env.QEMU || (existsSync(bundled) ? bundled : 'qemu-system-x86_64');
const work = mkdtempSync(join(tmpdir(), 'kidea-linux-'));

// Tambahkan arsip CPIO newc terpisah ke initrd. Initrd asli tidak berubah.
const chunks = [];
const pad = n => Buffer.alloc((4 - n % 4) % 4);
function entry(name, mode, body = Buffer.alloc(0)) {
  const filename = Buffer.from(name + '\0');
  const fields = [chunks.length + 1, mode, 0, 0, 1, 0, body.length, 0, 0, 0, 0, filename.length, 0];
  const header = '070701' + fields.map(n => n.toString(16).padStart(8, '0')).join('');
  chunks.push(Buffer.from(header), filename, pad(header.length + filename.length), body, pad(body.length));
}

try {
  for (const dir of ['web', 'web/dist', 'kidead']) entry(dir, 0o40755);
  if (useBundle) {
    const archive = join(iso, 'dev/KIDEA-0.3.0-storage-dev-debian-amd64.tar.gz');
    const digest = createHash('sha256').update(readFileSync(archive)).digest('hex');
    if (digest !== readFileSync(archive + '.sha256', 'utf8').split(' ')[0]) {
      throw new Error('Checksum paket uji berbeda.');
    }
    console.log('SHA-256 paket', digest);
    const extract = name => execFileSync('tar', ['-xOf', archive, 'kidea/' + name], { maxBuffer: 32 << 20 });
    entry('kidead/bundle-kidead', 0o100755, extract('kidead'));
    entry('web/dist/index.html', 0o100644, extract('web/index.html'));
  } else {
    entry('web/dist/index.html', 0o100644, readFileSync(join(iso, '../web/dist/index.html')));
  }
  for (const [name, pkg] of [['storage.test', './internal/storage'], ['system.test', './internal/system'], ['backup.test', './internal/backup'], ['server.test', '.']]) {
    const out = join(work, name);
    execFileSync('go', ['test', '-c', '-o', out, pkg], {
      cwd: join(iso, '../kidead'), stdio: 'inherit',
      env: { ...process.env, GOOS: 'linux', GOARCH: 'amd64', CGO_ENABLED: '0' },
    });
    entry('kidead/' + name, 0o100755, readFileSync(out));
  }
  entry('kidea-test', 0o100755, Buffer.from(`#!/bin/sh
export PATH=/bin:/sbin:/usr/bin:/usr/sbin KIDEA_TEST_QEMU=1
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mount -t devtmpfs devtmpfs /dev
mkdir -p /tmp
mount -t tmpfs -o size=96m tmpfs /tmp || poweroff -f
mkdir -p /mnt/kidea-usb/QEMU
mount -t tmpfs -o size=8m tmpfs /mnt/kidea-usb/QEMU || poweroff -f
ip link set lo up
cd /kidead
if [ -x ./bundle-kidead ]; then export KIDEA_TEST_BUNDLE=1; fi
if ./storage.test -test.v && ./system.test -test.v &&
   ./backup.test -test.v -test.run '^Test(ExternalDiskPolicy|DisconnectedUSB|MountedBackupQEMU|RecoveryOnFreshServer|RestoreStagingHiddenFromNAS|FullServerBackupAndManifestV2|RecoveryManifestV1BackwardCompatibility|ParseResticSnapshotsJSON)$' &&
   ./server.test -test.v -test.run '^Test(HTTPSOnboarding|CleanMachinePreSetupFullRecovery)$'; then
  echo KIDEA_LINUX_PASS
fi
poweroff -f
sleep 60
`));
  entry('TRAILER!!!', 0);
  const base = readFileSync(join(installer, 'initrd.gz'));
  const initrd = join(work, 'test.gz');
  writeFileSync(initrd, Buffer.concat([base, pad(base.length), gzipSync(Buffer.concat(chunks), { level: 1 })]));
  const result = spawnSync(qemu, [
    '-accel', 'tcg', '-m', '1024', '-nic', 'none', '-display', 'none', '-no-reboot',
    '-serial', 'stdio', '-monitor', 'none', '-kernel', join(installer, 'vmlinuz'),
    '-initrd', initrd, '-append', 'console=ttyS0 quiet rdinit=/kidea-test panic=1',
  ], { timeout: 300000, encoding: 'utf8', windowsHide: true });
  if (result.error) throw result.error;
  process.stdout.write(result.stdout);
  process.stderr.write(result.stderr);
  if (result.status !== 0 || !result.stdout.includes('KIDEA_LINUX_PASS') || result.stdout.includes('--- SKIP:') ||
      (useBundle && !result.stdout.includes('Menjalankan daemon dari paket Debian'))) {
    throw new Error('Pengujian Linux tidak lengkap.');
  }
} finally {
  rmSync(work, { recursive: true, force: true });
}

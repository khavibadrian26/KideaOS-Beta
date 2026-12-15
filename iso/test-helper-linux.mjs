// SPDX-License-Identifier: Apache-2.0
// Uji unit & binary kidea-helper di kernel Linux QEMU tanpa disk, NIC, atau perubahan ke host.
import { execFileSync, spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const iso = fileURLToPath(new URL('.', import.meta.url));
const root = join(iso, '..');
const installer = resolve(process.env.KIDEA_INSTALLER_DIR || join(iso, 'tools/install.amd'));
const bundled = join(iso, 'tools/qemu/qemu-system-x86_64.exe');
const qemu = process.env.QEMU || (existsSync(bundled) ? bundled : 'qemu-system-x86_64');
const work = mkdtempSync(join(tmpdir(), 'kidea-helper-vm-'));

const chunks = [];
const pad = n => Buffer.alloc((4 - n % 4) % 4);
function entry(name, mode, body = Buffer.alloc(0)) {
  const filename = Buffer.from(name + '\0');
  const fields = [chunks.length + 1, mode, 0, 0, 1, 0, body.length, 0, 0, 0, 0, filename.length, 0];
  const header = '070701' + fields.map(n => n.toString(16).padStart(8, '0')).join('');
  chunks.push(Buffer.from(header), filename, pad(header.length + filename.length), body, pad(body.length));
}

try {
  const version = readFileSync(join(root, 'VERSION'), 'utf8').trim();
  const commit = execFileSync('git', ['rev-parse', '--short=12', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim();
  const ldflags = `-s -w -X kidead/internal/buildinfo.Version=${version} -X kidead/internal/buildinfo.Commit=${commit}`;

  const helperBin = join(work, 'kidea-helper');
  const unitTestBin = join(work, 'helper.test');
  const e2eBin = join(work, 'helper-e2e.test');

  const linuxEnv = { ...process.env, GOOS: 'linux', GOARCH: 'amd64', CGO_ENABLED: '0' };
  execFileSync('go', ['build', '-trimpath', '-ldflags', ldflags, '-o', helperBin, './cmd/kidea-helper'], {
    cwd: join(root, 'kidead'),
    stdio: 'inherit',
    env: linuxEnv,
  });
  execFileSync('go', ['test', '-c', '-o', unitTestBin, './internal/helper'], {
    cwd: join(root, 'kidead'),
    stdio: 'inherit',
    env: linuxEnv,
  });
  execFileSync('go', ['test', '-c', '-ldflags', ldflags, '-o', e2eBin, './cmd/kidea-helper'], {
    cwd: join(root, 'kidead'),
    stdio: 'inherit',
    env: linuxEnv,
  });

  entry('kidead', 0o40755);
  entry('kidead/kidea-helper', 0o100755, readFileSync(helperBin));
  entry('kidead/helper.test', 0o100755, readFileSync(unitTestBin));
  entry('kidead/helper-e2e.test', 0o100755, readFileSync(e2eBin));

  entry('kidea-helper-test', 0o100755, Buffer.from(`#!/bin/sh
export PATH=/bin:/sbin:/usr/bin:/usr/sbin KIDEA_TEST_HELPER_QEMU=1 KIDEA_HELPER_BIN=/kidead/kidea-helper
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mount -t devtmpfs devtmpfs /dev
mkdir -p /tmp /run /etc
mount -t tmpfs -o size=64m tmpfs /tmp || poweroff -f
mount -t tmpfs -o size=16m tmpfs /run || poweroff -f
ip link set lo up

cat > /etc/passwd <<'EOF'
root:x:0:0:root:/root:/bin/sh
kidea-svc:x:999:999:KIDEA Service:/nonexistent:/bin/false
attacker:x:1001:999:Unprivileged Peer:/nonexistent:/bin/false
EOF

cat > /etc/group <<'EOF'
root:x:0:
kidea-svc:x:999:
EOF

cd /kidead
if ./helper.test -test.v && ./helper-e2e.test -test.v -test.run '^TestQEMUHelperBinaryPeerCred$'; then
  echo KIDEA_HELPER_LINUX_PASS
fi
poweroff -f
sleep 60
`));
  entry('TRAILER!!!', 0);

  const base = readFileSync(join(installer, 'initrd.gz'));
  const initrd = join(work, 'helper-test.gz');
  writeFileSync(initrd, Buffer.concat([base, pad(base.length), gzipSync(Buffer.concat(chunks), { level: 1 })]));

  const result = spawnSync(qemu, [
    '-accel', 'tcg', '-m', '1024', '-nic', 'none', '-display', 'none', '-no-reboot',
    '-serial', 'stdio', '-monitor', 'none', '-kernel', join(installer, 'vmlinuz'),
    '-initrd', initrd, '-append', 'console=ttyS0 quiet rdinit=/kidea-helper-test panic=1',
  ], { timeout: 300000, encoding: 'utf8', windowsHide: true });

  if (result.error) throw result.error;
  process.stdout.write(result.stdout);
  process.stderr.write(result.stderr);
  if (result.status !== 0 || !result.stdout.includes('KIDEA_HELPER_LINUX_PASS') || result.stdout.includes('--- SKIP:')) {
    throw new Error('Pengujian Linux kidea-helper di QEMU tidak lengkap atau gagal.');
  }
} finally {
  rmSync(work, { recursive: true, force: true });
}

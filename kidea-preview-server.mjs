/**
 * KIDEA Control Local Preview Runtime (Signed Node.js bridge for Windows hosts with Smart App Control)
 * Mirrors the exact REST & SSE API of `kidead` (Go Linux daemon) so you can preview & test KIDEA Control
 * immediately on Windows before deploying `iso/kidead-linux-amd64` into WSL2 or KIDEA OS ISO.
 */
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import crypto from 'node:crypto';
import zlib from 'node:zlib';
import { isUtf8 } from 'node:buffer';
import { pipeline } from 'node:stream/promises';
import { execSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import {
  OFFICIAL_STORE_ID,
  checkPortConflicts,
  createPreviewCatalogManager,
  createPreviewJobManager,
  enrichAppItem,
  getHostArch,
  normalizeHostVolumePath,
  parseComposeManifest,
  resolveAppDataDir,
  resolveSystemEnv,
  rewriteComposePortsAndVolumes,
  safeAppDataPath,
  validateCustomApp,
} from './preview-appstore.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const PORT = Number(process.env.KIDEA_PREVIEW_PORT || process.env.KIDEA_PORT || process.env.KOSMAS_PORT || 8089);
if (PORT === 8088) {
  throw new Error('Port 8088 khusus kidead di WSL2. Gunakan KIDEA_PREVIEW_PORT=8089.');
}
const DATA_DIR = path.join(__dirname, 'kidea-preview-data');
const NAS_ROOT = path.join(DATA_DIR, 'nas-storage');
const APPS_DIR = path.join(DATA_DIR, 'apps');
const WEB_DIST = path.join(__dirname, 'web', 'dist');

for (const folder of ['Media', 'Backups', 'Documents', 'Docker-Volumes', 'Client-Archives']) {
  fs.mkdirSync(path.join(NAS_ROOT, folder), { recursive: true });
}
fs.mkdirSync(APPS_DIR, { recursive: true });

const welcomeFile = path.join(NAS_ROOT, 'Documents', 'Welcome-to-KIDEA-Storage.txt');
if (!fs.existsSync(welcomeFile)) {
  fs.writeFileSync(
    welcomeFile,
    'Welcome to KIDEA Server Storage & NAS.\n\nThis directory maps directly to host storage.\nYou can organize directories, edit configuration files, and configure SMB/NFS shares.\n'
  );
}
const policyFile = path.join(NAS_ROOT, 'Backups', 'backup-policy.yaml');
if (!fs.existsSync(policyFile)) {
  fs.writeFileSync(policyFile, 'schedule: "0 2 * * *"\nretention_days: 30\ncompression: zstd\ntarget: /nas/Backups\n');
}

// --- Settings Persistence ---
const settingsPath = path.join(DATA_DIR, 'settings.json');
let serverSettings = {
  serverName: 'KIDEA Server',
  theme: 'dark',
  sidebarCollapsed: false,
  compactTables: false,
  showOperationalHints: true,
};
if (fs.existsSync(settingsPath)) {
  try {
    const loaded = JSON.parse(fs.readFileSync(settingsPath, 'utf8'));
    serverSettings = {
      serverName: !loaded.serverName || loaded.serverName === 'kOS Server' ? 'KIDEA Server' : loaded.serverName,
      theme: loaded.theme === 'light' ? 'light' : 'dark',
      sidebarCollapsed: Boolean(loaded.sidebarCollapsed),
      compactTables: Boolean(loaded.compactTables),
      showOperationalHints: loaded.showOperationalHints !== undefined ? Boolean(loaded.showOperationalHints) : true,
    };
  } catch {}
}
const saveSettings = () => fs.writeFileSync(settingsPath, JSON.stringify(serverSettings, null, 2));

// --- Auth & Users Persistence ---
const usersPath = path.join(DATA_DIR, 'users.json');
let authState = {
  authEnabled: false,
  users: [
    {
      id: 'usr-admin-1',
      username: 'khavi',
      displayName: 'Khavi',
      role: 'admin',
      createdAt: new Date().toISOString().slice(0, 10),
      salt: '',
      passwordHash: '',
    },
  ],
};
if (fs.existsSync(usersPath)) {
  try {
    const parsed = JSON.parse(fs.readFileSync(usersPath, 'utf8'));
    if (Array.isArray(parsed?.users) && parsed.users.length > 0) authState = parsed;
  } catch {}
} else {
  fs.writeFileSync(usersPath, JSON.stringify(authState, null, 2));
}
const saveUsers = () => fs.writeFileSync(usersPath, JSON.stringify(authState, null, 2));
const sessions = new Map();

function hashPassword(salt, password) {
  return crypto.createHash('sha256').update(`${salt}:${password}`).digest('hex');
}

function isStrongPassword(password) {
  return (
    typeof password === 'string' &&
    password.length >= 8 &&
    /[A-Za-z]/.test(password) &&
    /[0-9]/.test(password)
  );
}

const PASSWORD_POLICY_MSG =
  'Kata sandi minimal 8 karakter dan harus berisi kombinasi huruf dan angka.';

function toPublicUser(u) {
  return {
    id: u.id,
    username: u.username,
    displayName: u.displayName,
    role: u.role,
    createdAt: u.createdAt,
    hasPassword: Boolean(u.passwordHash),
  };
}

function parseCookies(req) {
  const out = {};
  const raw = req.headers.cookie || '';
  for (const part of raw.split(';')) {
    const idx = part.indexOf('=');
    if (idx > 0) {
      out[part.slice(0, idx).trim()] = decodeURIComponent(part.slice(idx + 1).trim());
    }
  }
  return out;
}

function readSessionToken(req) {
  const cookies = parseCookies(req);
  return cookies.kidea_preview_session || '';
}

function getCurrentUser(req) {
  if (!authState.authEnabled) {
    return authState.users[0] ? toPublicUser(authState.users[0]) : null;
  }
  const token = readSessionToken(req);
  if (!token) return null;
  const sess = sessions.get(token);
  if (!sess || Date.now() > sess.expiresAt) return null;
  const u = authState.users.find((x) => x.username === sess.username);
  return u ? toPublicUser(u) : null;
}

function isAuthorized(req) {
  if (!authState.authEnabled) return true;
  return Boolean(getCurrentUser(req));
}

// --- Live Telemetry Sampler ---
let prevCpu = os.cpus();
let cpuPercent = 0;
const history = [];
const logs = [];
const sseClients = new Set();

const dockerAvailable = (() => {
  try {
    execSync('docker --version', { stdio: 'ignore' });
    return true;
  } catch {
    return false;
  }
})();

function addLog(level, source, message) {
  logs.push({
    id: `log-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
    timestamp: new Date().toTimeString().slice(0, 8),
    level,
    source,
    message,
  });
  if (logs.length > 120) logs.shift();
}

addLog('INFO', 'kidead', `KIDEA Server 0.3.0 initialized on ${os.hostname()} (${os.platform()}/${os.arch()})`);
addLog('INFO', 'storage-nas', `Storage & NAS mounted at ${NAS_ROOT}`);
addLog('INFO', 'kidea-ai', 'KIDEA Diagnostics Engine ready (Built-in + Gemini + OpenAI + Ollama)');
if (!dockerAvailable) {
  addLog('WARN', 'docker-engine', 'Docker not installed on host — Preview Runtime active');
}

function readDisks() {
  try {
    const stat = fs.statfsSync(NAS_ROOT);
    const total = Number(stat.blocks) * Number(stat.bsize);
    const free = Number(stat.bavail) * Number(stat.bsize);
    const used = Math.max(0, total - free);
    const pct = total > 0 ? Math.round((used / total) * 1000) / 10 : 0;
    return [
      {
        device: os.platform() === 'win32' ? 'Local Disk (C:)' : '/dev/sda1',
        mountPoint: os.platform() === 'win32' ? 'C:\\' : '/',
        filesystem: os.platform() === 'win32' ? 'NTFS' : 'ext4',
        totalBytes: total,
        usedBytes: used,
        freeBytes: free,
        usedPercent: pct,
        health: pct > 90 ? 'Warning (Low Space)' : 'Healthy',
      },
    ];
  } catch {
    return [];
  }
}

function readNetInterfaces() {
  const raw = os.networkInterfaces();
  const list = [];
  for (const [name, addrs] of Object.entries(raw)) {
    if (!addrs) continue;
    const v4 = addrs.find((a) => a.family === 'IPv4' && !a.internal);
    if (!v4) continue;
    list.push({
      name,
      ipv4: v4.address,
      mac: v4.mac || '',
      status: 'up',
      rxBytes: 0,
      txBytes: 0,
    });
  }
  return list;
}

function sampleCPU() {
  const cur = os.cpus();
  let idleDiff = 0;
  let totalDiff = 0;
  for (let i = 0; i < cur.length; i++) {
    const p = prevCpu[i]?.times || { user: 0, nice: 0, sys: 0, idle: 0, irq: 0 };
    const c = cur[i].times;
    const idle = c.idle - p.idle;
    const total = (c.user - p.user) + (c.nice - p.nice) + (c.sys - p.sys) + (c.irq - p.irq) + idle;
    idleDiff += idle;
    totalDiff += total;
  }
  prevCpu = cur;
  if (totalDiff > 0) {
    cpuPercent = Math.round(((totalDiff - idleDiff) / totalDiff) * 1000) / 10;
  }
}

function getMetrics() {
  const totalMem = os.totalmem();
  const freeMem = os.freemem();
  const usedMem = Math.max(0, totalMem - freeMem);
  const memPercent = Math.round((usedMem / totalMem) * 1000) / 10;
  const disks = readDisks();

  let score = 100;
  if (cpuPercent > 85) score -= 22;
  else if (cpuPercent > 65) score -= 10;
  if (memPercent > 90) score -= 25;
  else if (memPercent > 80) score -= 12;
  else if (memPercent > 70) score -= 5;
  for (const d of disks) {
    if (d.usedPercent > 90) score -= 20;
    else if (d.usedPercent > 80) score -= 8;
  }
  score = Math.max(15, score);
  const healthStatus = score < 60 ? 'Critical' : score < 82 ? 'Attention Needed' : 'Optimal';

  return {
    hostname: os.hostname(),
    os: os.platform(),
    arch: os.arch(),
    kernelVersion: 'Windows Host Preview (Target: Debian 12 Linux 6.6 LTS)',
    cpuModel: os.cpus()[0]?.model?.trim() || 'Server CPU',
    cpuCores: os.cpus().length,
    cpuPercent,
    memTotalBytes: totalMem,
    memUsedBytes: usedMem,
    memFreeBytes: freeMem,
    memPercent,
    uptimeSeconds: Math.floor(os.uptime()),
    disks,
    netRxKBps: 0,
    netTxKBps: 0,
    netSupported: false,
    netInterfaces: readNetInterfaces(),
    dockerAvailable,
    healthScore: score,
    healthStatus,
    version: '0.3.0',
    product: 'KIDEA Server',
    timestamp: new Date().toISOString(),
    history: [...history],
  };
}

function tickSample() {
  sampleCPU();
  const m = getMetrics();
  history.push({
    time: new Date().toTimeString().slice(0, 8),
    cpuPercent: m.cpuPercent,
    memPercent: m.memPercent,
    netRxKBps: m.netRxKBps,
    netTxKBps: m.netTxKBps,
  });
  if (history.length > 25) history.shift();

  const payload = JSON.stringify({ metrics: m, logs });
  for (const client of sseClients) {
    try {
      client.write(`event: telemetry\ndata: ${payload}\n\n`);
    } catch {
      sseClients.delete(client);
    }
  }
}
tickSample();
setInterval(tickSample, 2000);

// --- Storage Shares & Pools ---
const sharesPath = path.join(DATA_DIR, 'shares.json');
let shares = [
  {
    id: 'share-media',
    name: 'Media',
    path: '/Media',
    protocol: 'SMB + NFS',
    access: 'Read/Write',
    enabled: true,
    mountWin: '\\\\kidea.local\\Media',
    mountMac: 'smb://kidea.local/Media',
    mountLinux: 'sudo mount -t nfs kidea.local:/nas/Media /mnt/media',
    description: 'Media library & streaming assets',
  },
  {
    id: 'share-backups',
    name: 'Backups',
    path: '/Backups',
    protocol: 'SMB',
    access: 'Read/Write',
    enabled: true,
    mountWin: '\\\\kidea.local\\Backups',
    mountMac: 'smb://kidea.local/Backups',
    mountLinux: 'sudo mount -t cifs //kidea.local/Backups /mnt/backups',
    description: 'Automated snapshots & archive storage',
  },
  {
    id: 'share-clients',
    name: 'Client-Archives',
    path: '/Client-Archives',
    protocol: 'NFS',
    access: 'Read-Only',
    enabled: true,
    mountWin: '\\\\kidea.local\\Client-Archives',
    mountMac: 'smb://kidea.local/Client-Archives',
    mountLinux: 'sudo mount -t nfs kidea.local:/nas/Client-Archives /mnt/clients',
    description: 'Project archives & team documentation',
  },
];
if (fs.existsSync(sharesPath)) {
  try {
    const saved = JSON.parse(fs.readFileSync(sharesPath, 'utf8'));
    if (Array.isArray(saved)) shares = saved;
  } catch {}
}
const saveShares = () => fs.writeFileSync(sharesPath, JSON.stringify(shares, null, 2));

const setupStatePath = path.join(DATA_DIR, 'setup-state.json');
let persistedSetupState = null;
if (fs.existsSync(setupStatePath)) {
  try {
    const parsedSetup = JSON.parse(fs.readFileSync(setupStatePath, 'utf8'));
    if (parsedSetup && typeof parsedSetup === 'object' && !Array.isArray(parsedSetup)) {
      persistedSetupState = parsedSetup;
    }
  } catch {}
}
const savePersistedSetupState = (next) => fs.writeFileSync(setupStatePath, JSON.stringify(next, null, 2));

const pools = [
  {
    id: 'pool-primary',
    name: 'kidea-primary-pool',
    raidLevel: 'Single Volume',
    filesystem: os.platform() === 'win32' ? 'NTFS (Host Preview)' : 'ext4 / Btrfs',
    status: 'Online',
    diskCount: 1,
    mountPath: NAS_ROOT,
  },
];

const MAX_UPLOAD = 8 * 1024 ** 3;
const MAX_TEXT = 128 * 1024;
const STAGING = '.kidea-upload-';
const PROBE_INTERVAL = 4 * 1024 * 1024;
const reservedUploadBytes = new Map();
const textError = 'Editor hanya mendukung teks UTF-8 hingga 128 KiB. Gunakan tombol Unduh untuk mengambil berkas asli.';
const nasError = (status, message) => Object.assign(new Error(message), { status });

function volumeFor(rel = '/') {
  try {
    const { full } = safeNasPath(rel);
    const stPath = fs.lstatSync(full, { throwIfNoEntry: false });
    const targetDir = stPath && stPath.isDirectory() ? full : path.dirname(full);
    const st = fs.statfsSync(targetDir);
    if (!st || st.bsize <= 0 || st.blocks <= 0) return null;
    const totalBytes = st.blocks * st.bsize;
    const freeBytes = st.bavail * st.bsize;
    const reserveBytes = Math.min(Math.floor(totalBytes / 20), 512 * 1024 * 1024);
    const mountPoint = path.parse(path.resolve(targetDir)).root || '/';
    const deviceId = mountPoint.toUpperCase();
    const held = reservedUploadBytes.get(deviceId) || 0;
    const remaining = freeBytes > reserveBytes ? freeBytes - reserveBytes : 0;
    const uploadBytes = held < remaining ? remaining - held : 0;
    return {
      deviceId,
      mountPoint,
      device: '',
      filesystem: process.platform === 'win32' ? 'NTFS' : '',
      totalBytes,
      freeBytes,
      reserveBytes,
      uploadBytes,
      readOnly: false,
    };
  } catch {
    return null;
  }
}

function adjustReservation(deviceId, delta) {
  const next = (reservedUploadBytes.get(deviceId) || 0) + delta;
  if (next <= 0) reservedUploadBytes.delete(deviceId);
  else reservedUploadBytes.set(deviceId, next);
}

function safeNasPath(rel = '/') {
  const invalid = () => nasError(400, 'Jalur NAS tidak valid.');
  if (typeof rel !== 'string' || /[\\:\p{Cc}]/u.test(rel)) throw invalid();
  const parts = rel.split('/').filter(Boolean);
  let full = NAS_ROOT;
  for (const part of parts) {
    if (part === '.' || part === '..' || part.toLowerCase().startsWith(STAGING)) throw invalid();
    if (process.platform === 'win32' && (/[. ]$/.test(part) || /^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)/i.test(part))) throw invalid();
    full = path.join(full, part);
    const info = fs.lstatSync(full, { throwIfNoEntry: false });
    if (info && !info.isDirectory() && !info.isFile()) throw invalid();
  }
  return { full, norm: '/' + parts.join('/') };
}

function readNasText(full) {
  const fd = fs.openSync(full, 'r');
  try {
    const stat = fs.fstatSync(fd);
    if (!stat.isFile() || stat.size > MAX_TEXT) throw nasError(400, textError);
    const data = Buffer.alloc(stat.size);
    if (fs.readSync(fd, data) !== stat.size || !isUtf8(data) || data.includes(0)) throw nasError(400, textError);
    return data.toString('utf8');
  } finally {
    fs.closeSync(fd);
  }
}

async function transferNas(req, res, rel) {
  const { full, norm } = safeNasPath(rel);
  if (norm === '/' || rel.endsWith('/')) throw nasError(400, 'Pilih nama berkas.');
  res.setHeader('Cache-Control', 'private, no-store');
  res.setHeader('X-Content-Type-Options', 'nosniff');
  if (req.method === 'PUT') {
    if (req.headers['content-type']?.split(';')[0] !== 'application/octet-stream') {
      throw nasError(415, 'Gunakan application/octet-stream untuk mengunggah berkas.');
    }
    const tooLarge = () => nasError(413, 'Ukuran berkas melebihi batas 8 GiB.');
    const conflict = () => nasError(409, 'Nama sudah digunakan. Ubah nama berkas lalu unggah kembali.');
    const noSpace = () => nasError(507, 'Ruang untuk unggahan tidak cukup setelah menyisakan ruang pengaman.');
    const rawLen = req.headers['content-length'];
    const declaredLen = rawLen !== undefined ? Number(rawLen) : -1;
    if (declaredLen > MAX_UPLOAD) throw tooLarge();
    if (fs.existsSync(full)) throw conflict();
    const parentRel = path.posix.dirname(norm) || '/';
    const vol = volumeFor(parentRel);
    if (!vol) throw nasError(503, 'Kapasitas folder tujuan tidak dapat diperiksa. Muat ulang folder dan coba lagi.');
    if (vol.readOnly) throw nasError(403, 'Volume tujuan hanya bisa dibaca.');
    if (declaredLen >= 0 && (declaredLen > vol.uploadBytes || vol.freeBytes <= vol.reserveBytes)) throw noSpace();

    let pending = declaredLen > 0 ? declaredLen : 0;
    let sinceProbe = 0;
    if (pending > 0) adjustReservation(vol.deviceId, pending);

    const checkBudget = (need) => {
      const heldBefore = reservedUploadBytes.get(vol.deviceId) || 0;
      const cur = volumeFor(parentRel);
      if (!cur || cur.deviceId !== vol.deviceId) {
        throw nasError(503, 'Kapasitas folder tujuan tidak dapat diperiksa. Muat ulang folder dan coba lagi.');
      }
      if (cur.readOnly) throw nasError(403, 'Volume tujuan hanya bisa dibaca.');
      if (cur.freeBytes < cur.reserveBytes || cur.freeBytes - cur.reserveBytes < heldBefore) throw noSpace();
      if (need > pending) {
        if (declaredLen >= 0) throw nasError(400, 'Jalur berkas tidak valid atau transfer terputus.');
        const extra = need - pending;
        if (extra > cur.uploadBytes) throw noSpace();
        const add = Math.min(cur.uploadBytes, Math.max(extra, PROBE_INTERVAL));
        adjustReservation(vol.deviceId, add);
        pending += add;
      }
      sinceProbe = 0;
    };

    const tmp = path.join(path.dirname(full), STAGING + crypto.randomUUID());
    let file = null;
    const hash = crypto.createHash('sha256');
    let sizeBytes = 0;
    async function* chunks() {
      for await (const chunk of req.iterator({ destroyOnReturn: false })) {
        if (chunk.length > pending || sinceProbe >= PROBE_INTERVAL) checkBudget(chunk.length);
        sizeBytes += chunk.length;
        if (sizeBytes > MAX_UPLOAD) throw tooLarge();
        pending -= chunk.length;
        adjustReservation(vol.deviceId, -chunk.length);
        sinceProbe += chunk.length;
        hash.update(chunk);
        yield chunk;
      }
    }
    try {
      file = await fs.promises.open(tmp, 'wx', 0o600);
      try {
        await file.writeFile(chunks());
        await file.sync();
      } finally {
        await file.close();
      }
      checkBudget(0);
      if (!req.complete || res.destroyed) return;
      await fs.promises.link(tmp, full);
    } catch (err) {
      if (err.code === 'EEXIST') throw conflict();
      if (err.code === 'ENOSPC') throw noSpace();
      throw err;
    } finally {
      if (pending > 0) adjustReservation(vol.deviceId, -pending);
      await fs.promises.unlink(tmp).catch(err => {
        if (err.code !== 'ENOENT') addLog('WARN', 'storage-nas', 'Gagal membersihkan unggahan sementara.');
      });
    }
    addLog('INFO', 'storage-nas', 'Unggahan selesai ' + norm);
    return sendJSON(req, res, 201, { path: norm, sizeBytes, sha256: hash.digest('hex') });
  }
  if (!['GET', 'HEAD'].includes(req.method)) throw nasError(405, 'Metode transfer tidak didukung.');
  const stat = await fs.promises.stat(full);
  if (!stat.isFile()) throw nasError(400, 'Pilih berkas untuk diunduh.');
  const name = encodeURIComponent(path.basename(full)).replace(/['()*]/g, c => '%' + c.charCodeAt(0).toString(16));
  const headers = {
    ...corsHeaders(req),
    'Content-Type': 'application/octet-stream',
    'Content-Disposition': "attachment; filename*=UTF-8''" + name,
    'Accept-Ranges': 'bytes',
  };
  let start = 0;
  let end = stat.size - 1;
  const range = req.headers.range;
  if (range) {
    const match = /^bytes=(\d*)-(\d*)$/.exec(range);
    if (match?.[1]) {
      start = Number(match[1]);
      if (match[2]) end = Math.min(end, Number(match[2]));
    } else if (match?.[2]) {
      start = Math.max(0, stat.size - Number(match[2]));
    } else {
      start = stat.size;
    }
    if (start > end) {
      res.writeHead(416, { 'Content-Range': 'bytes */' + stat.size });
      return res.end();
    }
    headers['Content-Range'] = 'bytes ' + start + '-' + end + '/' + stat.size;
  }
  res.writeHead(range ? 206 : 200, { ...headers, 'Content-Length': end - start + 1 });
  if (req.method === 'HEAD' || !stat.size) return res.end();
  await pipeline(fs.createReadStream(full, { start, end }), res);
}

const HOST_ARCH = getHostArch();
function unsupportedArchitecture(id) {
  return { error: `Arsitektur ${HOST_ARCH} tidak didukung oleh ${id}.` };
}

const APP_DATA_DIR = resolveAppDataDir(DATA_DIR);
fs.mkdirSync(APP_DATA_DIR, { recursive: true });

// --- Applications & Containers ---
const appStatePath = path.join(APPS_DIR, 'apps_state.json');
const defaultPreviewApps = [
  {
    id: 'nextcloud', name: 'Nextcloud Hub', category: 'Storage & Collaboration',
    tagline: 'Self-hosted cloud storage, calendar, and team collaboration',
    description: 'Simpan dokumen, foto, kalender, dan kolaborasi tim secara mandiri dengan enkripsi penuh.',
    beginnerTip: 'Gunakan volume /nas/Docker-Volumes untuk persistensi data Nextcloud.',
    icon: 'cloud', accent: '#0082C9', image: 'nextcloud:35.0.4-apache', port: 8081, ramEstimateMB: 320,
    installed: true, status: 'running', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', featured: true, developer: 'Nextcloud GmbH',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  nextcloud:\n    image: nextcloud:35.0.4-apache\n    ports:\n      - "8081:80"\n    volumes:\n      - /DATA/AppData/nextcloud/html:/var/www/html\n    restart: unless-stopped\n',
    recentLogs: ['[INFO] Apache2 listening on port 80', '[INFO] Storage pool /var/www/html ready'],
  },
  {
    id: 'jellyfin', name: 'Jellyfin Media', category: 'Media & Streaming',
    tagline: 'Open-source media server for video and audio streaming',
    description: 'Streaming film, serial, dan musik dari storage NAS ke perangkat jaringan tanpa langganan.',
    beginnerTip: 'Mount direktori /nas/Media secara read-only untuk keamanan pustaka media.',
    icon: 'film', accent: '#3B82F6', image: 'jellyfin/jellyfin:12.4', port: 8096, ramEstimateMB: 280,
    installed: true, status: 'running', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', featured: true, developer: 'Jellyfin Project',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  jellyfin:\n    image: jellyfin/jellyfin:12.4\n    ports:\n      - "8096:8096"\n    volumes:\n      - /DATA/AppData/jellyfin/config:/config\n      - /nas/Media:/media:ro\n    restart: unless-stopped\n',
    recentLogs: ['[INFO] Jellyfin Server 10.9 initialized', '[INFO] Media scan complete: /media'],
  },
  {
    id: 'nginx-proxy', name: 'Nginx Proxy Manager', category: 'Networking',
    tagline: 'Reverse proxy & automated Let\'s Encrypt TLS termination',
    description: 'Arahkan domain ke layanan internal server dan kelola sertifikat SSL Let\'s Encrypt.',
    beginnerTip: 'Memetakan port 80 dan 443 untuk reverse proxy ke seluruh container internal.',
    icon: 'globe', accent: '#10B981', image: 'jc21/nginx-proxy-manager:2.17.1', port: 81, ramEstimateMB: 110,
    installed: true, status: 'running', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', developer: 'Jamie Curnow',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  npm:\n    image: jc21/nginx-proxy-manager:2.17.1\n    ports:\n      - "81:81"\n      - "80:80"\n      - "443:443"\n    volumes:\n      - /DATA/AppData/nginx-proxy/data:/data\n      - /DATA/AppData/nginx-proxy/letsencrypt:/etc/letsencrypt\n    restart: unless-stopped\n',
    recentLogs: ['[INFO] OpenResty proxy listening on :80 and :443'],
  },
  {
    id: 'postgres', name: 'PostgreSQL 19', category: 'Databases',
    tagline: 'Production-grade relational SQL database engine',
    description: 'Database relasional standar industri untuk aplikasi backend, ERP, dan layanan internal.',
    beginnerTip: 'Kata sandi awal ada di apps/postgres/.env pada direktori data server. Migrasikan database versi lama sebelum memasang versi 19.',
    icon: 'database', accent: '#336791', image: 'postgres:19.0-alpine', port: 5432, ramEstimateMB: 160,
    installed: true, status: 'stopped', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', developer: 'PostgreSQL Global',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  postgres:\n    image: postgres:19.0-alpine\n    environment:\n      POSTGRES_PASSWORD: ${KIDEA_POSTGRES_PASSWORD:?missing Kidea password}\n    ports:\n      - "5432:5432"\n    volumes:\n      - /DATA/AppData/postgres/data:/var/lib/postgresql\n    restart: unless-stopped\n',
    recentLogs: ['[INFO] Container stopped'],
  },
  {
    id: 'uptime-kuma', name: 'Uptime Kuma', category: 'Observability',
    tagline: 'Self-hosted endpoint, TCP, and HTTP availability monitor',
    description: 'Pantau ketersediaan HTTP, TCP, DNS, dan sertifikat TLS layanan internal maupun publik.',
    beginnerTip: 'Integrasikan notifikasi webhook untuk alert waktu henti secara real-time.',
    icon: 'activity', accent: '#22C55E', image: 'louislam/uptime-kuma:2.5.13', port: 3001, ramEstimateMB: 95,
    installed: true, status: 'running', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', featured: true, developer: 'Louis Lam',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  uptime-kuma:\n    image: louislam/uptime-kuma:2.5.13\n    ports:\n      - "3001:3001"\n    volumes:\n      - /DATA/AppData/uptime-kuma/data:/app/data\n    restart: unless-stopped\n',
    recentLogs: ['[INFO] Listening on port 3001'],
  },
  {
    id: 'ollama', name: 'Ollama Local LLM', category: 'AI & Automation',
    tagline: 'Local LLM inference runtime integrated with KIDEA Diagnostics',
    description: 'Jalankan model AI lokal (Llama 3, Gemma, Qwen) secara privat tanpa mengirim data keluar.',
    beginnerTip: 'Membutuhkan alokasi RAM minimal 2–4 GB untuk model ukuran kecil.',
    icon: 'brain', accent: '#F59E0B', image: 'ollama/ollama:0.40.22', port: 11434, ramEstimateMB: 1800,
    installed: false, status: 'available', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', developer: 'Ollama',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  ollama:\n    image: ollama/ollama:0.40.22\n    ports:\n      - "11434:11434"\n    volumes:\n      - /DATA/AppData/ollama:/root/.ollama\n    restart: unless-stopped\n',
    recentLogs: [],
  },
  {
    id: 'vaultwarden', name: 'Vaultwarden', category: 'Security',
    tagline: 'Lightweight Bitwarden-compatible credential vault',
    description: 'Pengelola kredensial dan secret tim berkinerja tinggi dengan jejak memori minimal.',
    beginnerTip: 'Sangat disarankan berjalan di balik Nginx Proxy Manager dengan HTTPS aktif.',
    icon: 'shield', accent: '#175DDC', image: 'vaultwarden/server:1.37.5', port: 8222, ramEstimateMB: 35,
    installed: false, status: 'available', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', developer: 'Daniel Garcia',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  vaultwarden:\n    image: vaultwarden/server:1.37.5\n    ports:\n      - "8222:80"\n    volumes:\n      - /DATA/AppData/vaultwarden/data:/data\n    restart: unless-stopped\n',
    recentLogs: [],
  },
  {
    id: 'n8n', name: 'n8n Automation', category: 'AI & Automation',
    tagline: 'Visual workflow automation, webhooks, and API orchestration',
    description: 'Otomatisasi alur kerja infrastruktur, webhook alert, dan integrasi layanan eksternal.',
    beginnerTip: 'Cocok untuk menghubungkan alert sistem ke Telegram, Slack, atau email.',
    icon: 'workflow', accent: '#FF6D5A', image: 'n8nio/n8n:3.5.8', port: 5678, ramEstimateMB: 240,
    installed: false, status: 'available', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', developer: 'n8n.io',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  n8n:\n    image: n8nio/n8n:3.5.8\n    ports:\n      - "5678:5678"\n    volumes:\n      - /DATA/AppData/n8n:/home/node/.n8n\n    restart: unless-stopped\n',
    recentLogs: [],
  },
  {
    id: 'gitea', name: 'Gitea Git Server', category: 'Developer',
    tagline: 'Lightweight private Git hosting & CI/CD runner',
    description: 'Hosting repositori Git, code review, dan Actions CI/CD di infrastruktur internal.',
    beginnerTip: 'Gunakan port 3000 untuk web UI dan konfigurasikan SSH key untuk tim.',
    icon: 'git', accent: '#609926', image: 'gitea/gitea:28.4.0', port: 3000, ramEstimateMB: 140,
    installed: false, status: 'available', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', developer: 'Gitea',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  gitea:\n    image: gitea/gitea:28.4.0\n    ports:\n      - "3000:3000"\n    volumes:\n      - /DATA/AppData/gitea:/data\n    restart: unless-stopped\n',
    recentLogs: [],
  },
  {
    id: 'wg-easy', name: 'WireGuard VPN', category: 'Networking',
    tagline: 'Encrypted WireGuard mesh & remote management VPN',
    description: 'Akses jaringan server dan NAS secara terenkripsi dari luar kantor.',
    beginnerTip: 'Profil IPv4 untuk WSL2. Gunakan HTTPS untuk akses panel jarak jauh dan UDP 51820 untuk koneksi VPN.',
    icon: 'lock', accent: '#EF4444', image: 'ghcr.io/wg-easy/wg-easy:15.5.0', port: 51821, ramEstimateMB: 45,
    installed: false, status: 'available', updatedAt: '09:00:00',
    storeId: OFFICIAL_STORE_ID, trustTier: 'official', developer: 'wg-easy',
    architectures: ['amd64', 'arm64'],
    composeYaml: 'services:\n  wg-easy:\n    image: ghcr.io/wg-easy/wg-easy:15.5.0\n    ports:\n      - "51821:51821/tcp"\n      - "51820:51820/udp"\n    environment:\n      DISABLE_IPV6: "true"\n    cap_add:\n      - NET_ADMIN\n    sysctls:\n      net.ipv4.ip_forward: "1"\n      net.ipv4.conf.all.src_valid_mark: "1"\n    volumes:\n      - /DATA/AppData/wg-easy:/etc/wireguard\n    restart: unless-stopped\n',
    recentLogs: [],
  },
];

const catalogDir = path.join(__dirname, 'kidead', 'internal', 'apps', 'bundled');
let previewBackupJobs = [];
let previewRemoteCfg = {
  publicUrl: '',
  preferredMethod: 'auto',
  proxyEnabled: true,
};
let previewNotifyCfg = {
  enabled: false,
  cooldownMinutes: 30,
  rules: { diskThresholdPct: 85, cpuTempThresholdC: 80, alertDiskFull: true, alertCPUTemp: true, alertSMARTFail: true, alertBackupFail: true },
  telegram: { enabled: false, chatId: '', hasBotToken: false },
  ntfy: { enabled: false, serverUrl: 'https://ntfy.sh', topic: '', hasToken: false },
  webhook: { enabled: false, url: '', hasBearerToken: false },
  smtp: { enabled: false, host: '', port: 587, username: '', from: '', to: '', hasPassword: false },
  history: [],
};
const bundled = JSON.parse(fs.readFileSync(path.join(catalogDir, 'catalog.json'), 'utf8'));
for (const item of defaultPreviewApps) {
  item.iconUrl = bundled.icons[item.id];
  if (item.id === 'postgres') item.scheme = 'tcp';
}
defaultPreviewApps.push(...bundled.apps);
const previewCatalog = createPreviewCatalogManager({
  dataDir: DATA_DIR,
  appDataDir: APP_DATA_DIR,
  hostArch: HOST_ARCH,
  bundledApps: defaultPreviewApps,
  addLog,
});
const previewJobs = createPreviewJobManager();

const savedStateById = new Map();
if (fs.existsSync(appStatePath)) {
  try {
    const saved = JSON.parse(fs.readFileSync(appStatePath, 'utf8'));
    if (Array.isArray(saved)) {
      for (const item of saved) {
        if (item?.id) savedStateById.set(item.id, item);
      }
    }
  } catch {}
}

let appsList = [];
function rebuildAppsList() {
  const catApps = previewCatalog.getCatalogApps();
  const seen = new Set();
  const merged = [];
  for (const cat of catApps) {
    seen.add(cat.id);
    const st = savedStateById.get(cat.id);
    if (st?.custom) {
      merged.push(enrichAppItem(st, HOST_ARCH, APP_DATA_DIR));
    } else if (st && (st.installed || st.composeModified)) {
      merged.push(
        enrichAppItem(
          {
            ...cat,
            installed: Boolean(st.installed),
            status: st.status || cat.status,
            port: st.port || cat.port,
            image: st.image || cat.image,
            composeYaml: st.composeYaml || cat.composeYaml,
            composeModified: Boolean(st.composeModified),
            recentLogs: Array.isArray(st.recentLogs) ? st.recentLogs : cat.recentLogs,
            updatedAt: st.updatedAt || cat.updatedAt,
          },
          HOST_ARCH,
          APP_DATA_DIR
        )
      );
    } else if (st && st.installed === false && !st.composeModified) {
      merged.push(cat);
    } else if (st) {
      merged.push(enrichAppItem({ ...cat, ...st }, HOST_ARCH, APP_DATA_DIR));
    } else {
      merged.push(cat);
    }
  }
  for (const [id, st] of savedStateById.entries()) {
    if (seen.has(id)) continue;
    if (st.installed || st.custom || st.composeModified) {
      merged.push(enrichAppItem(st, HOST_ARCH, APP_DATA_DIR));
    }
  }
  appsList = merged;
}
rebuildAppsList();

const saveApps = () => {
  for (const item of appsList) {
    if (item.installed || item.custom || item.composeModified || (item.recentLogs && item.recentLogs.length > 0)) {
      savedStateById.set(item.id, item);
    } else {
      savedStateById.delete(item.id);
    }
  }
  fs.writeFileSync(appStatePath, JSON.stringify(appsList, null, 2));
};

// --- Multi-Server Fleet Persistence (no fake sample nodes) ---
const fleetPath = path.join(DATA_DIR, 'fleet.json');
let fleetState = {
  token: 'kidea_hub_' + crypto.randomBytes(20).toString('hex'),
  heartbeatIntervalSec: 15,
  offlineAfterSec: 45,
  remotes: [],
  events: [],
};
if (fs.existsSync(fleetPath)) {
  try {
    const saved = JSON.parse(fs.readFileSync(fleetPath, 'utf8'));
    if (saved?.token) fleetState = { heartbeatIntervalSec: 15, offlineAfterSec: 45, events: [], ...saved };
    if (!Array.isArray(fleetState.remotes)) fleetState.remotes = [];
    if (!Array.isArray(fleetState.events)) fleetState.events = [];
  } catch {}
} else {
  fs.writeFileSync(fleetPath, JSON.stringify(fleetState, null, 2));
}
const saveFleet = () => fs.writeFileSync(fleetPath, JSON.stringify(fleetState, null, 2));
const hashFleetToken = (raw) => crypto.createHash('sha256').update(String(raw || '').trim()).digest('hex');
const pushFleetEvent = (type, nodeId, nodeName, message) => {
  fleetState.events.unshift({
    id: `fev-${Date.now()}-${Math.floor(Math.random() * 1000)}`,
    timestamp: new Date().toISOString(),
    nodeId,
    nodeName,
    type,
    message,
  });
  if (fleetState.events.length > 50) fleetState.events.length = 50;
};
const buildFleetEnrollCommands = (hub) => ({
  linux: `curl -fsSL ${hub}/api/fleet/install-agent.sh | sudo sh -s -- --hub ${hub} --token ${fleetState.token}`,
  macos: `curl -fsSL ${hub}/api/fleet/install-agent-macos.sh | sudo bash -s -- --hub ${hub} --token ${fleetState.token}`,
  windows: `$s=(Invoke-RestMethod "${hub}/api/fleet/install-agent.ps1"); & ([scriptblock]::Create($s)) -Hub "${hub}" -Token "${fleetState.token}"`,
});

function evaluateFleetRemote(node, nowMs = Date.now()) {
  const { agentTokenHash: _hidden, ...pub } = node;
  if (!pub.lastHeartbeatAt) {
    return {
      ...pub,
      status: pub.status || 'pending',
      agentConnected: false,
      lastSeen: pub.lastSeen || 'Menunggu handshake agen',
    };
  }
  const ageMs = Math.max(0, nowMs - Date.parse(pub.lastHeartbeatAt));
  const sec = Math.floor(ageMs / 1000);
  const span =
    sec < 5 ? 'Baru saja' : sec < 60 ? `${sec}d lalu` : sec < 3600 ? `${Math.floor(sec / 60)}m lalu` : `${Math.floor(sec / 3600)}j lalu`;
  if (ageMs > (fleetState.offlineAfterSec || 45) * 1000) {
    return {
      ...pub,
      status: 'offline',
      agentConnected: false,
      lastSeen: `Terputus (${span})`,
    };
  }
  const warn =
    (pub.healthScore != null && pub.healthScore < 75) ||
    (pub.cpuPercent != null && pub.cpuPercent >= 85) ||
    (pub.memPercent != null && pub.memPercent >= 88) ||
    (pub.diskPercent != null && pub.diskPercent >= 90);
  return {
    ...pub,
    status: warn ? 'warning' : 'online',
    agentConnected: true,
    lastSeen: span,
  };
}

function getFleetNodes(metrics) {
  const running = appsList.filter((a) => a.installed && a.status === 'running').length;
  const local = {
    id: 'node-local-hub',
    name: metrics.hostname,
    clientOrg: 'Primary KIDEA Hub',
    role: 'Hub (Local)',
    ipAddress: '127.0.0.1',
    os: metrics.kernelVersion,
    arch: metrics.arch || process.arch,
    agentVersion: metrics.version || 'preview',
    status: metrics.healthScore < 75 ? 'warning' : 'online',
    cpuPercent: metrics.cpuPercent,
    memPercent: metrics.memPercent,
    diskPercent: metrics.disks[0]?.usedPercent ?? 0,
    containers: running,
    latencyMs: 0,
    uptimeSec: metrics.uptimeSeconds ?? 0,
    healthScore: metrics.healthScore,
    isLocal: true,
    agentConnected: true,
    lastSeen: 'Live',
    region: 'Local Host',
  };
  const nowMs = Date.now();
  return [local, ...fleetState.remotes.map((r) => evaluateFleetRemote(r, nowMs))];
}

function summarizeFleetNodes(nodes) {
  const s = { total: nodes.length, online: 0, warning: 0, offline: 0, pending: 0 };
  for (const n of nodes) {
    if (n.status === 'online') s.online++;
    else if (n.status === 'warning') s.warning++;
    else if (n.status === 'offline') s.offline++;
    else s.pending++;
  }
  return s;
}

// --- Diagnostics & AI Persistence ---
const aiCfgPath = path.join(DATA_DIR, 'ai_config.json');
let aiCfg = {
  provider: 'auto',
  apiKey: '',
  model: 'gemini-2.5-flash',
  ollamaUrl: 'http://127.0.0.1:11434',
  openaiUrl: 'https://api.openai.com/v1/chat/completions',
};
if (fs.existsSync(aiCfgPath)) {
  try {
    aiCfg = { ...aiCfg, ...JSON.parse(fs.readFileSync(aiCfgPath, 'utf8')) };
  } catch {}
}
const saveAiCfg = () => fs.writeFileSync(aiCfgPath, JSON.stringify(aiCfg, null, 2));

function buildDiagnosis() {
  const m = getMetrics();
  const nodes = getFleetNodes(m);
  const findings = [];

  if (m.memPercent >= 80) {
    findings.push({
      id: 'ram-pressure',
      severity: m.memPercent >= 90 ? 'critical' : 'warning',
      category: 'Memory',
      title: `High memory utilization (${m.memPercent.toFixed(1)}% used)`,
      beginnerExplanation: 'Memori (RAM) server mendekati kapasitas penuh. Layanan berisiko mengalami OOM jika beban meningkat.',
      technicalRootCause: `Used ${(m.memUsedBytes / 1e9).toFixed(2)} GB / ${(m.memTotalBytes / 1e9).toFixed(2)} GB (free: ${(m.memFreeBytes / 1e9).toFixed(2)} GB).`,
      recommendedFix: 'Terapkan batas memori container (mem_limit), aktifkan ZRAM swap di KIDEA OS, atau hentikan container non-kritis.',
      actionId: 'optimize_memory',
      actionLabel: 'Apply Low-Memory Profile',
    });
  } else {
    findings.push({
      id: 'ram-healthy',
      severity: 'info',
      category: 'Memory',
      title: `Memory utilization healthy (${m.memPercent.toFixed(1)}% used)`,
      beginnerExplanation: 'Kapasitas RAM tersedia memadai untuk beban kerja container dan storage.',
      technicalRootCause: `Available memory: ${(m.memFreeBytes / 1e9).toFixed(2)} GB.`,
      recommendedFix: 'Tidak diperlukan tindakan.',
    });
  }

  for (const d of m.disks) {
    if (d.usedPercent >= 80) {
      findings.push({
        id: `disk-${d.mountPoint}`,
        severity: d.usedPercent >= 92 ? 'critical' : 'warning',
        category: 'Storage',
        title: `Volume ${d.mountPoint} space running low (${d.usedPercent.toFixed(1)}%)`,
        beginnerExplanation: 'Ruang penyimpanan tinggal sedikit. Database dan log sistem membutuhkan ruang bebas untuk penulisan data.',
        technicalRootCause: `Mount ${d.mountPoint} free ${(d.freeBytes / 1e9).toFixed(1)} GB / ${(d.totalBytes / 1e9).toFixed(1)} GB.`,
        recommendedFix: 'Bersihkan image Docker tidak terpakai atau arsipkan file lama ke /Backups.',
        actionId: 'clean_cache',
        actionLabel: 'Clean Temporary Cache',
      });
    }
  }

  const stopped = appsList.filter((a) => a.installed && a.status !== 'running');
  if (stopped.length > 0) {
    findings.push({
      id: 'stopped-services',
      severity: 'warning',
      category: 'Services',
      title: `${stopped.length} installed container(s) stopped (${stopped.map((s) => s.name).join(', ')})`,
      beginnerExplanation: 'Terdapat layanan container terpasang yang saat ini dalam status berhenti.',
      technicalRootCause: `Stopped services: ${stopped.map((s) => s.id).join(', ')}.`,
      recommendedFix: 'Mulai ulang layanan dan periksa log container untuk memverifikasi tidak ada konflik port.',
      actionId: 'restart_stopped_apps',
      actionLabel: 'Start Stopped Containers',
    });
  }

  for (const n of nodes) {
    if (!n.isLocal && n.status === 'warning' && n.cpuPercent != null && n.memPercent != null && n.diskPercent != null) {
      findings.push({
        id: `fleet-${n.id}`,
        severity: 'warning',
        category: 'Fleet',
        title: `Node ${n.name} (${n.clientOrg}) exceeded resource threshold`,
        beginnerExplanation: `Node ${n.name} mengalami beban tinggi (CPU ${n.cpuPercent}%, RAM ${n.memPercent}%, Disk ${n.diskPercent}%).`,
        technicalRootCause: `Remote node ${n.name} (${n.ipAddress}) exceeded resource threshold.`,
        recommendedFix: 'Periksa menu Infrastructure > Servers untuk melihat beban node.',
      });
    }
  }

  if (!m.dockerAvailable) {
    findings.push({
      id: 'docker-runtime-info',
      severity: 'info',
      category: 'Services',
      title: 'Docker Engine not detected on host (Preview Mode)',
      beginnerExplanation: 'Operasi container berjalan dalam mode preview. Container nyata berjalan otomatis pada host Linux dengan Docker Engine.',
      technicalRootCause: 'Binary `docker` not found in system PATH; Preview Runtime active.',
      recommendedFix: 'Instal Docker Engine di host Linux atau deploy menggunakan KIDEA OS ISO.',
    });
  }

  return {
    generatedAt: new Date().toTimeString().slice(0, 8),
    engineUsed: 'KIDEA Diagnostic Rules Engine',
    healthScore: m.healthScore,
    summary: `Host ${m.hostname} health ${m.healthScore}/100 (${m.healthStatus}). CPU ${m.cpuPercent.toFixed(1)}%, RAM ${m.memPercent.toFixed(1)}%, ${findings.length} diagnostic finding(s).`,
    findings,
  };
}

async function handleAIChat(question) {
  const m = getMetrics();
  const nodes = getFleetNodes(m);
  const sysCtx = `Anda adalah KIDEA Diagnostics Assistant. Host=${m.hostname}, CPU=${m.cpuPercent}% (${m.cpuCores} threads, ${m.cpuModel}), RAM=${m.memPercent}% (${(m.memFreeBytes / 1e9).toFixed(2)}GB bebas), Health=${m.healthScore}/100, Fleet=${nodes.length} server. Jawab dalam Bahasa Indonesia.`;

  try {
    if (aiCfg.provider === 'gemini' && aiCfg.apiKey) {
      const r = await fetch(`https://generativelanguage.googleapis.com/v1beta/models/${aiCfg.model || 'gemini-2.5-flash'}:generateContent?key=${aiCfg.apiKey}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ contents: [{ role: 'user', parts: [{ text: `${sysCtx}\n\nPertanyaan: ${question}` }] }] }),
      });
      if (r.ok) {
        const data = await r.json();
        const txt = data?.candidates?.[0]?.content?.parts?.[0]?.text;
        if (txt) return { reply: txt, engineUsed: `Gemini Cloud AI (${aiCfg.model})`, timestamp: new Date().toTimeString().slice(0, 8) };
      }
    }
    if (aiCfg.provider === 'openai' && aiCfg.apiKey) {
      const r = await fetch(aiCfg.openaiUrl || 'https://api.openai.com/v1/chat/completions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${aiCfg.apiKey}` },
        body: JSON.stringify({
          model: aiCfg.model || 'gpt-4o-mini',
          messages: [{ role: 'system', content: sysCtx }, { role: 'user', content: question }],
        }),
      });
      if (r.ok) {
        const data = await r.json();
        const txt = data?.choices?.[0]?.message?.content;
        if (txt) return { reply: txt, engineUsed: 'OpenAI-Compatible Cloud AI', timestamp: new Date().toTimeString().slice(0, 8) };
      }
    }
    if (aiCfg.provider === 'ollama') {
      const r = await fetch(`${aiCfg.ollamaUrl}/api/chat`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ model: aiCfg.model || 'llama3.2', stream: false, messages: [{ role: 'system', content: sysCtx }, { role: 'user', content: question }] }),
      });
      if (r.ok) {
        const data = await r.json();
        if (data?.message?.content) return { reply: data.message.content, engineUsed: `Ollama Local AI (${aiCfg.model})`, timestamp: new Date().toTimeString().slice(0, 8) };
      }
    }
  } catch {}

  const ql = question.toLowerCase();
  let reply = '';
  if (ql.includes('ram') || ql.includes('memori') || ql.includes('lambat') || ql.includes('memory')) {
    reply = `**Analisis Memori (${m.hostname}):**\n• RAM terpakai: **${m.memPercent.toFixed(1)}%** (${(m.memUsedBytes / 1e9).toFixed(2)} GB dari ${(m.memTotalBytes / 1e9).toFixed(2)} GB, tersedia ${(m.memFreeBytes / 1e9).toFixed(2)} GB).\n• CPU aktif: **${m.cpuPercent.toFixed(1)}%** (${m.cpuCores} thread).\n\n**Rekomendasi:**\n1. Hentikan container yang tidak dibutuhkan di **Infrastructure > Containers**.\n2. Pada **KIDEA OS**, ZRAM swap aktif otomatis.\n3. Klik **Apply Low-Memory Profile** pada tab Auto-Diagnosis.`;
  } else if (ql.includes('disk') || ql.includes('nas') || ql.includes('storage') || ql.includes('penyimpanan')) {
    const d0 = m.disks[0];
    reply = `**Analisis Penyimpanan:**\n• Volume **${d0?.mountPoint ?? '/'}** terpakai **${d0?.usedPercent ?? 0}%** (tersedia **${((d0?.freeBytes ?? 0) / 1e9).toFixed(1)} GB**).\n• Kelola volume, file browser, dan share SMB/NFS di **Infrastructure > Storage**.`;
  } else if (ql.includes('klien') || ql.includes('fleet') || ql.includes('server') || ql.includes('node')) {
    const warns = nodes.filter((n) => n.status === 'warning' && n.cpuPercent != null).map((n) => `**${n.name}** (${n.clientOrg} — CPU ${n.cpuPercent}%, Disk ${n.diskPercent}%)`);
    reply = `**Ringkasan Server Fleet (${nodes.length} Node):**\n• ${warns.length ? 'Perlu perhatian: ' + warns.join(', ') : 'Semua node aktif dalam kondisi normal.'}\n• Buka **Infrastructure > Servers** untuk mengelola node.`;
  } else {
    const running = appsList.filter((a) => a.installed && a.status === 'running').length;
    const stopped = appsList.filter((a) => a.installed && a.status !== 'running').length;
    reply = `**Ringkasan Kesehatan (${m.hostname}):**\n• Skor Kesehatan: **${m.healthScore}/100** (${m.healthStatus})\n• CPU: **${m.cpuPercent.toFixed(1)}%** | RAM: **${m.memPercent.toFixed(1)}%** (${(m.memFreeBytes / 1e9).toFixed(2)} GB tersedia)\n• Kontainer: **${running} berjalan**, **${stopped} berhenti** | Servers: **${nodes.length} node**`;
  }
  return { reply, engineUsed: 'KIDEA Built-in Diagnostic Engine (Offline)', timestamp: new Date().toTimeString().slice(0, 8) };
}

// --- HTTP Helpers ---
const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'application/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.webp': 'image/webp',
  '.json': 'application/json',
  '.ico': 'image/x-icon',
};

const ALLOWED_ORIGINS = new Set([
  'http://localhost:5173',
  'http://127.0.0.1:5173',
  `http://localhost:${PORT}`,
  `http://127.0.0.1:${PORT}`,
]);

function corsHeaders(req) {
  const origin = req.headers.origin;
  const headers = {
    'Access-Control-Allow-Methods': 'GET, POST, PUT, DELETE, OPTIONS',
    'Access-Control-Allow-Headers': 'Content-Type, Authorization',
  };
  if (origin && ALLOWED_ORIGINS.has(origin)) {
    headers['Access-Control-Allow-Origin'] = origin;
    headers['Access-Control-Allow-Credentials'] = 'true';
    headers['Vary'] = 'Origin';
  }
  return headers;
}

function sendJSON(req, res, code, obj, extraHeaders = {}) {
  res.writeHead(code, {
    'Content-Type': 'application/json; charset=utf-8',
    ...corsHeaders(req),
    ...extraHeaders,
  });
  res.end(JSON.stringify(obj));
}

function readBody(req, limit = Infinity) {
  return new Promise((resolve, reject) => {
    let raw = '';
    let bytes = 0;
    req.setEncoding('utf8');
    req.on('data', c => {
      bytes += Buffer.byteLength(c);
      if (bytes > limit) reject(nasError(413, 'Permintaan terlalu besar.'));
      else raw += c;
    });
    req.on('error', reject);
    req.on('end', () => {
      try {
        resolve(JSON.parse(raw || '{}'));
      } catch {
        resolve({});
      }
    });
  });
}

const server = http.createServer(async (req, res) => {
  if (req.method === 'OPTIONS') {
    res.writeHead(204, corsHeaders(req));
    return res.end();
  }

  const urlObj = new URL(req.url, `http://${req.headers.host}`);
  const p = urlObj.pathname;

  try {
    if (/^\/catalog-icons\/[a-z0-9-]+\.(png|ico|svg)$/.test(p)) {
      const mime = { '.png': 'image/png', '.ico': 'image/x-icon', '.svg': 'image/svg+xml' };
      const content = fs.readFileSync(path.join(catalogDir, path.basename(p)));
      res.writeHead(200, {
        'Content-Type': mime[path.extname(p)],
        'Content-Security-Policy': "default-src 'none'; style-src 'unsafe-inline'; sandbox",
        'X-Content-Type-Options': 'nosniff',
      });
      return res.end(content);
    }
    if (p === '/api/auth/status') {
      const user = getCurrentUser(req);
      return sendJSON(req, res, 200, {
        authEnabled: authState.authEnabled,
        authenticated: !authState.authEnabled || Boolean(user),
        currentUser: user,
      });
    }

    if (p === '/api/auth/login' && req.method === 'POST') {
      const { username = '', password = '' } = await readBody(req);
      const u = authState.users.find((x) => x.username.toLowerCase() === String(username).trim().toLowerCase());
      if (!u || !u.passwordHash || hashPassword(u.salt, password) !== u.passwordHash) {
        addLog('WARN', 'auth', `Failed login attempt for user ${username}`);
        return sendJSON(req, res, 401, { error: 'username atau password salah' });
      }
      const token = crypto.randomBytes(32).toString('hex');
      sessions.set(token, { username: u.username, expiresAt: Date.now() + 86400_000 });
      addLog('INFO', 'auth', `User signed in: ${u.username}`);
      return sendJSON(req, res, 200, { ok: true, user: toPublicUser(u) }, {
        'Set-Cookie': `kidea_preview_session=${token}; Path=/; HttpOnly; SameSite=Lax; Max-Age=86400`,
      });
    }

    if (p === '/api/auth/logout') {
      const token = readSessionToken(req);
      if (token) sessions.delete(token);
      return sendJSON(req, res, 200, { ok: true }, {
        'Set-Cookie': 'kidea_preview_session=; Path=/; HttpOnly; SameSite=Lax; Max-Age=0',
      });
    }

    if (p === '/api/fleet/install-agent.sh' || p === '/api/fleet/install-agent-macos.sh' || p === '/api/fleet/install-agent.ps1') {
      res.writeHead(200, { 'Content-Type': 'text/plain; charset=utf-8' });
      return res.end(
        `# KIDEA Fleet Agent Installer (${path.basename(p)}) — Preview Parity\n# Jalankan daemon Go kidead di server produksi untuk installer layanan penuh.\n`
      );
    }

    if (p === '/api/fleet/agent/enroll' && req.method === 'POST') {
      const authHdr = String(req.headers.authorization || '').trim();
      const tok = authHdr.toLowerCase().startsWith('bearer ') ? authHdr.slice(7).trim() : '';
      if (!tok || tok !== fleetState.token) {
        return sendJSON(req, res, 401, { error: 'token agen atau hub tidak valid' });
      }
      const b = await readBody(req);
      const name = String(b.name || '').trim();
      if (!name) return sendJSON(req, res, 400, { error: 'nama host agen wajib diisi' });
      const agentToken = 'kidea_node_' + crypto.randomBytes(20).toString('hex');
      const nowISO = new Date().toISOString();
      let rec = fleetState.remotes.find(
        (r) => (b.nodeId && r.id === b.nodeId) || r.name.toLowerCase() === name.toLowerCase()
      );
      if (!rec) {
        rec = {
          id: `node-${Date.now()}`,
          name,
          clientOrg: b.clientOrg || 'KIDEA Fleet',
          role: b.role || 'Client Node',
          ipAddress: b.ipAddress || req.socket.remoteAddress || 'unknown',
          os: b.os || 'Linux',
          arch: b.arch || '',
          agentVersion: b.agentVersion || 'agent',
          status: 'online',
          cpuPercent: null,
          memPercent: null,
          diskPercent: null,
          containers: null,
          latencyMs: null,
          isLocal: false,
          agentConnected: true,
          lastSeen: 'Baru saja',
          lastHeartbeatAt: nowISO,
          region: b.region || 'LAN / Remote',
          tokenHint: '••••' + agentToken.slice(-4),
          agentTokenHash: hashFleetToken(agentToken),
        };
        fleetState.remotes.push(rec);
      } else {
        rec.os = b.os || rec.os;
        rec.arch = b.arch || rec.arch;
        rec.agentVersion = b.agentVersion || rec.agentVersion;
        rec.ipAddress = b.ipAddress || rec.ipAddress;
        rec.status = 'online';
        rec.agentConnected = true;
        rec.lastHeartbeatAt = nowISO;
        rec.tokenHint = '••••' + agentToken.slice(-4);
        rec.agentTokenHash = hashFleetToken(agentToken);
      }
      saveFleet();
      addLog('INFO', 'fleet-hub', `Agen fleet ${rec.name} (${rec.id}) berhasil terdaftar`);
      return sendJSON(req, res, 200, {
        nodeId: rec.id,
        name: rec.name,
        agentToken,
        heartbeatIntervalSec: 15,
        offlineAfterSec: 45,
        hubVersion: 'preview',
      });
    }

    if (p === '/api/fleet/agent/heartbeat' && req.method === 'POST') {
      const authHdr = String(req.headers.authorization || '').trim();
      const tok = authHdr.toLowerCase().startsWith('bearer ') ? authHdr.slice(7).trim() : '';
      const h = tok ? hashFleetToken(tok) : '';
      const rec = h ? fleetState.remotes.find((r) => r.agentTokenHash === h) : null;
      if (!rec) return sendJSON(req, res, 401, { error: 'token agen atau hub tidak valid' });
      const b = await readBody(req);
      const prev = evaluateFleetRemote(rec).status;
      if (b.name) rec.name = String(b.name);
      if (b.ipAddress) rec.ipAddress = String(b.ipAddress);
      if (b.os) rec.os = String(b.os);
      if (b.arch) rec.arch = String(b.arch);
      if (b.agentVersion) rec.agentVersion = String(b.agentVersion);
      if (typeof b.cpuPercent === 'number') rec.cpuPercent = b.cpuPercent;
      if (typeof b.memPercent === 'number') rec.memPercent = b.memPercent;
      if (typeof b.diskPercent === 'number') rec.diskPercent = b.diskPercent;
      if (typeof b.containers === 'number') rec.containers = b.containers;
      if (typeof b.latencyMs === 'number') rec.latencyMs = b.latencyMs;
      if (typeof b.uptimeSec === 'number') rec.uptimeSec = b.uptimeSec;
      if (typeof b.healthScore === 'number') rec.healthScore = b.healthScore;
      rec.lastHeartbeatAt = new Date().toISOString();
      const cur = evaluateFleetRemote(rec);
      rec.status = cur.status;
      rec.agentConnected = true;
      saveFleet();
      return sendJSON(req, res, 200, {
        ok: true,
        nodeId: rec.id,
        status: rec.status,
        recovered: prev === 'offline',
        nextHeartbeatSec: 15,
        serverTime: rec.lastHeartbeatAt,
      });
    }

    if (p.startsWith('/api/') && !isAuthorized(req)) {
      return sendJSON(req, res, 401, { error: 'authentication required' });
    }

    if (p === '/api/auth/users') {
      if (req.method === 'GET') return sendJSON(req, res, 200, authState.users.map(toPublicUser));
      if (req.method === 'POST') {
        const b = await readBody(req);
        const uname = String(b.username || '').trim();
        if (!uname) return sendJSON(req, res, 400, { error: 'username wajib diisi' });
        if (authState.users.some((u) => u.username.toLowerCase() === uname.toLowerCase())) {
          return sendJSON(req, res, 400, { error: `username '${uname}' sudah terdaftar` });
        }
        if (b.password !== undefined && b.password !== '' && !isStrongPassword(String(b.password))) {
          return sendJSON(req, res, 400, { error: PASSWORD_POLICY_MSG });
        }
        const salt = b.password ? crypto.randomBytes(16).toString('hex') : '';
        const user = {
          id: `usr-${crypto.randomBytes(6).toString('hex')}`,
          username: uname,
          displayName: String(b.displayName || uname).trim(),
          role: b.role === 'admin' ? 'admin' : 'viewer',
          createdAt: new Date().toISOString().slice(0, 10),
          salt,
          passwordHash: b.password ? hashPassword(salt, b.password) : '',
        };
        authState.users.push(user);
        saveUsers();
        addLog('INFO', 'users', `Created user account: ${user.username} (${user.role})`);
        return sendJSON(req, res, 200, toPublicUser(user));
      }
      if (req.method === 'DELETE') {
        const id = urlObj.searchParams.get('id');
        if (authState.users.length <= 1) return sendJSON(req, res, 400, { error: 'minimal harus ada 1 akun' });
        const target = authState.users.find((u) => u.id === id);
        if (!target) return sendJSON(req, res, 404, { error: 'pengguna tidak ditemukan' });
        if (target.role === 'admin' && authState.users.filter((u) => u.role === 'admin').length <= 1) {
          return sendJSON(req, res, 400, { error: 'tidak dapat menghapus satu-satunya admin' });
        }
        authState.users = authState.users.filter((u) => u.id !== id);
        saveUsers();
        addLog('WARN', 'users', `Deleted user account ${id}`);
        return sendJSON(req, res, 200, { ok: true });
      }
    }

    if (p === '/api/auth/password' && req.method === 'POST') {
      const { username = '', password = '' } = await readBody(req);
      if (!isStrongPassword(String(password))) {
        return sendJSON(req, res, 400, { error: PASSWORD_POLICY_MSG });
      }
      const u = authState.users.find((x) => x.username.toLowerCase() === String(username).toLowerCase());
      if (!u) return sendJSON(req, res, 404, { error: 'pengguna tidak ditemukan' });
      u.salt = crypto.randomBytes(16).toString('hex');
      u.passwordHash = hashPassword(u.salt, password);
      saveUsers();
      addLog('INFO', 'users', `Password updated for ${u.username}`);
      return sendJSON(req, res, 200, { ok: true });
    }

    if (p === '/api/auth/lock' && req.method === 'POST') {
      const { enabled } = await readBody(req);
      if (enabled && !authState.users.some((u) => u.role === 'admin' && u.passwordHash)) {
        return sendJSON(req, res, 400, { error: 'atur password akun admin terlebih dahulu sebelum mengaktifkan kunci login' });
      }
      authState.authEnabled = Boolean(enabled);
      saveUsers();
      addLog('INFO', 'auth', `Login lock set to ${authState.authEnabled}`);
      return sendJSON(req, res, 200, { ok: true, authEnabled: authState.authEnabled });
    }

    if (p === '/api/settings') {
      if (req.method === 'POST') {
        const b = await readBody(req);
        serverSettings = {
          serverName: b.serverName || serverSettings.serverName,
          theme: b.theme === 'light' ? 'light' : 'dark',
          sidebarCollapsed: Boolean(b.sidebarCollapsed),
          compactTables: Boolean(b.compactTables),
          showOperationalHints: b.showOperationalHints !== undefined ? Boolean(b.showOperationalHints) : serverSettings.showOperationalHints,
        };
        saveSettings();
        addLog('INFO', 'settings', 'Updated KIDEA server settings');
      }
      return sendJSON(req, res, 200, serverSettings);
    }

    if (p === '/api/system/metrics') return sendJSON(req, res, 200, getMetrics());
    if (p === '/api/system/logs') return sendJSON(req, res, 200, logs);
    if (p === '/api/system/support-bundle' && req.method === 'GET') {
      const user = getCurrentUser(req);
      if (authState.authEnabled && (!user || user.role !== 'admin')) {
        return sendJSON(req, res, user ? 403 : 401, { error: user ? 'administrator required' : 'authentication required' });
      }
      const now = new Date();
      const m = getMetrics();
      const padOctal = (num, width) => num.toString(8).padStart(width - 1, '0') + '\0';
      const chunks = [];
      const addTarEntry = (name, obj) => {
        const body = Buffer.from(JSON.stringify(obj, null, 2) + '\n', 'utf8');
        const header = Buffer.alloc(512, 0);
        header.write(name.slice(0, 99), 0, 'utf8');
        header.write(padOctal(0o644, 8), 100, 'ascii');
        header.write(padOctal(0, 8), 108, 'ascii');
        header.write(padOctal(0, 8), 116, 'ascii');
        header.write(padOctal(body.length, 12), 124, 'ascii');
        header.write(padOctal(Math.floor(now.getTime() / 1000), 12), 136, 'ascii');
        header.fill(0x20, 148, 156);
        header.write('0', 156, 'ascii');
        header.write('ustar\0', 257, 'ascii');
        header.write('00', 263, 'ascii');
        let sum = 0;
        for (let i = 0; i < 512; i++) sum += header[i];
        header.write(sum.toString(8).padStart(6, '0') + '\0 ', 148, 'ascii');
        chunks.push(header, body);
        const rem = body.length % 512;
        if (rem !== 0) chunks.push(Buffer.alloc(512 - rem, 0));
      };
      const installedApps = appsList.filter((a) => a.installed).map((a) => ({
        id: a.id, name: a.name, version: a.version, category: a.category,
        installed: a.installed, status: a.status, port: a.port, image: a.image,
      }));
      const bundleEntries = {
        'kidea-support/manifest.json': {
          generatedAt: now.toISOString(), product: m.product, version: m.version,
          hostname: m.hostname, os: process.platform, arch: process.arch, scrubbed: true, preview: true,
        },
        'kidea-support/system-metrics.json': m,
        'kidea-support/diagnosis.json': buildDiagnosis(),
        'kidea-support/storage-summary.json': { rootDir: NAS_ROOT, pools, shares },
        'kidea-support/apps-summary.json': installedApps,
        'kidea-support/fleet-summary.json': { nodes: buildFleetNodes(m), events: fleetState.events || [] },
        'kidea-support/recent-logs.json': logs,
        'kidea-support/update-status.json': { version: m.version, helperAvailable: false, preview: true },
      };
      for (const [entryName, payload] of Object.entries(bundleEntries)) {
        addTarEntry(entryName, payload);
      }
      chunks.push(Buffer.alloc(1024, 0));
      const gzData = zlib.gzipSync(Buffer.concat(chunks));
      const stamp = now.toISOString().replace(/[-:]/g, '').replace(/\..+$/, '').replace('T', '-');
      res.writeHead(200, {
        ...corsHeaders(req),
        'Content-Type': 'application/gzip',
        'Content-Disposition': `attachment; filename="kidea-support-preview-${stamp}.tar.gz"`,
        'Cache-Control': 'no-store',
        'X-Content-Type-Options': 'nosniff',
      });
      return res.end(gzData);
    }
    if (p === '/api/system/power') {
      if (getCurrentUser(req)?.role !== 'admin') {
        return sendJSON(req, res, 403, { error: 'administrator required' });
      }
      if (req.method === 'GET') {
        return sendJSON(req, res, 200, {
          available: false,
          reason: 'Fitur ini hanya tersedia pada instalasi KIDEA OS',
        });
      }
      if (req.method === 'POST') {
        return sendJSON(req, res, 503, {
          error: 'Fitur ini hanya tersedia pada instalasi KIDEA OS',
        });
      }
      return sendJSON(req, res, 405, { error: 'method not allowed' });
    }

    if (p.startsWith('/api/system/update')) {
      if (getCurrentUser(req)?.role !== 'admin') {
        return sendJSON(req, res, 403, { error: 'administrator required' });
      }
      const m = getMetrics();
      const baseStatus = {
        currentVersion: m.version,
        currentCommit: m.buildCommit || 'preview',
        buildTime: m.buildTime || '',
        os: m.os,
        arch: m.arch,
        helperAvailable: false,
        helperReason: 'Fitur pembaruan OTA & rollback hanya aktif pada instalasi KIDEA OS Linux.',
        rollbackAvailable: false,
        activeReleaseVersion: m.version,
        activeReleaseCommit: m.buildCommit || 'preview',
        state: 'idle',
        includePrerelease: true,
        updateAvailable: false,
        candidate: null,
        stagedBundle: null,
      };
      if (p === '/api/system/update/status' && req.method === 'GET') {
        return sendJSON(req, res, 200, baseStatus);
      }
      if (p === '/api/system/update/check' && req.method === 'POST') {
        return sendJSON(req, res, 200, {
          ...baseStatus,
          lastCheckedAt: new Date().toISOString(),
        });
      }
      return sendJSON(req, res, 503, {
        error: 'Fitur pembaruan OTA & rollback hanya tersedia pada instalasi KIDEA OS Linux',
      });
    }

    if (p === '/api/system/stream') {
      res.writeHead(200, {
        'Content-Type': 'text/event-stream',
        'Cache-Control': 'no-cache',
        Connection: 'keep-alive',
        ...corsHeaders(req),
      });
      res.write(`event: telemetry\ndata: ${JSON.stringify({ metrics: getMetrics(), logs })}\n\n`);
      sseClients.add(res);
      req.on('close', () => sseClients.delete(res));
      return;
    }

    if (p === '/api/terminal/exec' && req.method === 'POST') {
      const { command = '' } = await readBody(req);
      const cmd = command.trim().toLowerCase();
      const m = getMetrics();
      let output = '';
      if (cmd === 'help') output = 'KIDEA Safe Console:\n  status      - System health & hardware summary\n  uptime      - Server uptime\n  df -h       - Disk & NAS volume usage\n  free -h     - Memory utilization\n  apps        - Installed containers\n  fleet       - Registered servers & nodes\n  ai diagnose - Run KIDEA Diagnostics scan\n  clear       - Clear terminal buffer';
      else if (cmd === 'status' || cmd === 'neofetch' || cmd === 'kidea') output = `  ${m.product} v${m.version}\n  Host   : ${m.hostname} (${m.os}/${m.arch})\n  CPU    : ${m.cpuModel} (${m.cpuCores} threads, ${m.cpuPercent}%)\n  Memory : ${(m.memUsedBytes / 1e9).toFixed(2)} GB / ${(m.memTotalBytes / 1e9).toFixed(2)} GB (${m.memPercent}%)\n  Health : ${m.healthScore}/100 (${m.healthStatus})`;
      else if (cmd === 'uptime') {
        const hrs = Math.floor(m.uptimeSeconds / 3600);
        const mins = Math.floor((m.uptimeSeconds % 3600) / 60);
        output = `up ${hrs} hours, ${mins} minutes (${m.uptimeSeconds} seconds)`;
      } else if (cmd === 'df -h' || cmd === 'df') output = m.disks.map((d) => `${d.mountPoint.padEnd(10)} ${d.filesystem.padEnd(6)} Total:${(d.totalBytes / 1e9).toFixed(1)}GB Free:${(d.freeBytes / 1e9).toFixed(1)}GB Use:${d.usedPercent}%`).join('\n');
      else if (cmd === 'free -h' || cmd === 'free') output = `RAM Total: ${(m.memTotalBytes / 1e9).toFixed(2)} GB | Used: ${(m.memUsedBytes / 1e9).toFixed(2)} GB (${m.memPercent}%) | Free: ${(m.memFreeBytes / 1e9).toFixed(2)} GB`;
      else if (cmd === 'apps' || cmd === 'docker ps') output = appsList.filter((a) => a.installed).map((a) => `${a.name.padEnd(22)} ${a.status.padEnd(10)} :${a.port} (${a.image})`).join('\n');
      else if (cmd === 'fleet') output = getFleetNodes(m).map((n) => `[${n.status.toUpperCase()}] ${n.name.padEnd(24)} | ${n.clientOrg.padEnd(20)} | CPU:${n.cpuPercent != null ? n.cpuPercent + '%' : 'N/A'} RAM:${n.memPercent != null ? n.memPercent + '%' : 'N/A'}`).join('\n');
      else if (cmd === 'ai diagnose' || cmd === 'ai') {
        const rep = buildDiagnosis();
        output = `[KIDEA Diagnostics] ${rep.summary}\n` + rep.findings.map((f) => ` - [${f.severity.toUpperCase()}] ${f.title}`).join('\n');
      } else output = `Unknown command '${command}'. Type 'help' for available commands.`;
      addLog('INFO', 'web-console', `Executed: ${command}`);
      return sendJSON(req, res, 200, { output });
    }

    if (p === '/api/storage/overview') {
      return sendJSON(req, res, 200, {
        nasVolume: volumeFor('/'),
        disks: getMetrics().disks,
        pools,
        physicalDrives: null,
        shares,
        rootDir: NAS_ROOT,
        smbStatus: {
          helperAvailable: false,
          installed: false,
          running: false,
          shareCount: 0,
          activeShares: [],
          smbUsers: [],
          detail: 'Mode Preview Windows: kidea-helper dan Samba (smbd) tidak berjalan di runtime ini.',
        },
        nfsStatus: {
          helperAvailable: false,
          installed: false,
          running: false,
          exportCount: 0,
          activeExports: [],
          detail: 'Mode Preview: kidea-helper dan nfs-kernel-server hanya tersedia pada instalasi KIDEA OS Linux.',
        },
      });
    }

    if (p.startsWith('/api/storage/') && getCurrentUser(req)?.role !== 'admin') {
      return sendJSON(req, res, 403, { error: 'Akses berkas memerlukan akun administrator.' });
    }
    if (p === '/api/storage/transfer') {
      return await transferNas(req, res, urlObj.searchParams.get('path') || '');
    }
    if (p === '/api/storage/files') {
      if (req.method === 'GET') {
        const { full, norm } = safeNasPath(urlObj.searchParams.get('path') || '/');
        const entries = fs.readdirSync(full, { withFileTypes: true });
        const items = entries
          .filter(e => !e.name.toLowerCase().startsWith(STAGING) && (e.isFile() || e.isDirectory()))
          .map((e) => {
            const st = fs.statSync(path.join(full, e.name));
            return {
              name: e.name,
              path: (norm === '/' ? '' : norm) + '/' + e.name,
              isDir: e.isDirectory(),
              sizeBytes: st.size,
              modifiedAt: st.mtime.toISOString().slice(0, 16).replace('T', ' '),
              extension: e.isDirectory() ? '' : path.extname(e.name).slice(1),
              permissions: e.isDirectory() ? 'drwxr-xr-x' : '-rw-r--r--',
            };
          })
          .sort((a, b) => (a.isDir !== b.isDir ? (a.isDir ? -1 : 1) : a.name.localeCompare(b.name)));
        return sendJSON(req, res, 200, { path: norm, items, volume: volumeFor(norm) });
      }
      if (req.method === 'POST') {
        const body = await readBody(req, 1024 ** 2);
        const { full } = safeNasPath(body.path || '/');
        if (body.action === 'mkdir') {
          fs.mkdirSync(full, { recursive: true });
          addLog('INFO', 'storage-nas', `Created folder ${body.path}`);
          return sendJSON(req, res, 200, { ok: true });
        }
        if (body.action === 'write') {
          const content = body.content ?? '';
          if (typeof content !== 'string' || content.includes('\0') || Buffer.byteLength(content) > MAX_TEXT) throw nasError(400, textError);
          if (fs.existsSync(full)) readNasText(full);
          fs.mkdirSync(path.dirname(full), { recursive: true });
          fs.writeFileSync(full, content);
          addLog('INFO', 'storage-nas', `Saved file ${body.path}`);
          return sendJSON(req, res, 200, { ok: true });
        }
        if (body.action === 'read') {
          return sendJSON(req, res, 200, { content: readNasText(full) });
        }
      }
      if (req.method === 'DELETE') {
        const { full, norm } = safeNasPath(urlObj.searchParams.get('path') || '');
        if (norm === '/') return sendJSON(req, res, 400, { error: 'Cannot delete root' });
        fs.rmSync(full, { recursive: true, force: true });
        addLog('WARN', 'storage-nas', `Deleted NAS item ${norm}`);
        return sendJSON(req, res, 200, { ok: true });
      }
    }

    if (p === '/api/storage/shares') {
      if (req.method === 'GET') return sendJSON(req, res, 200, shares);
      if (req.method === 'POST') {
        const body = await readBody(req);
        if (body.action === 'toggle') {
          const s = shares.find((x) => x.id === body.id);
          if (!s) return sendJSON(req, res, 404, { error: 'Not found' });
          s.enabled = !s.enabled;
          saveShares();
          return sendJSON(req, res, 200, {
            ...s,
            smbSynced: false,
            smbError: 'Mode Preview Windows: perubahan disimpan lokal tanpa menyinkronkan Samba.',
          });
        }
        if (body.action === 'update-users') {
          const s = shares.find((x) => x.id === body.id);
          if (!s) return sendJSON(req, res, 404, { error: 'Not found' });
          s.allowedUsers = Array.isArray(body.allowedUsers)
            ? body.allowedUsers.map((u) => String(u).trim()).filter(Boolean)
            : [];
          saveShares();
          return sendJSON(req, res, 200, {
            ...s,
            smbSynced: false,
            smbError: 'Mode Preview Windows: daftar pengguna disimpan lokal tanpa menyinkronkan Samba.',
          });
        }
        const name = (body.name || 'Share').trim();
        const sharePath = body.path?.startsWith('/') ? body.path : `/${name}`;
        fs.mkdirSync(safeNasPath(sharePath).full, { recursive: true });
        const allowedUsers = Array.isArray(body.allowedUsers)
          ? body.allowedUsers.map((u) => String(u).trim()).filter(Boolean)
          : [];
        const created = {
          id: `share-${Date.now()}`,
          name,
          path: sharePath,
          protocol: body.protocol || 'SMB + NFS',
          access: body.access || 'Read/Write',
          enabled: true,
          allowedUsers,
          mountWin: `\\\\kidea.local\\${name}`,
          mountMac: `smb://kidea.local/${name}`,
          mountLinux: `sudo mount -t nfs kidea.local:/nas${sharePath} /mnt/${name.toLowerCase()}`,
          description: body.description || 'Network share KIDEA Storage',
        };
        shares.push(created);
        saveShares();
        return sendJSON(req, res, 200, {
          ...created,
          smbSynced: false,
          smbError: 'Mode Preview Windows: folder disimpan lokal tanpa layanan Samba nyata.',
        });
      }
      if (req.method === 'DELETE') {
        const id = urlObj.searchParams.get('id');
        shares = shares.filter((s) => s.id !== id);
        saveShares();
        addLog('WARN', 'storage-nas', `Removed NAS share ${id}`);
        return sendJSON(req, res, 200, { ok: true, smbSynced: false });
      }
    }

    if (
      p === '/api/storage/smb-users' ||
      p === '/api/storage/shares/sync' ||
      p === '/api/storage/nfs/sync' ||
      p === '/api/storage/pools' ||
      p === '/api/storage/pools/replace'
    ) {
      if (p === '/api/storage/pools' && req.method === 'GET') {
        return sendJSON(req, res, 200, { pools });
      }
      return sendJSON(req, res, 503, {
        error: 'Mode Preview: operasi kidea-helper (SMB/NFS/RAID Pool) hanya tersedia pada instalasi KIDEA OS Linux.',
      });
    }

    if (p === '/api/storage/smart') {
      return sendJSON(req, res, 200, {
        helperAvailable: false,
        items: [],
        detail: 'Mode Preview Windows: telemetri S.M.A.R.T hanya tersedia pada instalasi Linux KideaOS.',
      });
    }

    if (p === '/api/storage/usb/mount' || p === '/api/storage/usb/unmount') {
      return sendJSON(req, res, 503, {
        error: 'Mode Preview Windows: pemasangan dan pelepasan USB eksternal hanya tersedia pada Linux KideaOS.',
      });
    }

    if (p === '/api/backups/status' && req.method === 'GET') {
      return sendJSON(req, res, 200, {
        tools: { nativeAvailable: false, resticAvailable: false, rcloneAvailable: false },
        jobs: previewBackupJobs,
        snapshots: [],
      });
    }

    if (p === '/api/backups/jobs') {
      if (req.method === 'GET') return sendJSON(req, res, 200, previewBackupJobs);
      if (req.method === 'POST') {
        const body = await readBody(req);
        const job = {
          id: body?.id || `job-preview-${Date.now()}`,
          name: String(body?.name || 'Cadangan Preview'),
          sourceFolders: Array.isArray(body?.sourceFolders) ? body.sourceFolders : ['/Documents'],
          targetPath: String(body?.targetPath || '/Backups/Arsip-Harian'),
          engine: body?.engine || 'native',
          schedule: body?.schedule || 'manual',
          hour: Number(body?.hour || 2),
          dayOfWeek: Number(body?.dayOfWeek || 0),
          keepLast: Number(body?.keepLast || 7),
          encrypted: Boolean(body?.encrypted),
          hasPassphrase: Boolean(body?.passphrase),
          enabled: Boolean(body?.enabled),
          lastStatus: '',
        };
        const idx = previewBackupJobs.findIndex((x) => x.id === job.id);
        if (idx >= 0) previewBackupJobs[idx] = job;
        else previewBackupJobs.push(job);
        return sendJSON(req, res, 200, job);
      }
      if (req.method === 'DELETE') {
        const id = urlObj.searchParams.get('id');
        previewBackupJobs = previewBackupJobs.filter((x) => x.id !== id);
        return sendJSON(req, res, 200, { ok: true });
      }
    }

    if (p === '/api/backups/run' || p === '/api/backups/restore' || p === '/api/backups/snapshots') {
      return sendJSON(req, res, 503, {
        error: 'Mode Preview Windows: eksekusi mesin backup/pemulihan nyata berjalan di daemon Linux kidead.',
      });
    }

    if (p === '/api/notifications/config') {
      if (req.method === 'GET') return sendJSON(req, res, 200, previewNotifyCfg);
      if (req.method === 'POST') {
        const body = await readBody(req);
        previewNotifyCfg = {
          ...previewNotifyCfg,
          enabled: Boolean(body?.enabled),
          cooldownMinutes: Number(body?.cooldownMinutes || 30),
          rules: { ...previewNotifyCfg.rules, ...(body?.rules || {}) },
          telegram: { enabled: Boolean(body?.telegram?.enabled), chatId: String(body?.telegram?.chatId || ''), hasBotToken: Boolean(body?.telegram?.botToken || previewNotifyCfg.telegram.hasBotToken) },
          ntfy: { enabled: Boolean(body?.ntfy?.enabled), serverUrl: String(body?.ntfy?.serverUrl || 'https://ntfy.sh'), topic: String(body?.ntfy?.topic || ''), hasToken: Boolean(body?.ntfy?.token || previewNotifyCfg.ntfy.hasToken) },
          webhook: { enabled: Boolean(body?.webhook?.enabled), url: String(body?.webhook?.url || ''), hasBearerToken: Boolean(body?.webhook?.bearerToken || previewNotifyCfg.webhook.hasBearerToken) },
          smtp: { enabled: Boolean(body?.smtp?.enabled), host: String(body?.smtp?.host || ''), port: Number(body?.smtp?.port || 587), username: String(body?.smtp?.username || ''), from: String(body?.smtp?.from || ''), to: String(body?.smtp?.to || ''), hasPassword: Boolean(body?.smtp?.password || previewNotifyCfg.smtp.hasPassword) },
        };
        return sendJSON(req, res, 200, previewNotifyCfg);
      }
    }

    if (p === '/api/notifications/test' && req.method === 'POST') {
      return sendJSON(req, res, 200, {
        ok: true,
        results: [{ channel: 'preview', sent: false, error: 'Mode Preview Windows: pengiriman notifikasi keluar dinonaktifkan.' }],
      });
    }

    const buildPreviewRemoteStatus = () => {
      const m = getMetrics();
      const hostname = m.hostname || 'kidea-preview';
      const lanUrls = (m.netInterfaces || []).map((iface, i) => ({
        label: i === 0 ? 'Jaringan Lokal (LAN)' : `Jaringan Lokal (LAN #${i + 1})`,
        url: `http://${iface.ipv4}:${PORT}`,
        type: 'lan',
        https: false,
        recommended: false,
        detail: 'Mode Preview Windows: alamat LAN mesin pratinjau.',
      }));
      lanUrls.push({
        label: 'Nama Lokal (.local)',
        url: `http://${hostname}.local:${PORT}`,
        type: 'mdns',
        https: false,
        recommended: false,
        detail: 'Gunakan bila jaringan lokal mendukung mDNS.',
      });
      const recommendedMobileUrl =
        (previewRemoteCfg.preferredMethod === 'public' && previewRemoteCfg.publicUrl) ||
        previewRemoteCfg.publicUrl ||
        lanUrls[0]?.url ||
        `http://localhost:${PORT}`;
      for (const u of lanUrls) {
        if (u.url === recommendedMobileUrl) u.recommended = true;
      }
      const cfApp = appsList.find((a) => a.id === 'cloudflared');
      const proxyApps = appsList
        .filter((a) => a.installed && a.status === 'running' && a.port > 0 && a.scheme !== 'tcp')
        .map((a) => {
          const idx = (a.indexPath || '').trim();
          const suffix = !idx || idx === '/' ? '/' : idx.startsWith('/') ? idx : `/${idx}`;
          const isCctv =
            String(a.category || '').toLowerCase() === 'cctv' ||
            ['go2rtc', 'frigate', 'shinobi', 'zoneminder', 'viseron', 'motioneye'].includes(a.id);
          return {
            id: a.id,
            name: a.name,
            category: a.category,
            scheme: a.scheme || 'http',
            port: a.port,
            localOnly: Boolean(a.portMappings?.some((pm) => String(pm.raw || '').startsWith('127.0.0.1:'))),
            isCctv,
            proxyPath: `/app-proxy/${a.id}${suffix}`,
          };
        });
      return {
        config: previewRemoteCfg,
        helperAvailable: false,
        hostname,
        localPort: Number(PORT),
        useHttps: false,
        lanUrls,
        tailscale: {
          installed: false,
          running: false,
          loggedIn: false,
          backendState: 'NotInstalled',
          detail: 'Mode Preview Windows: kontrol Tailscale memerlukan KIDEA OS Linux.',
        },
        cloudflare: {
          containerInstalled: Boolean(cfApp?.installed),
          containerRunning: Boolean(cfApp?.installed && cfApp?.status === 'running'),
          hostBinaryInstalled: false,
          publicUrl: previewRemoteCfg.publicUrl || undefined,
          detail: previewRemoteCfg.publicUrl
            ? 'URL publik HTTPS tersimpan (Mode Preview Windows).'
            : 'Mode Preview Windows: simpan URL publik HTTPS untuk menguji tampilan QR.',
        },
        proxyApps,
        recommendedMobileUrl,
      };
    };

    if (p === '/api/remote/status' && req.method === 'GET') {
      return sendJSON(req, res, 200, buildPreviewRemoteStatus());
    }

    if (p === '/api/remote/config' && req.method === 'POST') {
      const body = await readBody(req);
      const rawUrl = String(body?.publicUrl || '').trim();
      if (rawUrl) {
        let parsed;
        try {
          parsed = new URL(rawUrl);
        } catch {
          return sendJSON(req, res, 400, { error: 'URL publik tidak valid.' });
        }
        if ((parsed.protocol !== 'https:' && parsed.protocol !== 'http:') || parsed.username || parsed.password) {
          return sendJSON(req, res, 400, { error: 'URL publik harus memakai https:// atau http:// tanpa kredensial.' });
        }
      }
      const method = ['auto', 'lan', 'tailscale', 'public'].includes(String(body?.preferredMethod || 'auto'))
        ? String(body?.preferredMethod || 'auto')
        : 'auto';
      previewRemoteCfg = {
        publicUrl: rawUrl.replace(/\/+$/, ''),
        preferredMethod: method,
        proxyEnabled: body?.proxyEnabled !== false,
      };
      return sendJSON(req, res, 200, previewRemoteCfg);
    }

    if (p === '/api/remote/tailscale' && req.method === 'POST') {
      return sendJSON(req, res, 503, {
        error: 'Mode Preview Windows: kontrol Tailscale memerlukan kidea-helper di Linux.',
      });
    }

    if (p === '/api/remote/qr' && req.method === 'GET') {
      const st = buildPreviewRemoteStatus();
      const allowed = new Set([
        st.recommendedMobileUrl,
        ...(st.lanUrls || []).map((u) => u.url),
        ...(previewRemoteCfg.publicUrl ? [previewRemoteCfg.publicUrl] : []),
        `http://${req.headers.host || `localhost:${PORT}`}`,
      ]);
      const target = (urlObj.searchParams.get('url') || st.recommendedMobileUrl).trim();
      if (!allowed.has(target)) {
        return sendJSON(req, res, 400, { error: 'URL QR tidak termasuk alamat server yang diizinkan.' });
      }
      const safeLabel = target.replace(/[&<>"]/g, '');
      const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 180 180" width="180" height="180"><rect width="180" height="180" fill="#ffffff"/><rect x="14" y="14" width="38" height="38" fill="none" stroke="#0b111e" stroke-width="6"/><rect x="26" y="26" width="14" height="14" fill="#0b111e"/><rect x="128" y="14" width="38" height="38" fill="none" stroke="#0b111e" stroke-width="6"/><rect x="140" y="26" width="14" height="14" fill="#0b111e"/><rect x="14" y="128" width="38" height="38" fill="none" stroke="#0b111e" stroke-width="6"/><rect x="26" y="140" width="14" height="14" fill="#0b111e"/><rect x="68" y="24" width="14" height="14" fill="#0b111e"/><rect x="92" y="24" width="20" height="12" fill="#0b111e"/><rect x="68" y="54" width="44" height="14" fill="#0b111e"/><rect x="24" y="74" width="32" height="14" fill="#0b111e"/><rect x="72" y="78" width="36" height="24" fill="#0084ff" rx="4"/><rect x="122" y="74" width="38" height="14" fill="#0b111e"/><rect x="68" y="116" width="22" height="18" fill="#0b111e"/><rect x="102" y="114" width="52" height="14" fill="#0b111e"/><rect x="68" y="144" width="42" height="14" fill="#0b111e"/><rect x="124" y="140" width="36" height="18" fill="#0b111e"/><title>${safeLabel}</title></svg>`;
      res.writeHead(200, { 'Content-Type': 'image/svg+xml', 'Cache-Control': 'no-store' });
      return res.end(svg);
    }

    if (p.startsWith('/app-proxy/')) {
      return sendJSON(req, res, 503, {
        error: 'Mode Preview Windows: reverse proxy aplikasi berjalan di daemon Linux kidead.',
      });
    }

    if (p === '/api/setup/state') {
      if (getCurrentUser(req)?.role !== 'admin') {
        return sendJSON(req, res, 403, { error: 'Akses setup memerlukan akun administrator.' });
      }
      if (req.method === 'GET') {
        return sendJSON(req, res, 200, { state: persistedSetupState });
      }
      if (req.method === 'POST') {
        const body = await readBody(req);
        const nextState = body && typeof body === 'object' && !Array.isArray(body) && body.state ? body.state : body;
        if (!nextState || typeof nextState !== 'object' || Array.isArray(nextState)) {
          return sendJSON(req, res, 400, { error: 'Format status setup tidak valid.' });
        }
        persistedSetupState = nextState;
        savePersistedSetupState(persistedSetupState);
        return sendJSON(req, res, 200, { ok: true });
      }
      return sendJSON(req, res, 405, { error: 'GET or POST required' });
    }

    if (p === '/api/apps') {
      return sendJSON(req, res, 200, {
        dockerAvailable,
        hostArch: HOST_ARCH,
        appDataDir: APP_DATA_DIR,
        store: previewCatalog.getStatus(),
        apps: appsList.filter((app) => app.archCompatible || app.installed),
      });
    }

    if (p === '/api/appstore/status') {
      if (req.method !== 'GET') return sendJSON(req, res, 405, { error: 'GET required' });
      return sendJSON(req, res, 200, previewCatalog.getStatus());
    }

    if (p === '/api/appstore/sync') {
      if (req.method !== 'POST') return sendJSON(req, res, 405, { error: 'POST required' });
      let force = urlObj.searchParams.get('force') === '1' || urlObj.searchParams.get('force') === 'true';
      try {
        const b = await readBody(req);
        if (b?.force) force = true;
      } catch {}
      try {
        const store = await previewCatalog.sync(force);
        rebuildAppsList();
        return sendJSON(req, res, 200, { ok: true, store, appCount: store.appCount });
      } catch (err) {
        return sendJSON(req, res, 502, {
          ok: false,
          error: err instanceof Error ? err.message : String(err),
          store: previewCatalog.getStatus(),
        });
      }
    }

    if (p === '/api/apps/action' && req.method === 'POST') {
      const { id, action, deleteData = false } = await readBody(req);
      const idx = appsList.findIndex((a) => a.id === id);
      if (idx < 0) return sendJSON(req, res, 404, { error: 'App not found' });
      const app = appsList[idx];
      const now = new Date().toTimeString().slice(0, 8);
      if (!app.archCompatible && (action === 'install' || action === 'update' || (!app.installed && ['start', 'restart'].includes(action)))) {
        return sendJSON(req, res, 400, unsupportedArchitecture(id));
      }
      if (action === 'install') { app.installed = true; app.status = 'running'; app.recentLogs.push(`[${now}] Installed & started on :${app.port}`); }
      else if (action === 'update') { app.status = 'running'; app.recentLogs.push(`[${now}] Updated image & recreated container`); }
      else if (action === 'start') { app.status = 'running'; app.recentLogs.push(`[${now}] Started service`); }
      else if (action === 'stop') { app.status = 'stopped'; app.recentLogs.push(`[${now}] Stopped gracefully`); }
      else if (action === 'restart') { app.status = 'running'; app.recentLogs.push(`[${now}] Restarted cleanly`); }
      else if (action === 'uninstall') {
        if (deleteData === true) {
          const target = safeAppDataPath(APP_DATA_DIR, id);
          fs.rmSync(target, { recursive: true, force: true });
        }
        app.installed = false;
        app.status = 'available';
        app.recentLogs = [];
        if (app.custom || deleteData === true) appsList.splice(idx, 1);
      }
      app.updatedAt = now;
      saveApps();
      addLog('INFO', 'app-store', `${action} -> ${app.name}`);
      return sendJSON(req, res, 200, app);
    }

    if (p === '/api/apps/compose' && req.method === 'POST') {
      const { id, composeYaml, redeploy = false } = await readBody(req);
      const idx = appsList.findIndex((a) => a.id === id);
      if (idx < 0) return sendJSON(req, res, 404, { error: 'App not found' });
      const app = appsList[idx];
      app.composeYaml = composeYaml ?? app.composeYaml;
      app.composeModified = true;
      try {
        const parsed = parseComposeManifest(app.composeYaml, app.id, HOST_ARCH, APP_DATA_DIR, null);
        if (parsed.port > 0) app.port = parsed.port;
        if (parsed.image) app.image = parsed.image;
        app.portMappings = parsed.portMappings;
        app.volumeMappings = parsed.volumeMappings;
        app.envVars = parsed.envVars;
      } catch {}
      app.updatedAt = new Date().toTimeString().slice(0, 8);
      appsList[idx] = enrichAppItem(app, HOST_ARCH, APP_DATA_DIR);
      saveApps();
      addLog('INFO', 'app-store', `Updated docker-compose.yml for ${app.name}`);
      if (redeploy && appsList[idx].installed) {
        if (!appsList[idx].archCompatible) return sendJSON(req, res, 400, unsupportedArchitecture(id));
        const snap = previewJobs.startJob(app.id, 'install');
        previewJobs.publish(snap.jobId, { phase: 'done', percent: 100, resolvedPort: appsList[idx].port, message: 'Konfigurasi Compose diterapkan.', status: 'done', app: appsList[idx] });
        return sendJSON(req, res, 200, { app: appsList[idx], jobId: snap.jobId });
      }
      return sendJSON(req, res, 200, appsList[idx]);
    }

    if (p === '/api/apps/logs') {
      const id = urlObj.searchParams.get('id');
      const app = appsList.find((a) => a.id === id);
      if (!app) return sendJSON(req, res, 404, { error: 'App not found' });
      return sendJSON(req, res, 200, { id, logs: app.recentLogs });
    }

    if (p === '/api/apps/logs/stream') {
      const id = urlObj.searchParams.get('id');
      const app = appsList.find((a) => a.id === id);
      if (!app) return sendJSON(req, res, 404, { error: 'App not found' });
      res.writeHead(200, {
        'Content-Type': 'text/event-stream',
        'Cache-Control': 'no-cache',
        Connection: 'keep-alive',
        'X-Accel-Buffering': 'no',
      });
      for (const line of app.recentLogs || []) {
        res.write(`event: log\ndata: ${JSON.stringify({ id, line })}\n\n`);
      }
      const hb = setInterval(() => {
        if (!res.destroyed) res.write(': heartbeat\n\n');
      }, 15000);
      req.on('close', () => clearInterval(hb));
      return;
    }

    if (p === '/api/appstore/preflight' && req.method === 'POST') {
      const body = await readBody(req);
      const found = appsList.find((a) => a.id === body?.id);
      const rawYaml = String(body?.composeYaml || found?.composeYaml || '').trim();
      if (!rawYaml) return sendJSON(req, res, 404, { error: `app not found: ${body?.id || ''}` });
      let parsed;
      try {
        parsed = parseComposeManifest(rawYaml, body?.id || found?.id || '', HOST_ARCH, APP_DATA_DIR, null);
      } catch (err) {
        return sendJSON(req, res, 400, { error: err instanceof Error ? err.message : String(err) });
      }
      const conflicts = await checkPortConflicts(parsed.portMappings, appsList, parsed.id);
      const vols = (parsed.volumeMappings || []).map((v) => ({
        ...v,
        hostPath: normalizeHostVolumePath(v.hostPath, parsed.id, APP_DATA_DIR).resolved,
      }));
      return sendJSON(req, res, 200, {
        appId: parsed.id,
        hostArch: HOST_ARCH,
        archCompatible: parsed.archCompatible && found?.archCompatible !== false,
        dockerAvailable,
        appDataPath: path.join(APP_DATA_DIR, parsed.id),
        ports: parsed.portMappings,
        conflicts,
        volumes: vols,
        defaultEnv: resolveSystemEnv(parsed.id, APP_DATA_DIR),
        envVars: parsed.envVars,
      });
    }

    if (p === '/api/appstore/install' && req.method === 'POST') {
      const body = await readBody(req);
      const idx = appsList.findIndex((a) => a.id === body?.id);
      if (idx < 0) return sendJSON(req, res, 404, { error: `app not found: ${body?.id || ''}` });
      const target = appsList[idx];
      const rawYaml = String(body?.composeYaml || target.composeYaml || '');
      const parsedPre = parseComposeManifest(rawYaml, target.id, HOST_ARCH, APP_DATA_DIR, null);
      if (!target.archCompatible || !parsedPre.archCompatible) {
        return sendJSON(req, res, 400, unsupportedArchitecture(target.id));
      }
      const conflicts = await checkPortConflicts(parsedPre.portMappings, appsList, target.id);
      const portRemap = {};
      if (conflicts.length > 0) {
        if (!body?.autoResolvePorts) {
          const c = conflicts[0];
          return sendJSON(req, res, 409, {
            error: `port conflict detected: port ${c.port}/${c.protocol} is in use by ${c.conflictWith} (suggested :${c.suggestedPort})`,
          });
        }
        for (const c of conflicts) {
          if (c.suggestedPort > 0) portRemap[c.port] = c.suggestedPort;
        }
      }

      const rewritten = rewriteComposePortsAndVolumes(rawYaml, target.id, APP_DATA_DIR, {
        portRemap,
        portOverrides: body?.portOverrides || [],
        volOverrides: body?.volOverrides || [],
      });
      const resolvedPort = rewritten.resolvedPort || target.port;
      target.composeYaml = rewritten.composeYaml;
      target.port = resolvedPort;
      if (Object.keys(portRemap).length > 0 || body?.portOverrides?.length || body?.volOverrides?.length || body?.composeYaml) {
        target.composeModified = true;
      }

      const snap = previewJobs.startJob(target.id, 'install');
      previewJobs.publish(snap.jobId, {
        phase: 'preflight',
        percent: 10,
        resolvedPort,
        message: `Menyiapkan konfigurasi ${target.name} (port :${resolvedPort})`,
      });

      setTimeout(() => {
        for (const d of rewritten.dirsToCreate) fs.mkdirSync(d, { recursive: true });
        previewJobs.publish(snap.jobId, {
          phase: 'prepare-dirs',
          percent: 25,
          resolvedPort,
          message: `Direktori AppData siap di ${path.join(APP_DATA_DIR, target.id)}`,
        });
      }, 60);
      setTimeout(() => {
        previewJobs.publish(snap.jobId, {
          phase: 'pull',
          percent: 60,
          resolvedPort,
          message: `Mengunduh image ${target.image}...`,
          line: dockerAvailable ? `Pulling ${target.image}` : `[Preview Runtime] Simulasi pull image ${target.image}`,
        });
      }, 160);
      setTimeout(() => {
        const now = new Date().toTimeString().slice(0, 8);
        target.installed = true;
        target.status = 'running';
        target.updatedAt = now;
        target.recentLogs.push(`[${now}] ${dockerAvailable ? 'Started container' : 'Simulasi install'} on :${resolvedPort}`);
        appsList[idx] = enrichAppItem(target, HOST_ARCH, APP_DATA_DIR);
        saveApps();
        addLog('INFO', 'app-store', `install -> ${target.name} (:${resolvedPort})`);
        previewJobs.publish(snap.jobId, {
          phase: 'done',
          percent: 100,
          resolvedPort,
          status: 'done',
          message: `${target.name} siap pada port :${resolvedPort}`,
          app: appsList[idx],
        });
      }, 300);

      return sendJSON(req, res, 202, { ok: true, jobId: snap.jobId, appId: target.id, resolvedPort });
    }

    if (p === '/api/appstore/update' && req.method === 'POST') {
      const body = await readBody(req);
      const idx = appsList.findIndex((a) => a.id === body?.id);
      if (idx < 0 || !appsList[idx].installed) return sendJSON(req, res, 400, { error: 'installed app not found' });
      const target = appsList[idx];
      if (!target.archCompatible) return sendJSON(req, res, 400, unsupportedArchitecture(target.id));
      const snap = previewJobs.startJob(target.id, 'update');
      previewJobs.publish(snap.jobId, { phase: 'pull', percent: 35, resolvedPort: target.port, message: `Memeriksa pembaruan ${target.name}...` });
      setTimeout(() => {
        const now = new Date().toTimeString().slice(0, 8);
        target.status = 'running';
        target.updatedAt = now;
        target.recentLogs.push(`[${now}] Updated container image cleanly`);
        appsList[idx] = enrichAppItem(target, HOST_ARCH, APP_DATA_DIR);
        saveApps();
        previewJobs.publish(snap.jobId, { phase: 'done', percent: 100, resolvedPort: target.port, status: 'done', message: `${target.name} berhasil diperbarui`, app: appsList[idx] });
      }, 200);
      return sendJSON(req, res, 202, { ok: true, jobId: snap.jobId, appId: target.id });
    }

    if (p === '/api/appstore/healthcheck' && req.method === 'POST') {
      const body = await readBody(req);
      const found = appsList.find((a) => a.id === body?.id && a.installed);
      if (!found) return sendJSON(req, res, 400, { error: 'installed app not found' });
      const healthy = found.status === 'running';
      return sendJSON(req, res, 200, {
        appId: found.id,
        healthy,
        protocol: found.scheme || 'http',
        target: `http://127.0.0.1:${found.port || 8080}${found.indexPath || '/'}`,
        statusCode: healthy ? 200 : 503,
        latencyMs: healthy ? 4 : 0,
        checkedAt: new Date().toTimeString().slice(0, 8),
        message: healthy ? 'Layanan sehat — HTTP 200 (mode preview)' : 'Kontainer sedang berhenti (mode preview)',
      });
    }

    if (p === '/api/appstore/uninstall' && req.method === 'POST') {
      const body = await readBody(req);
      const deleteData = body?.deleteData === true;
      const idx = appsList.findIndex((a) => a.id === body?.id);
      if (idx < 0) return sendJSON(req, res, 404, { error: `app not found: ${body?.id || ''}` });
      const target = appsList[idx];
      if (deleteData) {
        const safeDir = safeAppDataPath(APP_DATA_DIR, target.id);
        fs.rmSync(safeDir, { recursive: true, force: true });
      }
      const snap = previewJobs.startJob(target.id, 'uninstall');
      target.installed = false;
      target.status = 'available';
      target.recentLogs = [];
      target.updatedAt = new Date().toTimeString().slice(0, 8);
      if (target.custom || deleteData) appsList.splice(idx, 1);
      saveApps();
      previewJobs.publish(snap.jobId, {
        phase: 'done',
        percent: 100,
        status: 'done',
        message: deleteData ? `${target.name} dan AppData dihapus` : `${target.name} di-uninstall (AppData dipertahankan)`,
        app: target,
      });
      return sendJSON(req, res, 202, { ok: true, jobId: snap.jobId, appId: target.id, deleteData });
    }

    if (p === '/api/appstore/custom' && req.method === 'POST') {
      const body = await readBody(req);
      let validated;
      try {
        validated = validateCustomApp(body, appsList, HOST_ARCH, APP_DATA_DIR);
      } catch (err) {
        return sendJSON(req, res, err.status || 400, { error: err instanceof Error ? err.message : String(err) });
      }
      const item = validated.item;
      if (!item.archCompatible) return sendJSON(req, res, 400, unsupportedArchitecture(item.id));
      const conflicts = await checkPortConflicts(item.portMappings, appsList, item.id);
      const portRemap = {};
      if (conflicts.length > 0) {
        if (!body?.autoResolvePorts) {
          const c = conflicts[0];
          return sendJSON(req, res, 409, {
            error: `port conflict detected: port ${c.port}/${c.protocol} is in use by ${c.conflictWith} (suggested :${c.suggestedPort})`,
          });
        }
        for (const c of conflicts) {
          if (c.suggestedPort > 0) portRemap[c.port] = c.suggestedPort;
        }
      }

      const rewritten = rewriteComposePortsAndVolumes(validated.composeYaml, item.id, APP_DATA_DIR, { portRemap });
      item.composeYaml = rewritten.composeYaml;
      item.port = rewritten.resolvedPort || item.port;
      item.installed = false;

      const existingIdx = appsList.findIndex((a) => a.id === item.id);
      if (existingIdx >= 0) appsList[existingIdx] = item;
      else appsList.push(item);
      saveApps();

      const snap = previewJobs.startJob(item.id, 'install');
      previewJobs.publish(snap.jobId, { phase: 'preflight', percent: 15, resolvedPort: item.port, message: `Validasi aplikasi kustom ${item.name} selesai` });
      setTimeout(() => {
        for (const d of rewritten.dirsToCreate) fs.mkdirSync(d, { recursive: true });
        item.installed = true;
        item.status = 'running';
        item.updatedAt = new Date().toTimeString().slice(0, 8);
        item.recentLogs.push(`[${item.updatedAt}] Custom container deployed on :${item.port}`);
        saveApps();
        previewJobs.publish(snap.jobId, { phase: 'done', percent: 100, resolvedPort: item.port, status: 'done', message: `${item.name} berhasil dipasang`, app: item });
      }, 200);

      return sendJSON(req, res, 202, { ok: true, jobId: snap.jobId, app: item, resolvedPort: item.port });
    }

    if (p === '/api/appstore/jobs') {
      return sendJSON(req, res, 200, { jobs: previewJobs.list() });
    }

    const jobStreamMatch = /^\/api\/appstore\/jobs\/([^/]+)\/stream$/.exec(p);
    if (jobStreamMatch) {
      const jobId = decodeURIComponent(jobStreamMatch[1]);
      let hb = null;
      const sub = previewJobs.subscribe(jobId, (ev, terminal) => {
        if (res.destroyed) return;
        res.write(`event: progress\ndata: ${JSON.stringify(ev)}\n\n`);
        if (terminal) {
          if (hb) clearInterval(hb);
          sub?.unsubscribe();
          res.end();
        }
      });
      if (!sub) {
        return sendJSON(req, res, 404, { error: 'job not found' });
      }
      res.writeHead(200, {
        'Content-Type': 'text/event-stream',
        'Cache-Control': 'no-cache',
        Connection: 'keep-alive',
        'X-Accel-Buffering': 'no',
      });
      for (const ev of sub.history) {
        res.write(`event: progress\ndata: ${JSON.stringify(ev)}\n\n`);
      }
      if (sub.done) {
        return res.end();
      }
      hb = setInterval(() => {
        if (!res.destroyed) res.write(': heartbeat\n\n');
      }, 12000);
      req.on('close', () => {
        if (hb) clearInterval(hb);
        sub.unsubscribe();
      });
      return;
    }

    if (p === '/api/fleet/settings') {
      if (req.method === 'GET') {
        return sendJSON(req, res, 200, {
          heartbeatIntervalSec: fleetState.heartbeatIntervalSec || 15,
          offlineAfterSec: fleetState.offlineAfterSec || 45,
        });
      }
      if (req.method === 'POST' || req.method === 'PATCH') {
        const b = await readBody(req);
        const hb = Number(b.heartbeatIntervalSec);
        const off = Number(b.offlineAfterSec);
        if (!Number.isFinite(hb) || hb < 5 || hb > 300) {
          return sendJSON(req, res, 400, { error: 'interval heartbeat harus 5-300 detik' });
        }
        if (!Number.isFinite(off) || off < hb * 2 || off > 1800) {
          return sendJSON(req, res, 400, { error: 'batas offline minimal 2x interval heartbeat' });
        }
        fleetState.heartbeatIntervalSec = Math.round(hb);
        fleetState.offlineAfterSec = Math.round(off);
        pushFleetEvent('updated', '', 'KIDEA Hub', `Interval heartbeat ${fleetState.heartbeatIntervalSec} dtk, offline ${fleetState.offlineAfterSec} dtk`);
        saveFleet();
        return sendJSON(req, res, 200, {
          ok: true,
          heartbeatIntervalSec: fleetState.heartbeatIntervalSec,
          offlineAfterSec: fleetState.offlineAfterSec,
        });
      }
    }

    if (p === '/api/fleet/nodes/revoke' && req.method === 'POST') {
      const id = urlObj.searchParams.get('id');
      const rec = fleetState.remotes.find((n) => n.id === id);
      if (!rec) return sendJSON(req, res, 400, { error: 'node tidak ditemukan' });
      delete rec.agentTokenHash;
      rec.tokenHint = '';
      rec.agentConnected = false;
      rec.status = 'pending';
      rec.lastHeartbeatAt = null;
      rec.lastSeen = 'Token dicabut — menunggu daftar ulang';
      pushFleetEvent('revoked', rec.id, rec.name, `Token agen node '${rec.name}' dicabut`);
      saveFleet();
      return sendJSON(req, res, 200, evaluateFleetRemote(rec));
    }

    if (p === '/api/fleet/nodes/ping' && req.method === 'POST') {
      const id = urlObj.searchParams.get('id');
      if (id === 'node-local-hub') {
        return sendJSON(req, res, 200, {
          nodeId: id,
          nodeName: 'Hub Lokal',
          ipAddress: '127.0.0.1',
          reachable: true,
          port: PORT,
          latencyMs: 0,
          message: 'Hub lokal aktif dan merespons (0 ms)',
        });
      }
      const rec = fleetState.remotes.find((n) => n.id === id);
      if (!rec) return sendJSON(req, res, 400, { error: 'node tidak ditemukan' });
      const evald = evaluateFleetRemote(rec);
      return sendJSON(req, res, 200, {
        nodeId: rec.id,
        nodeName: rec.name,
        ipAddress: rec.ipAddress,
        reachable: evald.agentConnected,
        port: 8088,
        latencyMs: evald.latencyMs ?? 1,
        message: evald.agentConnected
          ? `Node ${rec.name} (${rec.ipAddress}) aktif (preview)`
          : `Node ${rec.name} (${rec.ipAddress}) belum merespons (preview)`,
      });
    }

    if (p === '/api/fleet/events' && req.method === 'GET') {
      return sendJSON(req, res, 200, { events: fleetState.events });
    }

    if (p === '/api/fleet/token/rotate' && req.method === 'POST') {
      fleetState.token = 'kidea_hub_' + crypto.randomBytes(20).toString('hex');
      pushFleetEvent('rotated', '', 'KIDEA Hub', 'Token pendaftaran Hub dirotasi');
      saveFleet();
      addLog('WARN', 'fleet-hub', 'Token pendaftaran KIDEA Fleet Hub telah dirotasi oleh admin');
      const hub = `http://${req.headers.host}`;
      const cmds = buildFleetEnrollCommands(hub);
      return sendJSON(req, res, 200, {
        ok: true,
        enrollCommand: cmds.linux,
        enrollCommands: cmds,
      });
    }

    if (p === '/api/fleet/nodes') {
      if (req.method === 'GET') {
        const hub = `http://${req.headers.host}`;
        const nodes = getFleetNodes(getMetrics());
        const cmds = buildFleetEnrollCommands(hub);
        return sendJSON(req, res, 200, {
          nodes,
          summary: summarizeFleetNodes(nodes),
          events: fleetState.events,
          enrollCommand: cmds.linux,
          enrollCommands: cmds,
          heartbeatIntervalSec: fleetState.heartbeatIntervalSec || 15,
          offlineAfterSec: fleetState.offlineAfterSec || 45,
        });
      }
      if (req.method === 'POST') {
        const b = await readBody(req);
        const node = {
          id: `node-${Date.now()}`,
          name: b.name || 'remote-node',
          clientOrg: b.clientOrg || 'KIDEA Fleet',
          role: b.role || 'Client Node',
          ipAddress: b.ipAddress || '10.24.0.99',
          os: 'KIDEA Agent (Menunggu Koneksi)',
          status: 'pending',
          cpuPercent: null,
          memPercent: null,
          diskPercent: null,
          containers: null,
          latencyMs: null,
          isLocal: false,
          agentConnected: false,
          lastSeen: 'Menunggu handshake agen',
          region: b.region || 'Custom Network',
        };
        fleetState.remotes.push(node);
        pushFleetEvent('updated', node.id, node.name, `Node '${node.name}' didaftarkan secara manual`);
        saveFleet();
        addLog('INFO', 'fleet-hub', `Registered server node ${node.name} (${node.clientOrg})`);
        return sendJSON(req, res, 200, node);
      }
      if (req.method === 'PATCH') {
        const b = await readBody(req);
        const rec = fleetState.remotes.find((n) => n.id === b.id);
        if (!rec) return sendJSON(req, res, 400, { error: 'node tidak ditemukan' });
        if (b.name) rec.name = String(b.name).trim();
        if (b.clientOrg) rec.clientOrg = String(b.clientOrg).trim();
        if (b.role) rec.role = String(b.role).trim();
        if (b.ipAddress) rec.ipAddress = String(b.ipAddress).trim();
        if (b.region) rec.region = String(b.region).trim();
        pushFleetEvent('updated', rec.id, rec.name, `Metadata node '${rec.name}' diperbarui`);
        saveFleet();
        return sendJSON(req, res, 200, evaluateFleetRemote(rec));
      }
      if (req.method === 'DELETE') {
        const id = urlObj.searchParams.get('id');
        fleetState.remotes = fleetState.remotes.filter((n) => n.id !== id);
        pushFleetEvent('removed', id || '', id || '', `Node ${id} dihapus`);
        saveFleet();
        addLog('WARN', 'fleet-hub', `Removed fleet node ${id}`);
        return sendJSON(req, res, 200, { ok: true });
      }
    }

    if (p === '/api/ai/config') {
      if (req.method === 'POST') {
        const b = await readBody(req);
        if (b.provider) aiCfg.provider = b.provider;
        if (b.model) aiCfg.model = b.model;
        if (b.ollamaUrl) aiCfg.ollamaUrl = b.ollamaUrl;
        if (b.openaiUrl) aiCfg.openaiUrl = b.openaiUrl;
        if (b.apiKey && !String(b.apiKey).startsWith('••••')) aiCfg.apiKey = b.apiKey;
        saveAiCfg();
      }
      return sendJSON(req, res, 200, {
        ...aiCfg,
        hasApiKey: Boolean(aiCfg.apiKey),
        apiKey: aiCfg.apiKey ? '••••••••' : '',
      });
    }

    if (p === '/api/ai/diagnose') return sendJSON(req, res, 200, buildDiagnosis());

    if (p === '/api/ai/chat' && req.method === 'POST') {
      const { question = '' } = await readBody(req);
      return sendJSON(req, res, 200, await handleAIChat(question));
    }

    if (p === '/api/ai/remediate' && req.method === 'POST') {
      const { actionId } = await readBody(req);
      if (actionId === 'restart_stopped_apps') {
        let count = 0;
        for (const a of appsList) {
          if (a.installed && a.status !== 'running') {
            a.status = 'running';
            a.recentLogs.push(`[${new Date().toTimeString().slice(0, 8)}] Auto-recovered by KIDEA Diagnostics`);
            count++;
          }
        }
        saveApps();
        addLog('INFO', 'kidea-ai', `Recovered ${count} stopped service(s)`);
        return sendJSON(req, res, 200, { ok: true, message: `Started ${count} stopped service(s).` });
      }
      if (actionId === 'optimize_memory') {
        addLog('INFO', 'kidea-ai', 'Applied low-memory profile');
        return sendJSON(req, res, 200, { ok: true, message: 'Low-memory profile applied.' });
      }
      if (actionId === 'clean_cache') {
        addLog('INFO', 'kidea-ai', 'Cleaned temporary cache buffers');
        return sendJSON(req, res, 200, { ok: true, message: 'Temporary cache buffers cleaned.' });
      }
      return sendJSON(req, res, 400, { error: 'Unknown action' });
    }

    if (p.startsWith('/api/')) {
      return sendJSON(req, res, 404, { error: 'API endpoint not found' });
    }
    const absWeb = path.resolve(WEB_DIST);
    const reqFile = path.posix.normalize(p === '/' ? '/index.html' : p);
    let filePath = path.resolve(absWeb, reqFile.replace(/^\/+/, ''));
    if (filePath !== absWeb && !filePath.startsWith(absWeb + path.sep)) {
      filePath = path.join(absWeb, 'index.html');
    }
    if (!fs.existsSync(filePath) || fs.statSync(filePath).isDirectory()) {
      filePath = path.join(absWeb, 'index.html');
    }
    if (fs.existsSync(filePath)) {
      const ext = path.extname(filePath).toLowerCase();
      res.writeHead(200, { 'Content-Type': MIME[ext] || 'application/octet-stream' });
      return fs.createReadStream(filePath).pipe(res);
    }
    res.writeHead(200, { 'Content-Type': 'text/html' });
    res.end('<h1>KIDEA Server API Running</h1><p>Run npm run build in web/ to build KIDEA Control UI.</p>');
  } catch (err) {
    if (res.destroyed || res.headersSent) return res.destroy();
    if (err.status) return sendJSON(req, res, err.status, { error: err.message });
    if (err.code === 'ENOENT') return sendJSON(req, res, 404, { error: 'Berkas atau folder tidak ditemukan.' });
    if (err.code === 'ENOSPC') return sendJSON(req, res, 507, { error: 'Ruang penyimpanan tidak cukup.' });
    sendJSON(req, res, 500, { error: String(err.message || err) });
  }
});

server.listen(PORT, '127.0.0.1', () => {
  console.log('============================================================');
  console.log('  KIDEA Control — Preview Runtime v0.3.0');
  console.log(`  Web UI & API  : http://localhost:${server.address().port}`);
  console.log(`  Storage Root  : ${NAS_ROOT}`);
  console.log('============================================================');
});

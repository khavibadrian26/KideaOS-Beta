import fs from 'node:fs';
import net from 'node:net';
import dgram from 'node:dgram';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import zlib from 'node:zlib';

export const OFFICIAL_STORE_ID = 'kidea-official';
export const OFFICIAL_STORE_NAME = 'Kidea Official Store';

const PRIMARY_EXT_KEY = 'x-kidea';
const LEGACY_EXT_KEY = 'x-casaos';
const DEFAULT_CACHE_TTL_MS = 6 * 60 * 60 * 1000;
const MAX_ARCHIVE_BYTES = 64 * 1024 * 1024;

export function normalizeArch(arch = '') {
  const v = String(arch || '').toLowerCase().trim();
  if (v === 'amd64' || v === 'x86_64' || v === 'x64' || v === 'linux/amd64') return 'amd64';
  if (v === 'arm64' || v === 'aarch64' || v.startsWith('armv8') || v === 'linux/arm64' || v === 'linux/arm64/v8') return 'arm64';
  if (v === 'arm' || v === 'armhf' || v.startsWith('armv7') || v.startsWith('armv6') || v === 'linux/arm/v7') return 'arm';
  if (v === '386' || v === 'i386' || v === 'i686' || v === 'x86' || v === 'ia32' || v === 'linux/386') return '386';
  if (v === 'all' || v === 'any') return v;
  return v;
}

export function getHostArch() {
  return normalizeArch(process.arch);
}

export function normalizeArchList(archs) {
  if (!Array.isArray(archs) || archs.length === 0) return ['amd64', 'arm64'];
  const out = [];
  const seen = new Set();
  for (const raw of archs) {
    const norm = normalizeArch(raw);
    if (norm && !seen.has(norm)) {
      seen.add(norm);
      out.push(norm);
    }
  }
  return out.length > 0 ? out : ['amd64', 'arm64'];
}

export function isArchCompatible(supported, hostArch = getHostArch()) {
  const host = normalizeArch(hostArch);
  const list = normalizeArchList(supported);
  return list.some((a) => a === 'all' || a === 'any' || a === host);
}

export function resolveAppDataDir(dataDir) {
  const override = String(process.env.KIDEA_APPDATA_DIR || '').trim();
  if (override) return path.resolve(override);
  if (process.platform === 'linux') {
    const linuxDefault = '/DATA/AppData';
    try {
      if (fs.existsSync('/DATA') && fs.statSync('/DATA').isDirectory()) {
        fs.mkdirSync(linuxDefault, { recursive: true });
        fs.accessSync(linuxDefault, fs.constants.W_OK);
        return linuxDefault;
      }
    } catch {
      // fall through to dataDir/appdata
    }
  }
  return path.join(path.resolve(dataDir), 'appdata');
}

export function sanitizeAppId(raw = '') {
  const cleaned = String(raw || '')
    .toLowerCase()
    .trim()
    .replace(/[_\s.]+/g, '-')
    .replace(/[^a-z0-9-]/g, '')
    .replace(/-+/g, '-')
    .replace(/^-+|-+$/g, '');
  return cleaned.slice(0, 63).replace(/-+$/g, '');
}

// --- Lightweight indentation-based YAML subset parser for docker-compose.yml ---
function stripComment(line) {
  let inSingle = false;
  let inDouble = false;
  for (let i = 0; i < line.length; i++) {
    const ch = line[i];
    if (ch === "'" && !inDouble) inSingle = !inSingle;
    else if (ch === '"' && !inSingle && line[i - 1] !== '\\') inDouble = !inDouble;
    else if (ch === '#' && !inSingle && !inDouble && (i === 0 || /\s/.test(line[i - 1]))) {
      return line.slice(0, i);
    }
  }
  return line;
}

function parseScalar(raw) {
  const s = raw.trim();
  if (s === '' || s === 'null' || s === '~') return null;
  if (s === 'true') return true;
  if (s === 'false') return false;
  if (/^-?\d+$/.test(s)) return Number(s);
  if (
    (s.startsWith('"') && s.endsWith('"') && s.length >= 2) ||
    (s.startsWith("'") && s.endsWith("'") && s.length >= 2)
  ) {
    const inner = s.slice(1, -1);
    return s.startsWith('"') ? inner.replace(/\\"/g, '"').replace(/\\n/g, '\n') : inner;
  }
  if (s.startsWith('[') && s.endsWith(']')) {
    const inner = s.slice(1, -1).trim();
    if (!inner) return [];
    return inner.split(',').map((part) => parseScalar(part));
  }
  return s;
}

function splitKeyValue(text) {
  let inSingle = false;
  let inDouble = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === "'" && !inDouble) inSingle = !inSingle;
    else if (ch === '"' && !inSingle && text[i - 1] !== '\\') inDouble = !inDouble;
    else if (ch === ':' && !inSingle && !inDouble) {
      const next = text[i + 1];
      if (next === undefined || next === ' ' || next === '\t') {
        return [text.slice(0, i).trim().replace(/^["']|["']$/g, ''), text.slice(i + 1).trim()];
      }
    }
  }
  return null;
}

export function parseSimpleYaml(yamlText) {
  const rawLines = String(yamlText || '').split(/\r?\n/);
  const tokens = [];
  for (const raw of rawLines) {
    if (/^\s*$/.test(raw) || /^\s*#/.test(raw) || /^---\s*$/.test(raw)) continue;
    const indent = raw.match(/^\s*/)[0].length;
    const cleaned = stripComment(raw).trimEnd();
    const content = cleaned.trim();
    if (!content) continue;
    tokens.push({ indent, content, raw });
  }

  let idx = 0;
  function parseBlock(minIndent) {
    if (idx >= tokens.length) return {};
    if (tokens[idx].content.startsWith('- ') || tokens[idx].content === '-') {
      return parseSeq(tokens[idx].indent);
    }
    return parseMap(tokens[idx].indent);
  }

  function readBlockScalar(parentIndent, folded) {
    const parts = [];
    while (idx < tokens.length && tokens[idx].indent > parentIndent) {
      parts.push(tokens[idx].raw.slice(Math.min(tokens[idx].raw.length, parentIndent + 2)));
      idx++;
    }
    return parts.join(folded ? ' ' : '\n').trim();
  }

  function parseMap(mapIndent) {
    const obj = {};
    while (idx < tokens.length) {
      const tok = tokens[idx];
      if (tok.indent < mapIndent) break;
      if (tok.indent > mapIndent) {
        idx++;
        continue;
      }
      if (tok.content.startsWith('- ') || tok.content === '-') break;
      const kv = splitKeyValue(tok.content);
      if (!kv) {
        idx++;
        continue;
      }
      const [key, rest] = kv;
      idx++;
      if (rest === '|' || rest === '|-') {
        obj[key] = readBlockScalar(tok.indent, false);
      } else if (rest === '>' || rest === '>-') {
        obj[key] = readBlockScalar(tok.indent, true);
      } else if (rest === '') {
        if (idx < tokens.length && tokens[idx].indent > tok.indent) {
          obj[key] = parseBlock(tokens[idx].indent);
        } else if (
          idx < tokens.length &&
          tokens[idx].indent === tok.indent &&
          (tokens[idx].content.startsWith('- ') || tokens[idx].content === '-')
        ) {
          obj[key] = parseSeq(tokens[idx].indent);
        } else {
          obj[key] = {};
        }
      } else {
        obj[key] = parseScalar(rest);
      }
    }
    return obj;
  }

  function parseSeq(seqIndent) {
    const arr = [];
    while (idx < tokens.length) {
      const tok = tokens[idx];
      if (tok.indent < seqIndent) break;
      if (!tok.content.startsWith('- ') && tok.content !== '-') break;
      const afterDash = tok.content === '-' ? '' : tok.content.slice(2).trim();
      const itemIndent = tok.indent + 2;
      idx++;
      if (!afterDash) {
        if (idx < tokens.length && tokens[idx].indent > tok.indent) {
          arr.push(parseBlock(tokens[idx].indent));
        } else {
          arr.push(null);
        }
        continue;
      }
      const inlineKv = splitKeyValue(afterDash);
      if (inlineKv) {
        const [k, rest] = inlineKv;
        const itemObj = {};
        if (rest === '') {
          if (idx < tokens.length && tokens[idx].indent > itemIndent) {
            itemObj[k] = parseBlock(tokens[idx].indent);
          } else {
            itemObj[k] = null;
          }
        } else {
          itemObj[k] = parseScalar(rest);
        }
        if (idx < tokens.length && tokens[idx].indent === itemIndent && !tokens[idx].content.startsWith('- ')) {
          Object.assign(itemObj, parseMap(itemIndent));
        }
        arr.push(itemObj);
      } else {
        arr.push(parseScalar(afterDash));
      }
    }
    return arr;
  }

  const root = parseBlock(0);
  return root && typeof root === 'object' && !Array.isArray(root) ? root : {};
}

function asObj(v) {
  return v && typeof v === 'object' && !Array.isArray(v) ? v : null;
}

function extractExt(obj) {
  return asObj(obj?.[PRIMARY_EXT_KEY]) || asObj(obj?.[LEGACY_EXT_KEY]) || {};
}

function pickLocale(v) {
  if (v == null) return '';
  if (typeof v === 'string') return v.trim();
  const m = asObj(v);
  if (!m) return String(v).trim();
  for (const key of ['id_id', 'id_ID', 'id', 'en_us', 'en_US', 'en_gb', 'en_GB', 'en']) {
    if (typeof m[key] === 'string' && m[key].trim()) return m[key].trim();
  }
  for (const key of Object.keys(m).sort()) {
    if (typeof m[key] === 'string' && m[key].trim()) return m[key].trim();
  }
  return '';
}

function resolveAssetUrl(raw, ctx) {
  const val = String(raw || '').trim();
  if (!val) return '';
  const low = val.toLowerCase();
  if (low.startsWith('https://') || low.startsWith('http://')) return val;
  if (val.includes(':')) return '';
  if (!ctx?.owner || !ctx?.repo) return '';
  const branch = ctx.branch || 'main';
  const cleaned = val.replace(/^\.\//, '').replace(/^\/+/, '');
  const rel = cleaned.toLowerCase().startsWith('apps/')
    ? path.posix.normalize(cleaned)
    : path.posix.normalize(path.posix.join(ctx.manifestRelDir || '', cleaned));
  if (!rel || rel === '.' || rel.startsWith('..')) return '';
  return `https://cdn.jsdelivr.net/gh/${ctx.owner}/${ctx.repo}@${branch}/${rel}`;
}

export function guessIconAndAccent(id = '', category = '') {
  const lid = id.toLowerCase();
  const lcat = category.toLowerCase();
  if (lid.includes('nextcloud')) return ['cloud', '#0082C9'];
  if (lid.includes('jellyfin') || lid.includes('plex') || lid.includes('immich')) return ['film', '#3B82F6'];
  if (lid.includes('nginx') || lid.includes('traefik') || lid.includes('caddy')) return ['globe', '#10B981'];
  if (lid.includes('postgres') || lid.includes('mariadb') || lid.includes('mysql')) return ['database', '#336791'];
  if (lid.includes('uptime')) return ['activity', '#22C55E'];
  if (lid.includes('ollama')) return ['brain', '#F59E0B'];
  if (lid.includes('vaultwarden') || lid.includes('bitwarden')) return ['shield', '#175DDC'];
  if (lid.includes('n8n')) return ['workflow', '#FF6D5A'];
  if (lid.includes('gitea') || lid.includes('forgejo')) return ['git', '#609926'];
  if (lid.includes('wg-easy') || lid.includes('wireguard') || lid.includes('pihole') || lid.includes('adguard')) return ['lock', '#EF4444'];
  if (lcat.includes('media') || lcat.includes('photo')) return ['film', '#3B82F6'];
  if (lcat.includes('network') || lcat.includes('dns')) return ['globe', '#10B981'];
  if (lcat.includes('database')) return ['database', '#336791'];
  if (lcat.includes('security') || lcat.includes('backup')) return ['shield', '#175DDC'];
  if (lcat.includes('ai') || lcat.includes('automation')) return ['brain', '#F59E0B'];
  if (lcat.includes('cloud') || lcat.includes('storage')) return ['cloud', '#0082C9'];
  if (lcat.includes('developer') || lcat.includes('git')) return ['git', '#609926'];
  if (lcat.includes('observ') || lcat.includes('monitor')) return ['activity', '#22C55E'];
  return ['package', '#3B9EFF'];
}

function buildDescMap(list) {
  const out = {};
  if (!Array.isArray(list)) return out;
  for (const item of list) {
    const obj = asObj(item);
    if (!obj) continue;
    const key = String(obj.container || obj.target || '').trim();
    if (!key) continue;
    const desc = pickLocale(obj.description);
    if (desc) out[key] = desc;
  }
  return out;
}

function parsePorts(rawPorts, descMap) {
  if (!Array.isArray(rawPorts)) return [];
  const out = [];
  for (const entry of rawPorts) {
    if (typeof entry === 'string' || typeof entry === 'number') {
      const raw = String(entry).trim();
      const [spec, protoRaw] = raw.split('/');
      const protocol = (protoRaw || 'tcp').toLowerCase().trim();
      const parts = spec.split(':');
      let hostStr = '0';
      let containerStr = '';
      if (parts.length === 1) containerStr = parts[0];
      else if (parts.length === 2) [hostStr, containerStr] = parts;
      else [hostStr, containerStr] = [parts[parts.length - 2], parts[parts.length - 1]];
      const hostPort = Number.parseInt(String(hostStr).split('-')[0], 10);
      const containerPort = String(containerStr || '').trim();
      if (!containerPort) continue;
      out.push({
        hostPort: Number.isFinite(hostPort) ? hostPort : 0,
        containerPort,
        protocol,
        ...(descMap[containerPort] ? { description: descMap[containerPort] } : {}),
        raw,
      });
    } else {
      const obj = asObj(entry);
      if (!obj || !obj.target) continue;
      const containerPort = String(obj.target).trim();
      const hostPort = Number.parseInt(String(obj.published || 0), 10) || 0;
      const protocol = String(obj.protocol || 'tcp').toLowerCase();
      out.push({
        hostPort,
        containerPort,
        protocol,
        ...(descMap[containerPort] ? { description: descMap[containerPort] } : {}),
        raw: `${hostPort}:${containerPort}/${protocol}`,
      });
    }
  }
  return out;
}

function parseVolumes(rawVols, descMap) {
  if (!Array.isArray(rawVols)) return [];
  const out = [];
  for (const entry of rawVols) {
    if (typeof entry === 'string') {
      const raw = entry.trim();
      const parts = raw.split(':');
      if (parts.length === 1) {
        out.push({ hostPath: parts[0], containerPath: parts[0], mode: 'rw', raw });
        continue;
      }
      const last = parts[parts.length - 1].toLowerCase();
      let endIdx = parts.length;
      let mode = 'rw';
      if (parts.length >= 3 && ['ro', 'rw', 'z', 'cached', 'delegated'].includes(last)) {
        if (last === 'ro') mode = 'ro';
        endIdx = parts.length - 1;
      }
      if (endIdx < 2) continue;
      const containerPath = parts[endIdx - 1].trim();
      const hostPath = parts.slice(0, endIdx - 1).join(':').trim();
      if (!containerPath) continue;
      out.push({
        hostPath,
        containerPath,
        mode,
        ...(descMap[containerPath] ? { description: descMap[containerPath] } : {}),
        raw,
      });
    } else {
      const obj = asObj(entry);
      if (!obj || !obj.target) continue;
      const containerPath = String(obj.target).trim();
      const hostPath = String(obj.source || '').trim();
      const mode = obj.read_only === true ? 'ro' : 'rw';
      out.push({
        hostPath,
        containerPath,
        mode,
        ...(descMap[containerPath] ? { description: descMap[containerPath] } : {}),
        raw: hostPath ? `${hostPath}:${containerPath}` : containerPath,
      });
    }
  }
  return out;
}

function parseEnv(rawEnv, extEnvs, descMap) {
  const out = [];
  const seen = new Set();
  if (Array.isArray(rawEnv)) {
    for (const entry of rawEnv) {
      const line = String(entry || '').trim();
      if (!line) continue;
      const eq = line.indexOf('=');
      const key = (eq >= 0 ? line.slice(0, eq) : line).trim();
      const defaultValue = eq >= 0 ? line.slice(eq + 1).trim() : '';
      if (!key || seen.has(key)) continue;
      seen.add(key);
      out.push({ key, defaultValue, ...(descMap[key] ? { description: descMap[key] } : {}) });
    }
  } else {
    const obj = asObj(rawEnv);
    if (obj) {
      for (const key of Object.keys(obj).sort()) {
        if (seen.has(key)) continue;
        seen.add(key);
        out.push({
          key,
          defaultValue: obj[key] == null ? '' : String(obj[key]).trim(),
          ...(descMap[key] ? { description: descMap[key] } : {}),
        });
      }
    }
  }
  if (Array.isArray(extEnvs)) {
    for (const item of extEnvs) {
      const obj = asObj(item);
      const key = String(obj?.container || '').trim();
      if (!key || seen.has(key)) continue;
      seen.add(key);
      const desc = pickLocale(obj.description);
      out.push({ key, defaultValue: '', ...(desc ? { description: desc } : {}) });
    }
  }
  return out;
}

export function parseComposeManifest(rawYaml, fallbackId, hostArch, appDataDir, assetCtx) {
  const doc = parseSimpleYaml(rawYaml);
  const services = asObj(doc.services);
  if (!services || Object.keys(services).length === 0) {
    throw new Error('compose manifest missing services definition');
  }
  const ext = extractExt(doc);
  const svcNames = Object.keys(services).sort();
  const mainName = typeof ext.main === 'string' && services[ext.main] ? ext.main : svcNames[0];
  const mainSvc = asObj(services[mainName]) || {};

  const id = sanitizeAppId(fallbackId || doc.name || mainName);
  if (!id) throw new Error('unable to derive valid app id from manifest');

  const name =
    pickLocale(ext.title) ||
    (typeof doc.name === 'string' && doc.name.trim()) ||
    id.replace(/-/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  const description = pickLocale(ext.description) || pickLocale(ext.tagline) || 'Aplikasi kontainer Compose siap pakai untuk server KideaOS.';
  const tagline = pickLocale(ext.tagline) || description.split('\n')[0].slice(0, 120);
  const category = (typeof ext.category === 'string' && ext.category.trim()) || 'Utilities';
  const developer = String(ext.developer || ext.author || '').trim();
  const author = String(ext.author || developer).trim();
  const scheme = String(ext.scheme || '').toLowerCase() === 'https' ? 'https' : 'http';
  let indexPath = String(ext.index || '').trim();
  if (indexPath && !indexPath.startsWith('/')) indexPath = '/' + indexPath;
  const tipsObj = asObj(ext.tips);
  const tipsBeforeInstall = tipsObj ? pickLocale(tipsObj.before_install || tipsObj.custom) : pickLocale(ext.tips);

  const ordered = [mainName, ...svcNames.filter((n) => n !== mainName)];
  const portMappings = [];
  const volumeMappings = [];
  const envVars = [];
  const seenP = new Set();
  const seenV = new Set();
  const seenE = new Set();

  for (const sName of ordered) {
    const svc = asObj(services[sName]);
    if (!svc) continue;
    const svcExt = extractExt(svc);
    for (const pm of parsePorts(svc.ports, buildDescMap(svcExt.ports))) {
      const k = `${pm.hostPort}:${pm.containerPort}/${pm.protocol}`;
      if (!seenP.has(k)) {
        seenP.add(k);
        portMappings.push(pm);
      }
    }
    for (const vm of parseVolumes(svc.volumes, buildDescMap(svcExt.volumes))) {
      const k = `${vm.hostPath}->${vm.containerPath}`;
      if (!seenV.has(k)) {
        seenV.add(k);
        volumeMappings.push(vm);
      }
    }
    for (const ev of parseEnv(svc.environment, svcExt.envs, buildDescMap(svcExt.envs))) {
      if (!seenE.has(ev.key)) {
        seenE.add(ev.key);
        envVars.push(ev);
      }
    }
  }

  let port = Number.parseInt(String(ext.port_map || 0), 10) || 0;
  if (port <= 0) {
    port = portMappings.find((p) => p.hostPort > 0)?.hostPort || 0;
  }

  const archs = normalizeArchList(Array.isArray(ext.architectures) ? ext.architectures : undefined);
  const [icon, accent] = guessIconAndAccent(id, category);
  const rawScreens = Array.isArray(ext.screenshot_link)
    ? ext.screenshot_link
    : Array.isArray(ext.screenshots)
    ? ext.screenshots
    : [];
  const screenshots = rawScreens.map((s) => resolveAssetUrl(s, assetCtx)).filter(Boolean);

  return {
    id,
    name,
    category,
    tagline,
    description,
    beginnerTip: tipsBeforeInstall || '',
    icon,
    accent,
    image: String(mainSvc.image || '').trim(),
    port,
    ramEstimateMB: Number.parseInt(String(ext.ram_estimate_mb || 0), 10) || 128,
    installed: false,
    status: 'available',
    composeYaml: String(rawYaml),
    recentLogs: [],
    updatedAt: new Date().toTimeString().slice(0, 8),
    storeId: OFFICIAL_STORE_ID,
    trustTier: 'official',
    featured: ext.featured === true || ext.featured === 'true',
    ...(developer ? { developer } : {}),
    ...(author ? { author } : {}),
    ...(resolveAssetUrl(ext.icon, assetCtx) ? { iconUrl: resolveAssetUrl(ext.icon, assetCtx) } : {}),
    ...(resolveAssetUrl(ext.thumbnail, assetCtx) ? { thumbnailUrl: resolveAssetUrl(ext.thumbnail, assetCtx) } : {}),
    ...(screenshots.length ? { screenshots } : {}),
    scheme,
    ...(indexPath ? { indexPath } : {}),
    architectures: archs,
    archCompatible: isArchCompatible(archs, hostArch),
    ...(tipsBeforeInstall ? { tipsBeforeInstall } : {}),
    appDataPath: path.join(appDataDir, id),
    portMappings,
    volumeMappings,
    envVars,
  };
}

export function enrichAppItem(app, hostArch, appDataDir) {
  const out = { ...app };
  if (!out.storeId && !out.custom) out.storeId = OFFICIAL_STORE_ID;
  if (!out.trustTier) out.trustTier = out.custom ? 'custom' : 'official';
  if (!out.scheme) out.scheme = 'http';
  if (!out.indexPath) out.indexPath = '/';

  if (out.composeYaml) {
    try {
      const parsed = parseComposeManifest(out.composeYaml, out.id, hostArch, appDataDir, null);
      if (!Array.isArray(out.portMappings) || out.portMappings.length === 0) out.portMappings = parsed.portMappings;
      if (!Array.isArray(out.volumeMappings) || out.volumeMappings.length === 0) out.volumeMappings = parsed.volumeMappings;
      if (!Array.isArray(out.envVars) || out.envVars.length === 0) out.envVars = parsed.envVars;
      if (!Array.isArray(out.architectures) || out.architectures.length === 0) out.architectures = parsed.architectures;
      if (!out.image && parsed.image) out.image = parsed.image;
      if (!out.port && parsed.port) out.port = parsed.port;
      if (!out.tipsBeforeInstall && parsed.tipsBeforeInstall) out.tipsBeforeInstall = parsed.tipsBeforeInstall;
    } catch {
      // keep existing metadata if custom yaml partial
    }
  }
  out.architectures = normalizeArchList(out.architectures);
  out.archCompatible = isArchCompatible(out.architectures, hostArch);
  out.appDataPath = path.join(appDataDir, out.id);
  return out;
}

// --- Minimal zero-dep ZIP reader for official store archive sync ---
function readZipEntries(buf) {
  let eocdOffset = -1;
  const minOffset = Math.max(0, buf.length - 65557);
  for (let i = buf.length - 22; i >= minOffset; i--) {
    if (buf.readUInt32LE(i) === 0x06054b50) {
      eocdOffset = i;
      break;
    }
  }
  if (eocdOffset < 0) throw new Error('invalid catalog zip archive');

  const cdSize = buf.readUInt32LE(eocdOffset + 12);
  const cdOffset = buf.readUInt32LE(eocdOffset + 16);
  const entries = [];
  let ptr = cdOffset;
  const cdEnd = cdOffset + cdSize;

  while (ptr < cdEnd && ptr + 46 <= buf.length) {
    if (buf.readUInt32LE(ptr) !== 0x02014b50) break;
    const method = buf.readUInt16LE(ptr + 10);
    const compSize = buf.readUInt32LE(ptr + 20);
    const nameLen = buf.readUInt16LE(ptr + 28);
    const extraLen = buf.readUInt16LE(ptr + 30);
    const commentLen = buf.readUInt16LE(ptr + 32);
    const lfhOffset = buf.readUInt32LE(ptr + 42);
    const name = buf.subarray(ptr + 46, ptr + 46 + nameLen).toString('utf8');
    ptr += 46 + nameLen + extraLen + commentLen;

    if (name.endsWith('/')) continue;
    if (buf.readUInt32LE(lfhOffset) !== 0x04034b50) continue;
    const lfNameLen = buf.readUInt16LE(lfhOffset + 26);
    const lfExtraLen = buf.readUInt16LE(lfhOffset + 28);
    const dataStart = lfhOffset + 30 + lfNameLen + lfExtraLen;
    const slice = buf.subarray(dataStart, dataStart + compSize);
    entries.push({
      name,
      readBytes() {
        if (method === 0) return slice;
        if (method === 8) return zlib.inflateRawSync(slice);
        throw new Error(`unsupported zip compression method ${method}`);
      },
    });
  }
  return entries;
}

function stripArchiveRoot(name) {
  const norm = String(name || '').replace(/\\/g, '/').replace(/^\/+/, '');
  const parts = path.posix.normalize(norm).split('/');
  if (!parts[0] || parts[0] === '..') return '';
  if (parts.length <= 1 || parts[0].toLowerCase() === 'apps') return parts.join('/');
  return parts.slice(1).join('/');
}

function parseRepoTarget(rawUrl = '', branchOverride = '') {
  let branch = String(branchOverride || '').trim() || 'main';
  let owner = '';
  let repo = '';
  const trimmed = String(rawUrl || '').trim();
  if (!trimmed) return { owner, repo, branch, isDirectZip: false };
  try {
    const u = new URL(trimmed);
    if (u.pathname.toLowerCase().endsWith('.zip') && !u.pathname.includes('/archive/')) {
      return { owner: '', repo: '', branch, isDirectZip: true };
    }
    if (u.hostname.toLowerCase() === 'github.com') {
      const segs = u.pathname.replace(/^\/+|\/+$/g, '').split('/');
      if (segs.length >= 2) {
        owner = segs[0];
        repo = segs[1].replace(/\.git$/i, '');
        if (segs.length >= 4 && segs[2] === 'tree' && !branchOverride) {
          branch = segs.slice(3).join('/');
        }
      }
    }
  } catch {
    return { owner: '', repo: '', branch, isDirectZip: false };
  }
  return { owner, repo, branch, isDirectZip: false };
}

function collectCategories(preferred, apps) {
  const present = new Set(apps.map((a) => a.category).filter(Boolean));
  const out = [];
  const seen = new Set();
  for (const c of preferred || []) {
    if (c && present.has(c) && !seen.has(c)) {
      seen.add(c);
      out.push(c);
    }
  }
  for (const c of Array.from(present).sort()) {
    if (!seen.has(c)) {
      seen.add(c);
      out.push(c);
    }
  }
  return out;
}

export function createPreviewCatalogManager({ dataDir, appDataDir, hostArch, bundledApps, addLog }) {
  const repoUrl = String(process.env.KIDEA_STORE_REPO_URL || '').trim();
  const branchOverride = String(process.env.KIDEA_STORE_BRANCH || '').trim();
  const parsedTarget = parseRepoTarget(repoUrl, branchOverride);
  const branch = parsedTarget.branch;
  const cacheDir = path.join(dataDir, 'apps', 'catalog_cache');
  const cachePath = path.join(cacheDir, `${OFFICIAL_STORE_ID}.json`);
  fs.mkdirSync(cacheDir, { recursive: true });

  const enrichedBundled = bundledApps.map((a) => enrichAppItem(a, hostArch, appDataDir));
  let state = {
    apps: enrichedBundled,
    categories: collectCategories([], enrichedBundled),
    etag: '',
    lastSyncedAt: '',
    lastError: '',
    mode: 'bundled',
    cacheHit: false,
  };

  if (fs.existsSync(cachePath)) {
    try {
      const cached = JSON.parse(fs.readFileSync(cachePath, 'utf8'));
      if (Array.isArray(cached?.apps) && cached.apps.length > 0) {
        const sameRepo = repoUrl && cached.repoUrl === repoUrl;
        if (sameRepo) {
          const apps = cached.apps.map((a) => enrichAppItem(a, hostArch, appDataDir));
          state = {
            apps,
            categories: collectCategories(cached.categories || [], apps),
            etag: cached.etag || '',
            lastSyncedAt: cached.syncedAt || '',
            lastError: '',
            mode: cached.repoUrl ? 'remote' : 'bundled',
            cacheHit: true,
          };
        }
      }
    } catch {
      // ignore corrupted cache
    }
  }

  function getStatus() {
    const compatible = state.apps.filter((app) => app.archCompatible);
    return {
      id: OFFICIAL_STORE_ID,
      name: OFFICIAL_STORE_NAME,
      configured: Boolean(repoUrl),
      ...(repoUrl ? { repoUrl } : {}),
      ...(branch ? { branch } : {}),
      mode: state.mode,
      appCount: compatible.length,
      categories: collectCategories(state.categories, compatible),
      hostArch,
      appDataDir,
      ...(state.etag ? { etag: state.etag } : {}),
      ...(state.lastSyncedAt ? { lastSyncedAt: state.lastSyncedAt } : {}),
      ...(state.lastError ? { lastError: state.lastError } : {}),
      cacheHit: state.cacheHit,
    };
  }

  function getCatalogApps() {
    return state.apps.map((a) => enrichAppItem(a, hostArch, appDataDir));
  }

  async function sync(force = false) {
    if (!repoUrl) {
      state.lastError = '';
      return getStatus();
    }
    let dlUrl = repoUrl;
    if (!parsedTarget.isDirectZip && !repoUrl.toLowerCase().endsWith('.zip')) {
      if (!parsedTarget.owner || !parsedTarget.repo) {
        const msg = 'invalid KIDEA_STORE_REPO_URL format: expected GitHub repository or .zip URL';
        state.lastError = msg;
        throw new Error(msg);
      }
      dlUrl = `https://github.com/${encodeURIComponent(parsedTarget.owner)}/${encodeURIComponent(parsedTarget.repo)}/archive/refs/heads/${encodeURIComponent(branch)}.zip`;
    }

    const headers = { 'User-Agent': 'KideaOS-AppStore/0.3' };
    if (!force && state.etag) headers['If-None-Match'] = state.etag;

    const resp = await fetch(dlUrl, { headers });
    const nowIso = new Date().toISOString();
    if (resp.status === 304) {
      state.lastSyncedAt = nowIso;
      state.lastError = '';
      state.cacheHit = true;
      state.mode = 'remote';
      return getStatus();
    }
    if (!resp.ok) {
      const msg = `Kidea Official Store archive returned HTTP ${resp.status}`;
      state.lastError = msg;
      addLog?.('WARN', 'app-store', msg);
      throw new Error(msg);
    }

    const buf = Buffer.from(await resp.arrayBuffer());
    if (buf.length > MAX_ARCHIVE_BYTES) {
      const msg = 'Kidea Official Store archive exceeds 64 MiB limit';
      state.lastError = msg;
      throw new Error(msg);
    }

    const entries = readZipEntries(buf);
    const manifests = new Map();
    const featuredIds = new Set();
    let preferredCategories = [];

    for (const entry of entries) {
      const rel = stripArchiveRoot(entry.name);
      if (!rel || rel.includes('..')) continue;
      const lowRel = rel.toLowerCase();
      if (lowRel === 'recommend-list.json' || lowRel === 'featured.json') {
        try {
          const parsed = JSON.parse(entry.readBytes().toString('utf8'));
          if (Array.isArray(parsed)) {
            for (const x of parsed) {
              const id = sanitizeAppId(typeof x === 'string' ? x : x?.appid || x?.id || x?.name || '');
              if (id) featuredIds.add(id);
            }
          }
        } catch {}
        continue;
      }
      if (lowRel === 'category-list.json' || lowRel === 'categories.json') {
        try {
          const parsed = JSON.parse(entry.readBytes().toString('utf8'));
          if (Array.isArray(parsed)) {
            preferredCategories = parsed
              .map((x) => (typeof x === 'string' ? x : x?.name || x?.category || ''))
              .filter(Boolean);
          }
        } catch {}
        continue;
      }

      const parts = rel.split('/');
      if (parts.length === 3 && parts[0].toLowerCase() === 'apps') {
        const fileLow = parts[2].toLowerCase();
        const prio =
          fileLow === 'docker-compose.yml' || fileLow === 'docker-compose.yaml'
            ? 2
            : fileLow === 'compose.yml' || fileLow === 'compose.yaml'
            ? 1
            : 0;
        if (!prio) continue;
        const key = sanitizeAppId(parts[1]);
        if (!key) continue;
        const prev = manifests.get(key);
        if (prev && prev.prio > prio) continue;
        manifests.set(key, { appDir: parts[1], relDir: `Apps/${parts[1]}`, prio, raw: entry.readBytes().toString('utf8') });
      }
    }

    const parsedApps = [];
    for (const m of manifests.values()) {
      try {
        const item = parseComposeManifest(m.raw, m.appDir, hostArch, appDataDir, {
          owner: parsedTarget.owner,
          repo: parsedTarget.repo,
          branch,
          manifestRelDir: m.relDir,
        });
        if (featuredIds.has(item.id) || featuredIds.has(sanitizeAppId(m.appDir))) {
          item.featured = true;
        }
        parsedApps.push(item);
      } catch {
        // skip invalid manifest entry
      }
    }
    if (parsedApps.length === 0) {
      const msg = 'no valid app compose manifests found in catalog archive';
      state.lastError = msg;
      throw new Error(msg);
    }

    parsedApps.sort((a, b) => {
      if (Boolean(a.featured) !== Boolean(b.featured)) return a.featured ? -1 : 1;
      return a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || a.id.localeCompare(b.id);
    });

    const etag = resp.headers.get('etag') || '';
    const categories = collectCategories(preferredCategories, parsedApps);
    state = {
      apps: parsedApps,
      categories,
      etag,
      lastSyncedAt: nowIso,
      lastError: '',
      mode: 'remote',
      cacheHit: false,
    };

    const tmpPath = cachePath + '.tmp';
    fs.writeFileSync(
      tmpPath,
      JSON.stringify(
        {
          storeId: OFFICIAL_STORE_ID,
          repoUrl,
          branch,
          etag,
          syncedAt: nowIso,
          categories,
          featuredIds: Array.from(featuredIds),
          apps: parsedApps,
        },
        null,
        2
      )
    );
    fs.renameSync(tmpPath, cachePath);
    addLog?.('INFO', 'app-store', `Synced Kidea Official Store (${parsedApps.length} apps)`);
    return getStatus();
  }

  return { getStatus, getCatalogApps, sync };
}

// --- Phase 3 Orchestrator & Validation Helpers (Preview Parity) ---
const RESERVED_PORTS = new Map([
  [22, 'SSH Server'],
  [445, 'SMB File Sharing'],
  [8088, 'KideaOS Web UI'],
]);

export function hasPathTraversal(p = '') {
  return String(p || '')
    .replace(/\\/g, '/')
    .split('/')
    .some((seg) => seg === '..');
}

export function safeAppDataPath(appDataDir, appId) {
  const clean = sanitizeAppId(appId);
  if (!clean || clean !== appId || /[/\\]/.test(appId) || hasPathTraversal(appId)) {
    throw new Error(`invalid app id for AppData path: ${JSON.stringify(appId)}`);
  }
  const absRoot = path.resolve(appDataDir);
  const absTarget = path.join(absRoot, clean);
  if (absTarget === absRoot || path.dirname(absTarget) !== absRoot) {
    throw new Error('unsafe AppData path resolved outside root');
  }
  if (fs.existsSync(absTarget)) {
    const st = fs.lstatSync(absTarget);
    if (st.isSymbolicLink()) {
      throw new Error(`refusing symlink AppData path: ${absTarget}`);
    }
    const realRoot = fs.realpathSync(absRoot);
    const realParent = fs.realpathSync(path.dirname(absTarget));
    if (realParent !== realRoot) {
      throw new Error('unsafe AppData parent symlink resolved outside root');
    }
  }
  return absTarget;
}

export function resolveSystemEnv(appId, appDataDir) {
  const hostIp = (() => {
    const nets = os.networkInterfaces();
    for (const iface of Object.values(nets)) {
      for (const addr of iface || []) {
        if (addr.family === 'IPv4' && !addr.internal) return addr.address;
      }
    }
    return '127.0.0.1';
  })();
  return {
    PUID: String(process.env.KIDEA_PUID || '1000'),
    PGID: String(process.env.KIDEA_PGID || '1000'),
    TZ: String(process.env.TZ || Intl.DateTimeFormat().resolvedOptions().timeZone || 'Asia/Jakarta'),
    APP_DATA_DIR: path.join(appDataDir, appId).replace(/\\/g, '/'),
    AppID: appId,
    HOST_IP: hostIp,
  };
}

export function normalizeHostVolumePath(hostPath, appId, appDataDir) {
  const raw = String(hostPath || '').trim();
  if (!raw || !appDataDir) return { resolved: raw, isAppData: false };
  const appRoot = path.join(appDataDir, appId).replace(/\\/g, '/');
  let out = raw
    .replace(/\$\{AppID\}/g, appId)
    .replace(/\$AppID/g, appId)
    .replace(/\$\{APP_DATA_DIR\}/g, appRoot)
    .replace(/\$APP_DATA_DIR/g, appRoot);
  if (out === appRoot || out.startsWith(appRoot + '/')) {
    return { resolved: out, isAppData: true };
  }
  const stdPrefix = `/DATA/AppData/${appId}`;
  if (out === stdPrefix || out.startsWith(stdPrefix + '/')) {
    return { resolved: appRoot + out.slice(stdPrefix.length), isAppData: true };
  }
  if (out === '/DATA/AppData') {
    return { resolved: appRoot, isAppData: true };
  }
  if (out.startsWith('./')) {
    return { resolved: appRoot + out.slice(1), isAppData: true };
  }
  return { resolved: out, isAppData: false };
}

export async function probeHostPort(port, proto = 'tcp') {
  if (!port || port <= 0 || port > 65535) return true;
  if (String(proto).toLowerCase() === 'udp') {
    return await new Promise((resolve) => {
      const sock = dgram.createSocket('udp4');
      sock.once('error', () => {
        try { sock.close(); } catch {}
        resolve(true);
      });
      sock.bind(port, () => {
        sock.close(() => resolve(false));
      });
    });
  }
  return await new Promise((resolve) => {
    const srv = net.createServer();
    srv.once('error', () => resolve(true));
    srv.listen(port, () => {
      srv.close(() => resolve(false));
    });
  });
}

export async function checkPortConflicts(ports, apps, ignoreAppId, probeFn = probeHostPort) {
  const occupied = new Map();
  for (const [rp, label] of RESERVED_PORTS.entries()) {
    occupied.set(`${rp}/tcp`, label);
  }
  for (const app of apps || []) {
    if (!app.installed || app.id === ignoreAppId) continue;
    if (app.port > 0) occupied.set(`${app.port}/tcp`, `${app.name} (${app.status})`);
    for (const pm of app.portMappings || []) {
      if (pm.hostPort > 0) {
        occupied.set(`${pm.hostPort}/${(pm.protocol || 'tcp').toLowerCase()}`, `${app.name} (${app.status})`);
      }
    }
  }
  const reservedSet = new Set(occupied.keys());
  const conflicts = [];
  const seen = new Set();

  for (const spec of ports || []) {
    if (!spec?.hostPort || spec.hostPort <= 0) continue;
    const proto = String(spec.protocol || 'tcp').toLowerCase();
    const key = `${spec.hostPort}/${proto}`;
    if (seen.has(key)) continue;
    seen.add(key);

    let reason = occupied.get(key) || '';
    if (!reason && (await probeFn(spec.hostPort, proto))) {
      reason = `Port ${spec.hostPort}/${proto} is actively bound on host`;
    }
    if (reason) {
      let cand = spec.hostPort < 1024 ? 8000 + spec.hostPort : spec.hostPort + 1;
      if (cand < 1025) cand = 1025;
      let suggested = 0;
      for (let p = cand; p <= 65535; p++) {
        const ck = `${p}/${proto}`;
        if (!reservedSet.has(ck) && !(await probeFn(p, proto))) {
          suggested = p;
          reservedSet.add(ck);
          break;
        }
      }
      conflicts.push({ port: spec.hostPort, protocol: proto, conflictWith: reason, suggestedPort: suggested });
    } else {
      reservedSet.add(key);
    }
  }
  return conflicts;
}

export function rewriteComposePortsAndVolumes(rawYaml, appId, appDataDir, { portRemap = {}, portOverrides = [], volOverrides = [] } = {}) {
  let out = String(rawYaml || '');
  const overrideMap = new Map();
  for (const ov of portOverrides || []) {
    if (ov?.containerPort && ov?.hostPort > 0) {
      const k = ov.protocol ? `${ov.containerPort}/${ov.protocol.toLowerCase()}` : String(ov.containerPort);
      overrideMap.set(k, Number(ov.hostPort));
    }
  }
  let resolvedPort = 0;

  out = out.replace(/(["']?)((?:\d{1,3}(?:\.\d{1,3}){3}:)?)(\d+):([^/\s"']+)(?:\/(tcp|udp))?\1/gi, (m, q, ip, hp, cp, proto) => {
    const pNorm = (proto || 'tcp').toLowerCase();
    const cur = Number(hp);
    let next = overrideMap.get(`${cp}/${pNorm}`) ?? overrideMap.get(cp) ?? portRemap[cur] ?? cur;
    if (!resolvedPort && next > 0) resolvedPort = next;
    const protoSuffix = proto ? `/${pNorm}` : '';
    return `${q}${ip}${next}:${cp}${protoSuffix}${q}`;
  });

  if (resolvedPort > 0) {
    out = out.replace(/^(\s*port_map:\s*)(["']?)\d+\2/m, `$1"${resolvedPort}"`);
  }

  const volOvMap = new Map((volOverrides || []).filter((v) => v?.containerPath).map((v) => [v.containerPath, v]));
  const dirsToCreate = new Set([path.join(appDataDir, appId)]);

  for (const [contPath, vo] of volOvMap.entries()) {
    if (hasPathTraversal(vo.hostPath || '')) {
      throw new Error(`invalid volume host path traversal: ${vo.hostPath}`);
    }
    const norm = normalizeHostVolumePath(vo.hostPath, appId, appDataDir);
    if (norm.isAppData && norm.resolved) dirsToCreate.add(path.resolve(norm.resolved));
    const escapedCont = contPath.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    out = out.replace(new RegExp(`(["']?)([^\\s:"']+):${escapedCont}(?::(ro|rw))?\\1`, 'g'), (_, q, __, mode) => {
      const nextMode = vo.mode || mode || '';
      return `${q}${norm.resolved}:${contPath}${nextMode ? ':' + nextMode : ''}${q}`;
    });
  }

  const parsed = parseComposeManifest(out, appId, getHostArch(), appDataDir, null);
  for (const v of parsed.volumeMappings || []) {
    if (hasPathTraversal(v.hostPath || '')) {
      throw new Error(`invalid volume host path traversal: ${v.hostPath}`);
    }
    const norm = normalizeHostVolumePath(v.hostPath, appId, appDataDir);
    if (norm.isAppData && norm.resolved) dirsToCreate.add(path.resolve(norm.resolved));
  }
  if (!resolvedPort && parsed.port > 0) resolvedPort = parsed.port;

  return { composeYaml: out, resolvedPort, dirsToCreate: Array.from(dirsToCreate) };
}

export function buildCustomComposeYaml(payload, appDataDir) {
  const image = String(payload?.image || '').trim();
  if (!image) {
    const err = new Error('container image is required');
    err.status = 400;
    throw err;
  }
  const id = sanitizeAppId(payload?.id || payload?.name || '');
  if (!id) {
    const err = new Error('app id or name is required');
    err.status = 400;
    throw err;
  }
  for (const v of payload?.volumes || []) {
    if (hasPathTraversal(v?.hostPath || '')) {
      const err = new Error(`invalid volume path traversal: ${v.hostPath}`);
      err.status = 400;
      throw err;
    }
  }

  const restart = String(payload?.restartPolicy || 'unless-stopped').trim() || 'unless-stopped';
  const ports = [];
  let primaryPort = 0;
  for (const p of payload?.ports || []) {
    const hp = Number(p?.hostPort || 0);
    const cp = String(p?.containerPort || hp || '').trim();
    if (!cp) continue;
    const proto = String(p?.protocol || 'tcp').toLowerCase();
    if (hp > 0) {
      if (!primaryPort) primaryPort = hp;
      ports.push(`"${hp}:${cp}/${proto}"`);
    } else {
      ports.push(`"${cp}"`);
    }
  }
  const vols = [];
  for (const v of payload?.volumes || []) {
    const cp = String(v?.containerPath || '').trim();
    if (!cp) continue;
    const hp = String(v?.hostPath || path.join(appDataDir, id, cp.replace(/^\/+/, ''))).replace(/\\/g, '/');
    const mode = String(v?.mode || '').toLowerCase() === 'ro' ? ':ro' : '';
    vols.push(`"${hp}:${cp}${mode}"`);
  }

  const lines = [`name: ${id}`, 'services:', `  ${id}:`, `    image: ${JSON.stringify(image)}`, `    restart: ${restart}`];
  if (payload?.networkMode) lines.push(`    network_mode: ${JSON.stringify(String(payload.networkMode))}`);
  if (ports.length) {
    lines.push('    ports:');
    for (const p of ports) lines.push(`      - ${p}`);
  }
  if (vols.length) {
    lines.push('    volumes:');
    for (const v of vols) lines.push(`      - ${v}`);
  }
  const envEntries = Object.entries(payload?.env || {}).filter(([k]) => String(k).trim());
  if (envEntries.length) {
    lines.push('    environment:');
    for (const [k, val] of envEntries) lines.push(`      ${k}: ${JSON.stringify(String(val ?? ''))}`);
  }
  lines.push('x-kidea:');
  lines.push(`  main: ${id}`);
  lines.push(`  title: ${JSON.stringify(String(payload?.name || id))}`);
  lines.push(`  category: ${JSON.stringify(String(payload?.category || 'Custom'))}`);
  lines.push(`  tagline: ${JSON.stringify(String(payload?.tagline || 'Aplikasi kontainer kustom'))}`);
  lines.push(`  scheme: ${JSON.stringify(String(payload?.scheme || 'http'))}`);
  lines.push(`  index: ${JSON.stringify(String(payload?.indexPath || '/'))}`);
  if (primaryPort > 0) lines.push(`  port_map: "${primaryPort}"`);
  return lines.join('\n') + '\n';
}

export function validateCustomApp(payload, existingApps, hostArch, appDataDir) {
  const rawId = String(payload?.id || '').trim();
  if (rawId && (/[/\\]/.test(rawId) || hasPathTraversal(rawId))) {
    const err = new Error('app id contains invalid path characters');
    err.status = 400;
    throw err;
  }

  let rawYaml = String(payload?.composeYaml || '').trim();
  if (!rawYaml) {
    rawYaml = buildCustomComposeYaml(payload, appDataDir);
  }

  const fallbackId = rawId || String(payload?.name || '').trim();
  let parsed;
  try {
    parsed = parseComposeManifest(rawYaml, fallbackId, hostArch, appDataDir, null);
  } catch (err) {
    const e = new Error(err instanceof Error ? err.message : 'invalid custom app specification');
    e.status = 400;
    throw e;
  }
  if (!parsed.image) {
    const err = new Error('main service missing container image');
    err.status = 400;
    throw err;
  }
  for (const vm of parsed.volumeMappings || []) {
    if (hasPathTraversal(vm.hostPath || '')) {
      const err = new Error(`invalid volume path traversal: ${vm.hostPath}`);
      err.status = 400;
      throw err;
    }
  }

  const dup = (existingApps || []).find((a) => a.id === parsed.id && a.installed);
  if (dup) {
    const err = new Error(`app id "${parsed.id}" is already installed`);
    err.status = 409;
    throw err;
  }

  return {
    item: {
      ...parsed,
      ...(payload?.name ? { name: String(payload.name).trim() } : {}),
      ...(payload?.category ? { category: String(payload.category).trim() } : {}),
      ...(payload?.tagline ? { tagline: String(payload.tagline).trim() } : {}),
      ...(payload?.description ? { description: String(payload.description).trim() } : {}),
      custom: true,
      trustTier: 'custom',
      storeId: 'custom',
      composeModified: true,
    },
    composeYaml: rawYaml,
  };
}

export function createPreviewJobManager() {
  const jobs = new Map();
  const order = [];

  function startJob(appId, action) {
    const jobId = `job-${Date.now()}-${crypto.randomBytes(3).toString('hex')}`;
    const job = {
      snapshot: {
        jobId,
        appId,
        action,
        status: 'running',
        phase: 'queued',
        percent: 0,
        startedAt: new Date().toISOString(),
      },
      history: [],
      subscribers: new Set(),
      done: false,
    };
    jobs.set(jobId, job);
    order.push(jobId);
    while (order.length > 50) {
      const oldest = order.shift();
      const j = jobs.get(oldest);
      if (j && j.done) jobs.delete(oldest);
    }
    return { ...job.snapshot };
  }

  function publish(jobId, ev) {
    const job = jobs.get(jobId);
    if (!job) return;
    const full = {
      jobId: job.snapshot.jobId,
      appId: job.snapshot.appId,
      action: job.snapshot.action,
      status: ev.status || 'running',
      phase: ev.phase || job.snapshot.phase,
      percent: ev.percent ?? job.snapshot.percent,
      message: ev.message || '',
      ...(ev.line ? { line: ev.line } : {}),
      ...(ev.resolvedPort ? { resolvedPort: ev.resolvedPort } : {}),
      ...(ev.error ? { error: ev.error } : {}),
      ...(ev.app ? { app: ev.app } : {}),
      timestamp: new Date().toISOString(),
    };
    job.snapshot.phase = full.phase;
    job.snapshot.percent = Math.max(job.snapshot.percent, full.percent);
    job.snapshot.status = full.status;
    if (full.resolvedPort) job.snapshot.resolvedPort = full.resolvedPort;
    if (full.error) job.snapshot.error = full.error;

    const terminal = full.status === 'done' || full.status === 'error';
    if (terminal) {
      job.snapshot.finishedAt = new Date().toISOString();
      if (full.status === 'done') job.snapshot.percent = 100;
      job.done = true;
    }

    job.history.push(full);
    if (job.history.length > 200) job.history.shift();

    for (const sub of Array.from(job.subscribers)) {
      try {
        sub(full, terminal);
      } catch {}
    }
  }

  function subscribe(jobId, listener) {
    const job = jobs.get(jobId);
    if (!job) return null;
    if (!job.done) job.subscribers.add(listener);
    return {
      history: [...job.history],
      done: job.done,
      unsubscribe: () => job.subscribers.delete(listener),
    };
  }

  function list() {
    return [...order].reverse().map((id) => jobs.get(id)?.snapshot).filter(Boolean);
  }

  return { startJob, publish, subscribe, list };
}

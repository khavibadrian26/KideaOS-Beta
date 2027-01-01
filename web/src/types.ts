// SPDX-License-Identifier: Apache-2.0

export type ThemeMode = 'dark' | 'light';

export type NavPage =
  | 'dashboard'
  | 'setup'
  | 'my-files'
  | 'sharing'
  | 'help'
  | 'activity'
  | 'servers'
  | 'storage'
  | 'network'
  | 'containers'
  | 'applications'
  | 'backups'
  | 'monitoring'
  | 'logs'
  | 'diagnostics'
  | 'users'
  | 'terminal'
  | 'settings';

export interface DiskInfo {
  device: string;
  mountPoint: string;
  filesystem: string;
  totalBytes: number;
  usedBytes: number;
  freeBytes: number;
  usedPercent: number;
  health: string;
  temperature?: number;
}

export interface NetInterface {
  name: string;
  ipv4: string;
  mac: string;
  status: string;
  rxBytes: number;
  txBytes: number;
}

export interface HistoryPoint {
  time: string;
  cpuPercent: number;
  memPercent: number;
  netRxKBps: number;
  netTxKBps: number;
}

export interface LogEntry {
  id: string;
  timestamp: string;
  level: string;
  source: string;
  message: string;
}

export type HostMode = 'bare-metal' | 'vm-desktop' | 'linux-package';

export interface HostCapabilities {
  hostMode: HostMode;
  virtualization?: string;
  smart: boolean;
  raid: boolean;
  usbPassthrough: boolean;
  smbPort445: boolean;
  powerControl: boolean;
  dockerApps: boolean;
  notice?: string;
}

export interface SystemMetrics {
  hostname: string;
  os: string;
  arch: string;
  kernelVersion: string;
  cpuModel: string;
  cpuCores: number;
  cpuPercent: number;
  cpuTempC?: number;
  memTotalBytes: number;
  memUsedBytes: number;
  memFreeBytes: number;
  memPercent: number;
  uptimeSeconds: number;
  disks: DiskInfo[];
  netRxKBps: number;
  netTxKBps: number;
  netSupported: boolean;
  netInterfaces?: NetInterface[];
  dockerAvailable: boolean;
  capabilities?: HostCapabilities;
  healthScore: number;
  healthStatus: string;
  version: string;
  buildCommit?: string;
  buildTime?: string;
  product: string;
  timestamp: string;
  history: HistoryPoint[];
}

export interface FileItem {
  name: string;
  path: string;
  isDir: boolean;
  sizeBytes: number;
  modifiedAt: string;
  extension: string;
  permissions: string;
}

export interface ShareConfig {
  id: string;
  name: string;
  path: string;
  protocol: string;
  access: string;
  enabled: boolean;
  allowedUsers?: string[];
  nfsClients?: string[];
  mountWin: string;
  mountMac: string;
  mountLinux: string;
  description: string;
}

export interface SMBRuntimeStatus {
  helperAvailable: boolean;
  installed: boolean;
  running: boolean;
  shareCount: number;
  activeShares?: string[];
  smbUsers?: string[];
  detail: string;
}

export interface NFSRuntimeStatus {
  helperAvailable: boolean;
  installed: boolean;
  running: boolean;
  exportCount: number;
  activeExports?: string[];
  detail: string;
}

export interface PoolMember {
  device: string;
  state: 'active' | 'degraded' | 'spare' | 'faulty' | string;
  slot: number;
}

export interface StoragePool {
  id: string;
  name: string;
  arrayDevice?: string;
  raidLevel: string;
  filesystem: string;
  status: 'online' | 'degraded' | 'rebuilding' | 'inactive' | string;
  diskCount: number;
  mountPath: string;
  members?: PoolMember[];
  totalBytes?: number;
  usedBytes?: number;
  freeBytes?: number;
  usedPercent?: number;
  degraded?: boolean;
  rebuildPercent?: number | null;
  detail?: string;
}

export interface StorageVolume {
  deviceId: string;
  mountPoint: string;
  device: string;
  filesystem: string;
  totalBytes: number;
  freeBytes: number;
  reserveBytes: number;
  uploadBytes: number;
  readOnly: boolean;
}

export interface BlockDeviceInfo {
  name: string;
  type: string;
  size: number;
  'maj:min'?: string;
  fstype?: string;
  mountpoints?: string[];
  rm?: boolean;
  hotplug?: boolean;
  label?: string;
  children?: BlockDeviceInfo[];
}

export interface DiskSMARTData {
  device: string;
  available: boolean;
  healthy?: boolean;
  status: 'healthy' | 'warning' | 'failing' | 'unsupported' | 'unavailable' | string;
  temperatureC?: number;
  powerOnHours?: number;
  reallocatedSectors?: number;
  wearLevelPct?: number;
  model?: string;
  serial?: string;
  detail?: string;
}

export interface DiskSMARTResponse {
  helperAvailable: boolean;
  items: DiskSMARTData[];
  detail?: string;
}

export interface USBMountResult {
  device: string;
  mountPoint: string;
  filesystem: string;
  mounted: boolean;
  detail?: string;
}

export interface USBUnmountResult {
  mountPoint: string;
  unmounted: boolean;
  detail?: string;
}

export interface BackupToolStatus {
  nativeAvailable: boolean;
  resticAvailable: boolean;
  resticVersion?: string;
  rcloneAvailable: boolean;
  rcloneVersion?: string;
}

export interface BackupJob {
  id: string;
  name: string;
  sourceFolders: string[];
  targetPath: string;
  requireExternalDisk?: boolean;
  targetVolumeUUID?: string;
  includeSystemState?: boolean;
  includeApps?: string[];
  engine: 'native' | 'restic' | 'rclone';
  schedule: 'manual' | 'daily' | 'weekly';
  hour: number;
  dayOfWeek: number;
  keepLast: number;
  encrypted: boolean;
  hasPassphrase: boolean;
  enabled: boolean;
  lastRunAt?: string;
  lastStatus?: string;
  lastError?: string;
}

export interface BackupJobRequest {
  id?: string;
  name: string;
  sourceFolders: string[];
  targetPath: string;
  requireExternalDisk?: boolean;
  targetVolumeUUID?: string;
  includeSystemState?: boolean;
  includeApps?: string[];
  engine: 'native' | 'restic' | 'rclone';
  schedule: 'manual' | 'daily' | 'weekly';
  hour: number;
  dayOfWeek: number;
  keepLast: number;
  encrypted: boolean;
  passphrase?: string;
  clearPassphrase?: boolean;
  enabled: boolean;
}

export interface BackupSnapshot {
  id: string;
  jobId: string;
  jobName: string;
  createdAt: string;
  engine: string;
  archivePath: string;
  fileCount: number;
  sizeBytes: number;
  sha256?: string;
  encrypted: boolean;
  separateDevice: boolean;
  deviceVerifiable: boolean;
  separatePhysicalDisk?: boolean;
  targetVolumeUUID?: string;
  includesSystemState?: boolean;
  includedApps?: string[];
  targetPath: string;
  verifiedRestoreAt?: string;
  verifiedRestorePath?: string;
  verifiedRestoreScope?: 'sample' | 'full';
  restoreBlockedReason?: string;
  status: string;
  error?: string;
}

export interface BackupsStatusResponse {
  tools: BackupToolStatus;
  jobs: BackupJob[];
  snapshots: BackupSnapshot[];
}

export interface BackupMedia {
  mountPoint: string;
  label: string;
  uuid: string;
  freeBytes: number;
  readOnly: boolean;
  separateDisk: boolean;
}

export interface RecoveryScope {
  folders?: string[];
  systemState?: boolean;
  apps?: string[];
  appConsistency?: Record<string, string>;
}

export interface ResticSnapshotInfo {
  id: string;
  shortId: string;
  time: string;
  hostname?: string;
  paths?: string[];
  tags?: string[];
}

export interface RecoveryArchive {
  name: string;
  sizeBytes: number;
  modifiedAt: string;
  encrypted: boolean;
  hasManifest: boolean;
  manifestVersion?: number;
  sha256?: string;
  fileCount?: number;
  createdAt?: string;
  sourceHostname?: string;
  kideaVersion?: string;
  scope?: RecoveryScope;
  problem?: string;
}

export interface ArchiveRestoreResult {
  restoredPath: string;
  filesRestored: number;
  manifestMatched: boolean;
  appliedSystemState?: boolean;
  restoredFolders?: string[];
  restoredApps?: string[];
  startedApps?: string[];
  smbSynced?: boolean;
  smbUsersNeedReset?: string[];
  warnings?: string[];
}

export interface BackupRestoreResult {
  snapshotId: string;
  restoredPath: string;
  filesRestored: number;
  sampleFile?: string;
  verifiedAt: string;
}

export interface NotificationDeliveryRecord {
  id: string;
  timestamp: string;
  channel: string;
  severity: string;
  title: string;
  delivered: boolean;
  error?: string;
}

export interface NotificationPublicConfig {
  enabled: boolean;
  cooldownMinutes: number;
  rules: {
    diskThresholdPct: number;
    cpuTempThresholdC: number;
    alertDiskFull: boolean;
    alertCPUTemp: boolean;
    alertSMARTFail: boolean;
    alertBackupFail: boolean;
    alertFleetOffline?: boolean;
  };
  telegram: {
    enabled: boolean;
    chatId: string;
    hasBotToken: boolean;
  };
  ntfy: {
    enabled: boolean;
    serverUrl: string;
    topic: string;
    hasToken: boolean;
  };
  webhook: {
    enabled: boolean;
    url: string;
    hasBearerToken: boolean;
  };
  smtp: {
    enabled: boolean;
    host: string;
    port: number;
    username: string;
    from: string;
    to: string;
    hasPassword: boolean;
  };
  history: NotificationDeliveryRecord[];
}

export interface NotificationUpdateRequest {
  enabled: boolean;
  cooldownMinutes: number;
  rules: NotificationPublicConfig['rules'];
  telegram: {
    enabled: boolean;
    botToken?: string;
    clearBotToken?: boolean;
    chatId: string;
  };
  ntfy: {
    enabled: boolean;
    serverUrl: string;
    topic: string;
    token?: string;
    clearToken?: boolean;
  };
  webhook: {
    enabled: boolean;
    url: string;
    bearerToken?: string;
    clearBearerToken?: boolean;
  };
  smtp: {
    enabled: boolean;
    host: string;
    port: number;
    username: string;
    password?: string;
    clearPassword?: boolean;
    from: string;
    to: string;
  };
}

export interface NotificationTestResult {
  channel: string;
  sent: boolean;
  error?: string;
}

export interface PhysicalDrive extends BlockDeviceInfo {
  model: string;
  tran: string;
  rota: boolean;
}

export interface StorageOverview {
  nasVolume?: StorageVolume | null;
  physicalDrives?: PhysicalDrive[] | null;
  disks: DiskInfo[];
  pools: StoragePool[];
  shares: ShareConfig[];
  rootDir: string;
  smbStatus?: SMBRuntimeStatus;
  nfsStatus?: NFSRuntimeStatus;
  capabilities?: HostCapabilities;
}

export interface PortSpec {
  hostPort: number;
  containerPort: string;
  protocol: string;
  description?: string;
  raw?: string;
}

export interface VolumeSpec {
  hostPath: string;
  containerPath: string;
  mode: string;
  description?: string;
  raw?: string;
}

export interface EnvVarSpec {
  key: string;
  defaultValue: string;
  description?: string;
}

export interface StoreStatus {
  id: string;
  name: string;
  configured: boolean;
  repoUrl?: string;
  branch?: string;
  mode: 'remote' | 'bundled';
  appCount: number;
  categories: string[];
  hostArch: string;
  appDataDir: string;
  etag?: string;
  lastSyncedAt?: string;
  lastError?: string;
  cacheHit: boolean;
}

export interface PortConflict {
  port: number;
  protocol: string;
  conflictWith: string;
  suggestedPort: number;
}

export interface PortOverride {
  containerPort: string;
  hostPort: number;
  protocol?: string;
}

export interface VolumeOverride {
  containerPath: string;
  hostPath: string;
  mode?: string;
}

export interface PreflightResult {
  appId: string;
  hostArch: string;
  archCompatible: boolean;
  dockerAvailable: boolean;
  appDataPath: string;
  ports: PortSpec[];
  conflicts: PortConflict[];
  volumes: VolumeSpec[];
  defaultEnv: Record<string, string>;
  envVars?: EnvVarSpec[];
}

export interface InstallRequest {
  id: string;
  composeYaml?: string;
  autoResolvePorts: boolean;
  portOverrides?: PortOverride[];
  volumeOverrides?: VolumeOverride[];
  env?: Record<string, string>;
}

export interface CustomAppRequest {
  id?: string;
  name: string;
  category?: string;
  tagline?: string;
  description?: string;
  indexPath?: string;
  scheme?: string;
  image?: string;
  restartPolicy?: string;
  networkMode?: string;
  ports?: PortSpec[];
  volumes?: VolumeSpec[];
  env?: Record<string, string>;
  composeYaml?: string;
  autoResolvePorts: boolean;
}

export interface AppItem {
  review?: { scannedAt: string; high: number; critical: number; targets: number };
  id: string;
  name: string;
  category: string;
  tagline: string;
  description: string;
  beginnerTip: string;
  icon: string;
  accent: string;
  image: string;
  port: number;
  ramEstimateMB: number;
  installed: boolean;
  installedImage?: string;
  candidateImage?: string;
  updateAvailable?: boolean;
  rollbackAvailable?: boolean;
  rollbackTargetImage?: string;
  rollbackCapturedAt?: string;
  rollbackAppDataBytes?: number;
  rollbackAppDataSha256?: string;
  status: 'available' | 'running' | 'stopped' | 'error' | 'unavailable' | 'unknown';
  composeYaml: string;
  recentLogs: string[];
  updatedAt: string;
  storeId?: string;
  trustTier?: 'official' | 'custom';
  coreTier?: boolean;
  templateOrigin?: 'kidea-curated' | 'builtin' | 'custom';
  serviceReadiness?: 'verified-smoke' | 'unverified';
  userFlowStatus?: 'verified' | 'pending-e2e';
  custom?: boolean;
  composeModified?: boolean;
  featured?: boolean;
  developer?: string;
  author?: string;
  iconUrl?: string;
  thumbnailUrl?: string;
  screenshots?: string[];
  scheme?: string;
  indexPath?: string;
  architectures?: string[];
  archCompatible?: boolean;
  tipsBeforeInstall?: string;
  appDataPath?: string;
  portMappings?: PortSpec[];
  volumeMappings?: VolumeSpec[];
  envVars?: EnvVarSpec[];
}

export interface AppsResponse {
  dockerAvailable: boolean;
  hostArch?: string;
  appDataDir?: string;
  store?: StoreStatus;
  apps: AppItem[];
}

export interface AppJobEvent {
  jobId: string;
  appId: string;
  action: string;
  phase: string;
  percent: number;
  message: string;
  line?: string;
  status: 'running' | 'done' | 'error';
  resolvedPort?: number;
  error?: string;
  app?: AppItem;
  timestamp: string;
}

export interface AppJobSnapshot {
  jobId: string;
  appId: string;
  action: string;
  status: 'running' | 'done' | 'error';
  phase: string;
  percent: number;
  resolvedPort?: number;
  error?: string;
  startedAt: string;
  finishedAt?: string;
}

export interface ServerNode {
  id: string;
  name: string;
  clientOrg: string;
  role: string;
  ipAddress: string;
  os: string;
  arch?: string;
  agentVersion?: string;
  status: 'online' | 'warning' | 'offline' | 'pending';
  cpuPercent?: number | null;
  memPercent?: number | null;
  diskPercent?: number | null;
  containers?: number | null;
  latencyMs?: number | null;
  uptimeSec?: number | null;
  healthScore?: number | null;
  isLocal: boolean;
  agentConnected?: boolean;
  lastSeen: string;
  lastHeartbeatAt?: string | null;
  region: string;
  tokenHint?: string;
}

export interface FleetSummary {
  total: number;
  online: number;
  warning: number;
  offline: number;
  pending: number;
}

export interface FleetEnrollCommands {
  linux: string;
  macos: string;
  windows: string;
}

export interface FleetEvent {
  id: string;
  timestamp: string;
  nodeId?: string;
  nodeName?: string;
  type: string;
  message: string;
}

export interface FleetPingResult {
  nodeId: string;
  nodeName: string;
  ipAddress: string;
  reachable: boolean;
  port?: number;
  latencyMs: number;
  message: string;
}

export interface AIConfig {
  provider: 'auto' | 'gemini' | 'openai' | 'ollama';
  apiKey: string;
  hasApiKey: boolean;
  model: string;
  ollamaUrl: string;
  openaiUrl: string;
}

export interface AIFinding {
  id: string;
  severity: 'info' | 'warning' | 'critical';
  category: string;
  title: string;
  beginnerExplanation: string;
  technicalRootCause: string;
  recommendedFix: string;
  actionId?: string;
  actionLabel?: string;
}

export interface DiagnosisReport {
  generatedAt: string;
  engineUsed: string;
  healthScore: number;
  summary: string;
  findings: AIFinding[];
}

export interface ChatResponse {
  reply: string;
  engineUsed: string;
  timestamp: string;
}

export type UserRole = 'admin' | 'member' | 'viewer';

export interface UserAccount {
  id: string;
  username: string;
  displayName: string;
  role: UserRole;
  createdAt: string;
  hasPassword: boolean;
}

export interface AuthStatus {
  setupRequired?: boolean;
  authEnabled: boolean;
  authenticated: boolean;
  currentUser?: UserAccount;
}

export interface ServerSettings {
  serverName: string;
  theme: ThemeMode;
  sidebarCollapsed: boolean;
  compactTables: boolean;
  showOperationalHints: boolean;
}

export interface RemoteConfig {
  publicUrl: string;
  preferredMethod: 'auto' | 'lan' | 'tailscale' | 'public';
  proxyEnabled: boolean;
}

export interface RemoteAccessURL {
  label: string;
  url: string;
  type: 'lan' | 'mdns' | 'tailscale' | 'public';
  recommended?: boolean;
  https: boolean;
  detail?: string;
}

export interface TailscaleStatusData {
  installed: boolean;
  running: boolean;
  loggedIn: boolean;
  backendState: string;
  selfIp?: string;
  selfIps?: string[];
  dnsName?: string;
  tailnetName?: string;
  authUrl?: string;
  version?: string;
  detail?: string;
}

export interface TailscaleActionResult {
  connected: boolean;
  backendState: string;
  authUrl?: string;
  selfIp?: string;
  dnsName?: string;
  detail?: string;
}

export interface CloudflareStatus {
  containerInstalled: boolean;
  containerRunning: boolean;
  hostBinaryInstalled: boolean;
  publicUrl?: string;
  detail: string;
}

export interface ProxyAppLink {
  id: string;
  name: string;
  category: string;
  scheme: string;
  port: number;
  localOnly: boolean;
  isCctv: boolean;
  proxyPath: string;
}

export interface RemoteStatusResponse {
  config: RemoteConfig;
  helperAvailable: boolean;
  hostname: string;
  localPort: number;
  useHttps: boolean;
  lanUrls: RemoteAccessURL[];
  tailscale: TailscaleStatusData;
  cloudflare: CloudflareStatus;
  proxyApps: ProxyAppLink[];
  recommendedMobileUrl: string;
}

export interface SystemUpdateCandidate {
  version: string;
  tagName: string;
  commit?: string;
  publishedAt: string;
  prerelease: boolean;
  arch: string;
  assetName: string;
  downloadUrl: string;
  sizeBytes: number;
  expectedSha256: string;
  releaseUrl: string;
}

export interface SystemUpdateStagedBundle {
  archiveName: string;
  stagedAt: string;
  manifest: {
    version: string;
    commit: string;
    builtAt: string;
    arch: string;
    outerSha256: string;
    sizeBytes: number;
  };
}

export interface SystemUpdateStatus {
  currentVersion: string;
  currentCommit: string;
  buildTime: string;
  os: string;
  arch: string;
  helperAvailable: boolean;
  helperReason?: string;
  rollbackAvailable: boolean;
  rollbackVersion?: string;
  rollbackCommit?: string;
  rollbackCapturedAt?: string;
  activeReleaseVersion?: string;
  activeReleaseCommit?: string;
  state: 'idle' | 'applying' | 'rolling-back' | string;
  lastAction?: string;
  lastResult?: string;
  lastMessage?: string;
  lastUpdatedAt?: string;
  includePrerelease: boolean;
  lastCheckedAt?: string;
  updateAvailable: boolean;
  candidate: SystemUpdateCandidate | null;
  stagedBundle: SystemUpdateStagedBundle | null;
}

export interface SystemUpdateActionResult {
  action: string;
  targetVersion: string;
  previousVersion?: string;
  scheduled: boolean;
  delaySeconds: number;
  detail: string;
}

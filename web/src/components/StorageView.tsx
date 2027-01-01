// SPDX-License-Identifier: Apache-2.0

import React, { useEffect, useMemo, useState } from 'react';
import {
  HardDrive,
  Database,
  Folder,
  FileText,
  FolderPlus,
  FilePlus,
  Trash2,
  ChevronRight,
  Save,
  X,
  ArrowLeft,
  Share2,
  Copy,
  Check,
  Plus,
  RefreshCw,
  Activity,
  Usb,
  Unplug,
} from 'lucide-react';
import { canRemoveItem } from '../utils/storageSummary';
import { api, formatBytes } from '../api';
import type { BlockDeviceInfo, DiskSMARTData, FileItem, PhysicalDrive, ShareConfig, StorageOverview, StorageVolume } from '../types';
import { DataTable, type ColumnDef } from './ui/DataTable';
import { ConfirmDialog } from './ui/ConfirmDialog';
import { DownloadButton, UploadButton, VolumeCapacityBanner } from './ui/FileTransfers';
import { ErrorState } from './ui/StateViews';
import { TableSkeleton } from './ui/Skeleton';

function smartBadgeLabel(s: DiskSMARTData): { label: string; cls: string } {
  switch (s.status) {
    case 'healthy':
      return { label: 'S.M.A.R.T Sehat', cls: 'bg-[var(--status-success-bg)] text-[var(--status-success)]' };
    case 'warning':
      return { label: 'Peringatan Sektor/Aus', cls: 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]' };
    case 'failing':
      return { label: 'S.M.A.R.T Gagal', cls: 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]' };
    case 'unsupported':
      return { label: 'Tidak Didukung', cls: 'bg-[var(--bg-inset)] text-[var(--text-secondary)]' };
    default:
      return { label: 'Tidak Tersedia', cls: 'bg-[var(--bg-inset)] text-[var(--text-muted)]' };
  }
}

const USB_MOUNTABLE_FS = new Set(['ext4', 'exfat', 'vfat', 'ntfs', 'ntfs3', 'btrfs', 'xfs']);

function renderBlockChildren(
  children?: BlockDeviceInfo[],
  depth = 0,
  usbActions?: {
    isUsbRoot: boolean;
    readOnly: boolean;
    busyDevice: string | null;
    onMountUsb: (dev: string, label?: string) => void;
    onUnmountUsb: (mountPoint: string) => void;
  }
): React.ReactNode {
  if (!children || children.length === 0) return null;
  return (
    <div className="mt-2 space-y-1.5 border-l border-[var(--border-subtle)] pl-3">
      {children.map((child) => {
        const isUsbPart = Boolean(usbActions && (usbActions.isUsbRoot || child.rm || child.hotplug));
        const usbMountPath = child.mountpoints?.find((mp) => mp.startsWith('/mnt/kidea-usb/'));
        const hasAnyMount = Boolean(child.mountpoints && child.mountpoints.length > 0);
        const fsOk = child.fstype ? USB_MOUNTABLE_FS.has(child.fstype.toLowerCase()) : false;
        const canMount = isUsbPart && !hasAnyMount && fsOk && !(child.children && child.children.length > 0);
        return (
          <div key={`${depth}-${child.name}-${child['maj:min'] ?? ''}`} className="text-[11px] space-y-1">
            <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-[var(--text-secondary)]">
              <span className="font-mono text-[var(--text-primary)]">
                {child.name} <span className="text-[var(--text-muted)]">({child.type})</span>
                {child.label ? <span className="ml-1.5 text-[var(--accent)]">[{child.label}]</span> : null}
              </span>
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-mono">
                  {child['maj:min'] ? `${child['maj:min']} · ` : ''}
                  {child.fstype || '—'}
                  {child.size ? ` · ${formatBytes(child.size)}` : ''}
                </span>
                {usbActions && !usbActions.readOnly && canMount && (
                  <button
                    type="button"
                    disabled={usbActions.busyDevice !== null}
                    onClick={() => usbActions.onMountUsb(child.name, child.label)}
                    className="kidea-btn-secondary inline-flex items-center gap-1 px-2 py-0.5 text-[11px]"
                  >
                    <Usb className="w-3 h-3 text-[var(--accent)]" />
                    <span>{usbActions.busyDevice === child.name ? 'Memasang...' : 'Pasang USB'}</span>
                  </button>
                )}
                {usbActions && !usbActions.readOnly && usbMountPath && (
                  <button
                    type="button"
                    disabled={usbActions.busyDevice !== null}
                    onClick={() => usbActions.onUnmountUsb(usbMountPath)}
                    className="kidea-btn-secondary inline-flex items-center gap-1 px-2 py-0.5 text-[11px]"
                  >
                    <Unplug className="w-3 h-3 text-[var(--status-warning)]" />
                    <span>{usbActions.busyDevice === usbMountPath ? 'Melepas...' : 'Lepas Aman'}</span>
                  </button>
                )}
              </div>
            </div>
            {child.mountpoints && child.mountpoints.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {child.mountpoints.map((mp) => (
                  <span
                    key={mp}
                    className="font-mono px-1.5 py-0.5 rounded bg-[var(--bg-inset)] border border-[var(--border-subtle)] text-[var(--text-secondary)]"
                  >
                    {mp}
                  </span>
                ))}
              </div>
            )}
            {renderBlockChildren(child.children, depth + 1, usbActions)}
          </div>
        );
      })}
    </div>
  );
}

interface StorageViewProps {
  simpleMode: boolean;
  compact: boolean;
  readOnly: boolean;
  onToast: (level: 'success' | 'error' | 'info', text: string) => void;
}

export const StorageView: React.FC<StorageViewProps> = ({ compact, onToast, readOnly, simpleMode }) => {
  const [tab, setTab] = useState<'volumes' | 'files' | 'shares'>('volumes');
  const [overview, setOverview] = useState<StorageOverview | null>(null);
  const [loadingOverview, setLoadingOverview] = useState(true);
  const [err, setErr] = useState<string | null>(null);

  // File browser state
  const [currentPath, setCurrentPath] = useState('/');
  const [files, setFiles] = useState<FileItem[]>([]);
  const [folderVolume, setFolderVolume] = useState<StorageVolume | null | undefined>(undefined);
  const [loadingFiles, setLoadingFiles] = useState(false);
  const [showNewFolder, setShowNewFolder] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [editorFile, setEditorFile] = useState<{ path: string; content: string; isNew?: boolean } | null>(null);
  const [deleteFileTarget, setDeleteFileTarget] = useState<FileItem | null>(null);

  // Shares state
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [showAddShare, setShowAddShare] = useState(false);
  const [shareErr, setShareErr] = useState<string | null>(null);
  const [shareForm, setShareForm] = useState({
    name: '',
    path: '/Shared-Team',
    protocol: 'SMB',
    access: 'Read/Write',
    description: '',
    nfsClientsText: '192.168.0.0/16, 10.0.0.0/8',
  });
  const [showCreatePool, setShowCreatePool] = useState(false);
  const [poolForm, setPoolForm] = useState({
    name: 'nas-pool1',
    raidLevel: 'raid1' as 'raid0' | 'raid1' | 'raid5' | 'raid10',
    filesystem: 'ext4' as 'ext4' | 'btrfs',
    devices: [] as string[],
    confirmDestroy: false,
    password: '',
  });
  const [poolBusy, setPoolBusy] = useState(false);
  const [replaceTarget, setReplaceTarget] = useState<{ arrayDevice: string; removeDevice: string } | null>(null);
  const [replaceAddDev, setReplaceAddDev] = useState('');
  const [replacePassword, setReplacePassword] = useState('');
  const [replaceConfirm, setReplaceConfirm] = useState(false);
  const [deleteShareTarget, setDeleteShareTarget] = useState<ShareConfig | null>(null);
  const [smartMap, setSmartMap] = useState<Record<string, DiskSMARTData>>({});
  const [loadingSmart, setLoadingSmart] = useState(false);
  const [smartNote, setSmartNote] = useState<string | null>(null);
  const [usbBusy, setUsbBusy] = useState<string | null>(null);

  const loadSmart = async () => {
    setLoadingSmart(true);
    setSmartNote(null);
    try {
      const res = await api.getDiskSmart();
      const map: Record<string, DiskSMARTData> = {};
      for (const item of res.items ?? []) {
        map[item.device] = item;
      }
      setSmartMap(map);
      if (res.detail) setSmartNote(res.detail);
    } catch (e) {
      setSmartNote(e instanceof Error ? e.message : 'Gagal memeriksa status S.M.A.R.T.');
    } finally {
      setLoadingSmart(false);
    }
  };

  const handleMountUsb = async (dev: string, label?: string) => {
    setUsbBusy(dev);
    try {
      const res = await api.mountUsbDrive(dev, label);
      onToast('success', res.detail || `Drive ${dev} dipasang ke ${res.mountPoint}.`);
      await loadOverview();
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Gagal memasang drive USB.');
    } finally {
      setUsbBusy(null);
    }
  };

  const handleUnmountUsb = async (mountPoint: string) => {
    setUsbBusy(mountPoint);
    try {
      const res = await api.unmountUsbDrive(mountPoint);
      onToast('info', res.detail || `Drive USB dilepas dari ${mountPoint}.`);
      await loadOverview();
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Gagal melepas drive USB.');
    } finally {
      setUsbBusy(null);
    }
  };

  const loadOverview = async () => {
    setLoadingOverview(true);
    setErr(null);
    try {
      setOverview(await api.getStorageOverview());
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'Failed to load storage overview');
    } finally {
      setLoadingOverview(false);
    }
  };

  const loadFiles = async (p = currentPath) => {
    setLoadingFiles(true);
    try {
      const res = await api.listFiles(p);
      setCurrentPath(res.path);
      setFiles(res.items);
      setFolderVolume(res.volume ?? null);
    } catch (e) {
      onToast('error', e instanceof Error ? e.message : 'Failed to list directory');
    } finally {
      setLoadingFiles(false);
    }
  };

  useEffect(() => {
    loadOverview();
    if (!readOnly) loadFiles('/');
  }, [readOnly]);

  const handleCreateFolder = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newFolderName.trim()) return;
    const target = (currentPath === '/' ? '' : currentPath) + '/' + newFolderName.trim();
    await api.createFolder(target);
    setNewFolderName('');
    setShowNewFolder(false);
    onToast('success', `Folder ${target} created.`);
    loadFiles(currentPath);
  };

  const handleOpenFile = async (item: FileItem) => {
    try {
      const res = await api.readFile(item.path);
      setEditorFile({ path: item.path, content: res.content });
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Berkas tidak bisa dibuka.');
    }
  };

  const handleSaveFile = async () => {
    if (!editorFile || !editorFile.path.trim()) return;
    try {
      await api.writeFile(editorFile.path, editorFile.content);
      setEditorFile(null);
      onToast('success', 'Berkas disimpan.');
      loadFiles(currentPath);
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal menyimpan berkas.');
    }
  };

  const handleAddShare = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!shareForm.name.trim()) {
      setShareErr('Share name is required.');
      return;
    }
    setShareErr(null);
    try {
      const nfsClients = shareForm.protocol.includes('NFS')
        ? shareForm.nfsClientsText
            .split(/[,\s]+/)
            .map((s) => s.trim())
            .filter(Boolean)
        : undefined;
      const saved = await api.addShare({
        name: shareForm.name.trim(),
        path: shareForm.path.trim(),
        protocol: shareForm.protocol,
        access: shareForm.access,
        description: shareForm.description.trim(),
        nfsClients,
      });
      setShareForm({
        name: '',
        path: '/Shared-Team',
        protocol: 'SMB',
        access: 'Read/Write',
        description: '',
        nfsClientsText: '192.168.0.0/16, 10.0.0.0/8',
      });
      setShowAddShare(false);
      if (saved.smbSynced || saved.nfsSynced) {
        onToast('success', 'Konfigurasi folder bersama disinkronkan ke layanan host.');
      } else {
        onToast('info', saved.nfsError || saved.smbError || 'Folder tersimpan. Sinkronisasi layanan masih diperlukan.');
      }
      loadOverview();
    } catch (error) {
      setShareErr(error instanceof Error ? error.message : 'Gagal menyimpan folder bersama.');
    }
  };

  const handleCreatePool = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!poolForm.confirmDestroy || !poolForm.password.trim()) {
      onToast('error', 'Centang konfirmasi penghapusan disk dan isi kata sandi admin.');
      return;
    }
    setPoolBusy(true);
    try {
      const res = await api.createStoragePool(poolForm);
      onToast('success', res.detail);
      setShowCreatePool(false);
      setPoolForm({
        name: 'nas-pool1',
        raidLevel: 'raid1',
        filesystem: 'ext4',
        devices: [],
        confirmDestroy: false,
        password: '',
      });
      loadOverview();
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal membuat storage pool.');
    } finally {
      setPoolBusy(false);
    }
  };

  const handleReplacePoolDisk = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!replaceTarget || !replaceAddDev || !replaceConfirm || !replacePassword.trim()) {
      onToast('error', 'Pilih disk pengganti, centang konfirmasi, dan masukkan kata sandi admin.');
      return;
    }
    setPoolBusy(true);
    try {
      const res = await api.replacePoolDisk({
        arrayDevice: replaceTarget.arrayDevice,
        removeDevice: replaceTarget.removeDevice || undefined,
        addDevice: replaceAddDev,
        confirmDestroy: replaceConfirm,
        password: replacePassword,
      });
      onToast('success', res.detail);
      setReplaceTarget(null);
      setReplaceAddDev('');
      setReplacePassword('');
      setReplaceConfirm(false);
      loadOverview();
    } catch (err) {
      onToast('error', err instanceof Error ? err.message : 'Gagal mengganti disk pool.');
    } finally {
      setPoolBusy(false);
    }
  };

  const copyText = (id: string, text: string) => {
    navigator.clipboard?.writeText(text);
    setCopiedId(id);
    onToast('info', 'Mount path copied.');
    setTimeout(() => setCopiedId(null), 1500);
  };

  const smbStatus = overview?.smbStatus;
  const smbLive = Boolean(smbStatus?.helperAvailable && smbStatus?.installed && smbStatus?.running);
  const nfsStatus = overview?.nfsStatus;
  const nfsLive = Boolean(nfsStatus?.helperAvailable && nfsStatus?.installed && nfsStatus?.running);
  const unusedPhysicalDisks = useMemo(() => {
    const drives = overview?.physicalDrives ?? [];
    const hasAnyMount = (d: PhysicalDrive): boolean => {
      if ((d.mountpoints ?? []).some((m: string) => Boolean(m && m.trim()))) return true;
      const walk = (ch?: BlockDeviceInfo[]): boolean =>
        (ch ?? []).some((c) => (c.mountpoints ?? []).some((m: string) => Boolean(m && m.trim())) || walk(c.children));
      return walk(d.children);
    };
    return drives.filter((d) => !hasAnyMount(d) && !d.rm);
  }, [overview?.physicalDrives]);

  const shareColumns = useMemo<ColumnDef<ShareConfig>[]>(
    () => [
      {
        id: 'name',
        header: 'Share',
        accessor: (s) => s.name,
        render: (s) => (
          <div>
            <div className="font-medium text-[var(--text-primary)]">{s.name}</div>
            <div className="text-xs font-mono text-[var(--text-secondary)]">{s.path}</div>
          </div>
        ),
      },
      {
        id: 'access',
        header: 'Access & Users',
        accessor: (s) => s.access,
        render: (s) => (
          <div>
            <div className="text-[var(--text-secondary)]">{s.access}</div>
            <div className="text-[11px] text-[var(--text-muted)]">
              {s.allowedUsers && s.allowedUsers.length > 0 ? s.allowedUsers.join(', ') : 'Belum ada pengguna'}
            </div>
          </div>
        ),
      },
      {
        id: 'mount',
        header: 'SMB Endpoint',
        accessor: (s) => s.mountWin,
        render: (s) => {
          const activeInSamba = (smbStatus?.activeShares ?? []).some(
            (n) => n.toLowerCase() === s.name.toLowerCase()
          );
          const published = smbLive && s.enabled && (s.allowedUsers?.length ?? 0) > 0 && activeInSamba;
          return (
            <div className="inline-flex items-center gap-1.5 font-mono text-[11px] text-[var(--accent)]">
              <span className={published ? '' : 'text-[var(--text-muted)]'}>
                {published ? s.mountWin : `${s.mountWin} (belum aktif)`}
              </span>
              {published && (
                <button
                  onClick={() => copyText(s.id, s.mountWin)}
                  className="p-0.5 rounded hover:bg-[var(--bg-hover)] text-[var(--text-secondary)]"
                  title="Copy SMB path"
                >
                  {copiedId === s.id ? (
                    <Check className="w-3 h-3 text-[var(--status-success)]" />
                  ) : (
                    <Copy className="w-3 h-3" />
                  )}
                </button>
              )}
            </div>
          );
        },
      },
      {
        id: 'enabled',
        header: 'Status',
        accessor: (s) => (s.enabled ? 'active' : 'disabled'),
        render: (s) => {
          const activeInSamba = (smbStatus?.activeShares ?? []).some(
            (n) => n.toLowerCase() === s.name.toLowerCase()
          );
          const published = smbLive && s.enabled && (s.allowedUsers?.length ?? 0) > 0 && activeInSamba;
          return (
            <button
              onClick={async () => {
                await api.toggleShare(s.id);
                loadOverview();
              }}
              className={`px-2 py-0.5 rounded text-[11px] font-medium ${
                published
                  ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                  : s.enabled
                  ? 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                  : 'bg-[var(--bg-elevated)] text-[var(--text-secondary)]'
              }`}
            >
              {published ? 'Aktif (SMB)' : s.enabled ? 'Tersimpan (SMB off)' : 'Disabled'}
            </button>
          );
        },
      },
      {
        id: 'actions',
        header: 'Actions',
        sortable: false,
        align: 'right',
        accessor: (s) => s.id,
        render: (s) => (
          <button
            onClick={() => setDeleteShareTarget(s)}
            className="p-1.5 rounded hover:bg-[var(--status-danger-bg)] text-[var(--text-secondary)] hover:text-[var(--status-danger)]"
            title="Remove share"
          >
            <Trash2 className="w-3.5 h-3.5" />
          </button>
        ),
      },
    ],
    [copiedId, smbLive, smbStatus]
  );

  const fileColumns = useMemo<ColumnDef<FileItem>[]>(
    () => [
      {
        id: 'name',
        header: 'Name',
        accessor: (f) => `${f.isDir ? '0' : '1'}_${f.name.toLowerCase()}`,
        render: (f) => (
          <button
            onClick={() => (f.isDir ? loadFiles(f.path) : handleOpenFile(f))}
            className="flex items-center gap-2.5 text-left hover:underline"
          >
            {f.isDir ? (
              <Folder className="w-4 h-4 text-[var(--status-warning)] shrink-0" />
            ) : (
              <FileText className="w-4 h-4 text-[var(--accent)] shrink-0" />
            )}
            <span className="font-medium text-[var(--text-primary)]">{f.name}</span>
          </button>
        ),
      },
      {
        id: 'size',
        header: 'Size',
        accessor: (f) => (f.isDir ? -1 : f.sizeBytes),
        render: (f) => (
          <span className="font-mono text-[11px] text-[var(--text-secondary)]">
            {f.isDir ? 'DIR' : formatBytes(f.sizeBytes)}
          </span>
        ),
      },
      {
        id: 'perms',
        header: 'Permissions',
        accessor: (f) => f.permissions,
        render: (f) => (
          <span className="font-mono text-[11px] text-[var(--text-muted)]">{f.permissions}</span>
        ),
      },
      {
        id: 'modified',
        header: 'Modified',
        accessor: (f) => f.modifiedAt,
        render: (f) => (
          <span className="font-mono text-[11px] text-[var(--text-secondary)]">{f.modifiedAt}</span>
        ),
      },
      {
        id: 'actions',
        header: 'Actions',
        sortable: false,
        align: 'right',
        accessor: (f) => f.path,
        render: (f) => (
          <div className="flex items-center justify-end gap-1">
            <DownloadButton item={f} />
            {f.isDir && (
              <button
                onClick={() => loadFiles(f.path)}
                className="p-1 rounded hover:bg-[var(--bg-elevated)] text-[var(--text-secondary)]"
                title="Open directory"
              >
                <ChevronRight className="w-3.5 h-3.5" />
              </button>
            )}
            {canRemoveItem(f, simpleMode) && <button
              onClick={() => setDeleteFileTarget(f)}
              className="p-1 rounded hover:bg-[var(--status-danger-bg)] text-[var(--text-secondary)] hover:text-[var(--status-danger)]"
              title="Hapus"
            >
              <Trash2 className="w-3.5 h-3.5" />
            </button>}
          </div>
        ),
      },
    ],
    [simpleMode]
  );

  if (loadingOverview && !overview) return <div className="p-5"><TableSkeleton /></div>;
  if (err && !overview) return <div className="p-5"><ErrorState message={err} onRetry={loadOverview} /></div>;

  const caps = overview?.capabilities;
  const showSmartAndUsb = caps ? caps.smart || caps.usbPassthrough : true;
  const showRaid = Boolean(caps?.raid);
  const smbSupported = caps ? caps.smbPort445 : true;

  const breadcrumbs = currentPath.split('/').filter(Boolean);

  return (
    <div className="p-4 md:p-6 space-y-6 max-w-[1600px] mx-auto">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-medium text-[var(--text-primary)]">Storage & NAS</h1>
          <p className="text-xs text-[var(--text-secondary)]">
            Pantau disk, kelola berkas NAS, dan sinkronkan folder berbagi SMB sesuai ketersediaan layanan Samba.
          </p>
        </div>

        <div className="inline-flex flex-wrap bg-[var(--bg-inset)] border border-[var(--border-default)] p-1 rounded-lg text-xs">
          {[
            { id: 'volumes', label: showRaid ? 'Volumes & Pools' : 'Volumes & Disk' },
            { id: 'files', label: 'File Browser' },
            { id: 'shares', label: 'Folder bersama (SMB & NFS)' },
          ].filter(t => !readOnly || t.id === 'volumes').map((t) => (
            <button
              key={t.id}
              onClick={() => setTab(t.id as typeof tab)}
              className={`px-3 py-1.5 rounded-md font-medium ${
                tab === t.id
                  ? 'kidea-tab-active'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      {/* Host Capability Notice for VM / Desktop / WSL2 */}
      {caps?.hostMode === 'vm-desktop' && caps.notice && (
        <div
          role="status"
          className="kidea-panel border border-[var(--border-default)] bg-[var(--bg-inset)] px-4 py-3 text-xs text-[var(--text-secondary)]"
        >
          {caps.notice}
        </div>
      )}

      {/* TAB 1: Volumes & Pools */}
      {tab === 'volumes' && overview && (
        <div className="space-y-4">
          <div className="kidea-panel overflow-hidden">
            <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex flex-wrap items-center justify-between gap-2 text-xs font-medium text-[var(--text-primary)]">
              <span className="inline-flex items-center gap-2">
                <Database className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                Volume NAS Aktif (`/nas`)
              </span>
              {overview.nasVolume && (
                <span
                  className={`px-2 py-0.5 rounded text-[11px] font-medium ${
                    overview.nasVolume.readOnly
                      ? 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                      : 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                  }`}
                >
                  {overview.nasVolume.readOnly ? 'Hanya Baca' : 'Siap Tulis'}
                </span>
              )}
            </div>
            {overview.nasVolume ? (
              <div className="p-4 grid grid-cols-2 md:grid-cols-4 gap-3 text-xs">
                <div>
                  <div className="text-[11px] text-[var(--text-muted)]">Siap Unggah</div>
                  <div className="font-semibold tabular-nums text-[var(--text-primary)] mt-0.5">
                    {formatBytes(overview.nasVolume.uploadBytes)}
                  </div>
                </div>
                <div>
                  <div className="text-[11px] text-[var(--text-muted)]">Bebas / Total</div>
                  <div className="font-medium tabular-nums text-[var(--text-primary)] mt-0.5">
                    {formatBytes(overview.nasVolume.freeBytes)} / {formatBytes(overview.nasVolume.totalBytes)}
                  </div>
                </div>
                <div>
                  <div className="text-[11px] text-[var(--text-muted)]">Ruang Pengaman</div>
                  <div className="font-medium tabular-nums text-[var(--text-secondary)] mt-0.5">
                    {formatBytes(overview.nasVolume.reserveBytes)}
                  </div>
                </div>
                <div>
                  <div className="text-[11px] text-[var(--text-muted)]">Mount · FS · Device</div>
                  <div className="font-mono text-[11px] text-[var(--text-secondary)] mt-0.5 break-all">
                    {overview.nasVolume.mountPoint || '—'} · {overview.nasVolume.filesystem || '—'}
                    {overview.nasVolume.device ? ` · ${overview.nasVolume.device}` : ''} ({overview.nasVolume.deviceId})
                  </div>
                </div>
              </div>
            ) : (
              <p className="p-4 text-xs text-[var(--text-secondary)]">
                Kapasitas volume NAS tidak dapat diperiksa.
              </p>
            )}
          </div>

          <div className="kidea-panel overflow-hidden">
            <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex items-center gap-2 text-xs font-medium text-[var(--text-primary)]">
              <HardDrive className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
              Physical Disks & Mounts
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-[var(--border-default)] bg-[var(--bg-inset)] text-xs font-medium text-[var(--text-secondary)]">
                    <th className="py-2 px-4">Device</th>
                    <th className="py-2 px-4">Mount Point</th>
                    <th className="py-2 px-4">Filesystem</th>
                    <th className="py-2 px-4">Used / Total</th>
                    <th className="py-2 px-4">Usage</th>
                    <th className="py-2 px-4">Temp</th>
                    <th className="py-2 px-4">Health</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border-subtle)]">
                  {overview.disks.map((d) => (
                    <tr key={d.mountPoint} className="hover:bg-[var(--bg-hover)]">
                      <td className="py-2.5 px-4 font-mono font-medium text-[var(--text-primary)]">
                        {d.device}
                      </td>
                      <td className="py-2.5 px-4 font-mono text-[var(--text-secondary)]">
                        {d.mountPoint}
                      </td>
                      <td className="py-2.5 px-4 font-mono text-[var(--text-secondary)]">
                        {d.filesystem}
                      </td>
                      <td className="py-2.5 px-4 font-mono text-[var(--text-primary)]">
                        {formatBytes(d.usedBytes)} / {formatBytes(d.totalBytes)}
                      </td>
                      <td className="py-2.5 px-4 w-44">
                        <div className="flex items-center gap-2">
                          <div className="flex-1 h-1.5 rounded-sm bg-[var(--bg-hover)] overflow-hidden">
                            <div
                              className={`h-full ${
                                d.usedPercent > 90 ? 'bg-[var(--status-danger)]' : 'bg-[var(--accent)]'
                              }`}
                              style={{ width: `${Math.min(100, d.usedPercent)}%` }}
                            />
                          </div>
                          <span className="font-mono text-[11px] w-10 text-right">
                            {d.usedPercent.toFixed(1)}%
                          </span>
                        </div>
                      </td>
                      <td className="py-2.5 px-4 font-mono text-[var(--text-secondary)]">
                        {d.temperature !== undefined ? `${d.temperature}°C` : 'N/A'}
                      </td>
                      <td className="py-2.5 px-4">
                        <span className="px-2 py-0.5 rounded text-[11px] font-medium bg-[var(--status-success-bg)] text-[var(--status-success)]">
                          {d.health}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          {showSmartAndUsb && (
          <div className="kidea-panel overflow-hidden">
            <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex flex-wrap items-center justify-between gap-2 text-xs font-medium text-[var(--text-primary)]">
              <span className="inline-flex items-center gap-2">
                <Database className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                <span>Physical drives, S.M.A.R.T & USB Eksternal</span>
              </span>
              {(!caps || caps.smart) && (
                <button
                  type="button"
                  disabled={loadingSmart}
                  onClick={loadSmart}
                  className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 py-1 text-[11px]"
                >
                  <Activity className="w-3.5 h-3.5 text-[var(--accent)]" strokeWidth={1.6} />
                  <span>{loadingSmart ? 'Memeriksa...' : 'Periksa S.M.A.R.T'}</span>
                </button>
              )}
            </div>
            {smartNote && (
              <div className="px-4 py-2 border-b border-[var(--border-subtle)] bg-[var(--bg-inset)] text-[11px] text-[var(--text-secondary)]">
                {smartNote}
              </div>
            )}
            <div className="divide-y divide-[var(--border-subtle)]">
              {overview.physicalDrives === null && <p className="p-4 text-xs">Inventaris disk tidak tersedia.</p>}
              {overview.physicalDrives?.length === 0 && <p className="p-4 text-xs">Tidak ada disk terdeteksi.</p>}
              {overview.physicalDrives?.map(d => {
                const sm = smartMap[d.name];
                const smBadge = sm ? smartBadgeLabel(sm) : null;
                const isUsbRoot = d.tran?.toLowerCase() === 'usb' || Boolean(d.rm) || Boolean(d.hotplug);
                return (
                <div key={d.name} className="p-4 text-xs space-y-1.5">
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <strong>{d.model || d.name}</strong>
                      {isUsbRoot && (
                        <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-[var(--accent-subtle)] text-[var(--accent)] text-[11px] font-medium">
                          <Usb className="w-3 h-3" /> USB
                        </span>
                      )}
                      {smBadge && (
                        <span className={`px-2 py-0.5 rounded text-[11px] font-medium ${smBadge.cls}`}>
                          {smBadge.label}
                        </span>
                      )}
                    </div>
                    <span className="font-mono">/dev/{d.name} {d['maj:min'] ? `(${d['maj:min']})` : ''}</span>
                    <span>{d.tran?.toUpperCase() || '—'} · {d.rota ? 'Rotasional' : 'Nonrotasional'}</span>
                    <span className="font-mono">{formatBytes(d.size)}</span>
                  </div>
                  {sm && (
                    <div className="flex flex-wrap items-center gap-3 text-[11px] text-[var(--text-secondary)]">
                      {sm.temperatureC !== undefined && <span className="font-mono">Suhu: {sm.temperatureC}°C</span>}
                      {sm.powerOnHours !== undefined && <span className="font-mono">Nyala: {sm.powerOnHours} jam</span>}
                      {sm.reallocatedSectors !== undefined && <span className="font-mono">Reallocated: {sm.reallocatedSectors}</span>}
                      {sm.wearLevelPct !== undefined && <span className="font-mono">Keausan SSD: {sm.wearLevelPct}%</span>}
                      {sm.detail && <span>{sm.detail}</span>}
                    </div>
                  )}
                  {d.mountpoints && d.mountpoints.length > 0 && (
                    <div className="flex flex-wrap gap-1.5">
                      {d.mountpoints.map((mp) => (
                        <span
                          key={mp}
                          className="font-mono text-[11px] px-1.5 py-0.5 rounded bg-[var(--bg-inset)] border border-[var(--border-subtle)] text-[var(--text-secondary)]"
                        >
                          {mp}
                        </span>
                      ))}
                    </div>
                  )}
                  {renderBlockChildren(d.children, 0, {
                    isUsbRoot,
                    readOnly,
                    busyDevice: usbBusy,
                    onMountUsb: handleMountUsb,
                    onUnmountUsb: handleUnmountUsb,
                  })}
                </div>
                );
              })}
              {showRaid && (
                <div className="p-4 space-y-3 bg-[var(--bg-inset)]/40">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <div className="text-xs font-medium text-[var(--text-primary)]">
                        Storage Pool & Multi-Disk RAID ({overview.pools.length})
                      </div>
                      <div className="kidea-caption">
                        Deteksi otomatis Linux mdadm/ZFS. Disk kosong tersedia untuk pool baru: {unusedPhysicalDisks.length}
                      </div>
                    </div>
                    {!readOnly && (
                      <button
                        type="button"
                        disabled={unusedPhysicalDisks.length < 2}
                        onClick={() => setShowCreatePool((v) => !v)}
                        className="kidea-btn-secondary inline-flex items-center gap-1.5 px-2.5 py-1 text-xs disabled:opacity-45"
                        title={
                          unusedPhysicalDisks.length < 2
                            ? 'Diperlukan minimal 2 disk fisik kosong (belum ter-mount)'
                            : 'Buat pool RAID multi-disk baru'
                        }
                      >
                        <Plus className="w-3.5 h-3.5" strokeWidth={1.5} />
                        <span>Buat Pool RAID</span>
                      </button>
                    )}
                  </div>

                  {showCreatePool && !readOnly && (
                    <form onSubmit={handleCreatePool} className="kidea-panel p-3.5 space-y-3 text-xs">
                      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                        <div>
                          <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Nama Pool</label>
                          <input
                            value={poolForm.name}
                            onChange={(e) => setPoolForm({ ...poolForm, name: e.target.value })}
                            className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
                          />
                        </div>
                        <div>
                          <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Level RAID</label>
                          <select
                            value={poolForm.raidLevel}
                            onChange={(e) => setPoolForm({ ...poolForm, raidLevel: e.target.value as 'raid0' | 'raid1' | 'raid5' | 'raid10' })}
                            className="kidea-input w-full px-2.5 py-1.5 text-xs"
                          >
                            <option value="raid1">RAID 1 — Mirroring (min. 2 disk)</option>
                            <option value="raid5">RAID 5 — Paritas Tunggal (min. 3 disk)</option>
                            <option value="raid10">RAID 10 — Mirror + Stripe (min. 4 disk)</option>
                            <option value="raid0">RAID 0 — Stripe tanpa redundansi (min. 2 disk)</option>
                          </select>
                        </div>
                        <div>
                          <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Filesystem</label>
                          <select
                            value={poolForm.filesystem}
                            onChange={(e) => setPoolForm({ ...poolForm, filesystem: e.target.value as 'ext4' | 'btrfs' })}
                            className="kidea-input w-full px-2.5 py-1.5 text-xs"
                          >
                            <option value="ext4">ext4 (stabil & umum)</option>
                            <option value="btrfs">Btrfs (snapshot & checksum)</option>
                          </select>
                        </div>
                      </div>
                      <div className="space-y-1">
                        <div className="text-[11px] text-[var(--text-secondary)]">Pilih Disk Fisik Kosong:</div>
                        <div className="flex flex-wrap gap-2">
                          {unusedPhysicalDisks.map((d) => {
                            const devPath = d.name.startsWith('/dev/') ? d.name : `/dev/${d.name}`;
                            const checked = poolForm.devices.includes(devPath);
                            return (
                              <label
                                key={devPath}
                                className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded border border-[var(--border-default)] bg-[var(--bg-inset)] cursor-pointer font-mono text-[11px]"
                              >
                                <input
                                  type="checkbox"
                                  checked={checked}
                                  onChange={(e) =>
                                    setPoolForm((prev) => ({
                                      ...prev,
                                      devices: e.target.checked
                                        ? [...prev.devices, devPath]
                                        : prev.devices.filter((x) => x !== devPath),
                                    }))
                                  }
                                />
                                <span>{devPath}</span>
                              </label>
                            );
                          })}
                        </div>
                      </div>
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 items-center">
                        <label className="inline-flex items-center gap-2 text-[11px] text-[var(--status-danger)]">
                          <input
                            type="checkbox"
                            checked={poolForm.confirmDestroy}
                            onChange={(e) => setPoolForm({ ...poolForm, confirmDestroy: e.target.checked })}
                          />
                          <span>Saya paham seluruh isi disk terpilih akan dihapus permanen.</span>
                        </label>
                        <input
                          type="password"
                          value={poolForm.password}
                          onChange={(e) => setPoolForm({ ...poolForm, password: e.target.value })}
                          placeholder="Kata sandi admin untuk konfirmasi"
                          className="kidea-input w-full px-2.5 py-1.5 text-xs"
                        />
                      </div>
                      <div className="flex justify-end gap-2">
                        <button type="button" onClick={() => setShowCreatePool(false)} className="kidea-btn-secondary px-3 py-1.5 text-xs">
                          Batal
                        </button>
                        <button type="submit" disabled={poolBusy} className="kidea-btn-primary px-3 py-1.5 text-xs disabled:opacity-45">
                          {poolBusy ? 'Membuat Pool...' : 'Buat Storage Pool'}
                        </button>
                      </div>
                    </form>
                  )}

                  {overview.pools.length === 0 ? (
                    <div className="text-xs text-[var(--text-muted)]">
                      Belum ada array RAID atau pool multi-disk aktif di host ini. Tambahkan minimal 2 disk fisik kosong untuk membuat RAID 1/5/10.
                    </div>
                  ) : (
                    <div className="space-y-2.5">
                      {overview.pools.map((p) => {
                        const badgeClass =
                          p.status === 'online'
                            ? 'bg-[var(--status-success-bg)] text-[var(--status-success)]'
                            : p.status === 'rebuilding'
                              ? 'bg-[var(--status-warning-bg)] text-[var(--status-warning)]'
                              : 'bg-[var(--status-danger-bg)] text-[var(--status-danger)]';
                        const faulty = (p.members ?? []).find((m) => m.state === 'faulty');
                        return (
                          <div key={p.id} className="kidea-panel p-3.5 space-y-2 text-xs">
                            <div className="flex flex-wrap items-center justify-between gap-3">
                              <div>
                                <div className="font-mono font-medium text-[var(--text-primary)]">
                                  {p.name} {p.arrayDevice ? `(${p.arrayDevice})` : ''}
                                </div>
                                <div className="text-[11px] text-[var(--text-secondary)] mt-0.5">
                                  {p.raidLevel} · {p.filesystem} · {p.diskCount} disk
                                  {p.totalBytes ? ` · terpakai ${(p.usedPercent ?? 0).toFixed(1)}%` : ''}
                                  {p.rebuildPercent != null ? ` · rebuild ${p.rebuildPercent.toFixed(1)}%` : ''}
                                </div>
                              </div>
                              <div className="flex flex-wrap items-center gap-2">
                                <span className="font-mono text-[11px] text-[var(--text-secondary)] bg-[var(--bg-inset)] px-2 py-0.5 rounded border border-[var(--border-subtle)]">
                                  {p.mountPath}
                                </span>
                                <span className={`px-2 py-0.5 rounded text-[11px] font-medium ${badgeClass}`}>
                                  {p.status}
                                </span>
                                {!readOnly && p.degraded && p.arrayDevice?.startsWith('/dev/md') && (
                                  <button
                                    type="button"
                                    onClick={() =>
                                      setReplaceTarget({
                                        arrayDevice: p.arrayDevice!,
                                        removeDevice: faulty?.device || '',
                                      })
                                    }
                                    className="kidea-btn-primary px-2.5 py-1 text-[11px]"
                                  >
                                    Ganti Disk
                                  </button>
                                )}
                              </div>
                            </div>
                            {p.members && p.members.length > 0 && (
                              <div className="flex flex-wrap gap-1.5">
                                {p.members.map((m) => (
                                  <span
                                    key={`${m.device}-${m.slot}`}
                                    className="font-mono text-[10px] px-2 py-0.5 rounded bg-[var(--bg-inset)] border border-[var(--border-subtle)] text-[var(--text-secondary)]"
                                  >
                                    {m.device} [{m.state}]
                                  </span>
                                ))}
                              </div>
                            )}
                            {p.detail && <div className="text-[11px] text-[var(--text-muted)]">{p.detail}</div>}
                          </div>
                        );
                      })}
                    </div>
                  )}

                  {replaceTarget && !readOnly && (
                    <form onSubmit={handleReplacePoolDisk} className="kidea-panel p-3.5 space-y-2.5 text-xs border-[var(--status-warning)]">
                      <div className="font-medium text-[var(--text-primary)]">
                        Ganti Disk pada {replaceTarget.arrayDevice}
                        {replaceTarget.removeDevice ? ` (melepas ${replaceTarget.removeDevice})` : ''}
                      </div>
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                        <select
                          value={replaceAddDev}
                          onChange={(e) => setReplaceAddDev(e.target.value)}
                          className="kidea-input px-2.5 py-1.5 text-xs font-mono"
                        >
                          <option value="">-- Pilih disk pengganti kosong --</option>
                          {unusedPhysicalDisks.map((d) => {
                            const devPath = d.name.startsWith('/dev/') ? d.name : `/dev/${d.name}`;
                            return (
                              <option key={devPath} value={devPath}>
                                {devPath}
                              </option>
                            );
                          })}
                        </select>
                        <input
                          type="password"
                          value={replacePassword}
                          onChange={(e) => setReplacePassword(e.target.value)}
                          placeholder="Kata sandi admin"
                          className="kidea-input px-2.5 py-1.5 text-xs"
                        />
                      </div>
                      <label className="inline-flex items-center gap-2 text-[11px] text-[var(--status-danger)]">
                        <input
                          type="checkbox"
                          checked={replaceConfirm}
                          onChange={(e) => setReplaceConfirm(e.target.checked)}
                        />
                        <span>Konfirmasi disk pengganti akan disinkronkan ulang ke array RAID.</span>
                      </label>
                      <div className="flex justify-end gap-2">
                        <button type="button" onClick={() => setReplaceTarget(null)} className="kidea-btn-secondary px-3 py-1 text-xs">
                          Batal
                        </button>
                        <button type="submit" disabled={poolBusy} className="kidea-btn-primary px-3 py-1 text-xs">
                          Mulai Rebuild Disk
                        </button>
                      </div>
                    </form>
                  )}
                </div>
              )}
            </div>
          </div>
          )}
        </div>
      )}

      {/* TAB 2: File Browser */}
      {!readOnly && tab === 'files' && (
        <div className="space-y-3">
          <div className="kidea-panel p-3 flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-1 text-xs font-mono overflow-x-auto">
              {currentPath !== '/' && (
                <button
                  onClick={() => {
                    const parts = currentPath.split('/').filter(Boolean);
                    parts.pop();
                    loadFiles('/' + parts.join('/'));
                  }}
                  className="kidea-btn-secondary p-1 mr-1"
                  title="Up one level"
                >
                  <ArrowLeft className="w-3.5 h-3.5" />
                </button>
              )}
              <button
                onClick={() => loadFiles('/')}
                className="px-2 py-1 rounded hover:bg-[var(--bg-hover)] text-[var(--accent)] font-medium"
              >
                /nas
              </button>
              {breadcrumbs.map((seg, idx) => {
                const target = '/' + breadcrumbs.slice(0, idx + 1).join('/');
                return (
                  <React.Fragment key={target}>
                    <ChevronRight className="w-3.5 h-3.5 text-[var(--text-muted)] shrink-0" />
                    <button
                      onClick={() => loadFiles(target)}
                      className="px-2 py-1 rounded hover:bg-[var(--bg-hover)] text-[var(--text-primary)]"
                    >
                      {seg}
                    </button>
                  </React.Fragment>
                );
              })}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <UploadButton folder={currentPath} volume={folderVolume} onRefresh={() => loadFiles()} disabled={loadingFiles} />
              <button
                disabled={Boolean(folderVolume?.readOnly)}
                onClick={() => setShowNewFolder((v) => !v)}
                className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-45"
              >
                <FolderPlus className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
                Folder Baru
              </button>
              <button
                disabled={Boolean(folderVolume?.readOnly)}
                onClick={() =>
                  setEditorFile({
                    path: (currentPath === '/' ? '' : currentPath) + '/note.txt',
                    content: '',
                    isNew: true,
                  })
                }
                className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs disabled:opacity-45"
              >
                <FilePlus className="w-4 h-4" strokeWidth={1.5} />
                Berkas Baru
              </button>
              <button
                onClick={() => loadFiles(currentPath)}
                className="kidea-btn-secondary p-1.5"
                title="Refresh"
              >
                <RefreshCw className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
              </button>
            </div>
          </div>

          <VolumeCapacityBanner volume={folderVolume} detailed />

          {showNewFolder && (
            <form onSubmit={handleCreateFolder} className="kidea-panel p-3 flex items-center gap-2">
              <input
                autoFocus
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder="Folder name..."
                className="kidea-input flex-1 px-3 py-1.5 text-xs"
              />
              <button type="submit" className="kidea-btn-primary px-3 py-1.5 text-xs font-medium">
                Create
              </button>
              <button
                type="button"
                onClick={() => setShowNewFolder(false)}
                className="kidea-btn-secondary px-3 py-1.5 text-xs"
              >
                Cancel
              </button>
            </form>
          )}

          <DataTable
            data={files}
            columns={fileColumns}
            rowKey={(f) => f.path}
            loading={loadingFiles}
            compact={compact}
            searchPlaceholder="Filter files in current directory..."
            emptyTitle="Empty directory"
            emptyDescription="Create a folder or file to start organizing NAS storage."
          />
        </div>
      )}

      {/* TAB 3: Network Shares */}
      {!readOnly && tab === 'shares' && overview && (
        <div className="space-y-3">
          {!smbSupported && (
            <div
              role="status"
              className="kidea-panel border border-[var(--status-warning)]/40 bg-[var(--status-warning-bg)] px-4 py-3 text-xs text-[var(--text-primary)]"
            >
              SMB port 445 tidak tersedia pada mode host saat ini ({caps?.virtualization || caps?.hostMode}). Gunakan tab <strong>File Browser</strong> atau menu <strong>File Saya</strong> untuk transfer berkas melalui web.
            </div>
          )}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs text-[var(--text-secondary)] inline-flex items-center gap-2">
              <Share2 className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
              <span>
                Berbagi folder melalui SMB & NFS ·{' '}
                {smbLive
                  ? `Samba aktif (${smbStatus?.shareCount ?? 0} share)`
                  : smbStatus?.detail || 'SMB belum aktif'}
                {' · '}
                {nfsLive
                  ? `NFS aktif (${nfsStatus?.exportCount ?? 0} ekspor)`
                  : nfsStatus?.installed
                    ? 'NFS terpasang (belum aktif)'
                    : 'NFS belum terpasang'}
              </span>
            </span>
            <div className="flex flex-wrap items-center gap-2">
              {smbStatus?.helperAvailable && smbStatus?.installed && (
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      await api.syncSMBShares();
                      onToast('success', 'Konfigurasi SMB disinkronkan.');
                      loadOverview();
                    } catch (e) {
                      onToast('error', e instanceof Error ? e.message : 'Gagal sinkronisasi SMB.');
                    }
                  }}
                  className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
                >
                  <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
                  <span>Sync SMB</span>
                </button>
              )}
              {nfsStatus?.helperAvailable && nfsStatus?.installed && (
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      const res = await api.syncNFSShares();
                      onToast('success', res.detail || 'Ekspor NFS disinkronkan via exportfs.');
                      loadOverview();
                    } catch (e) {
                      onToast('error', e instanceof Error ? e.message : 'Gagal sinkronisasi NFS.');
                    }
                  }}
                  className="kidea-btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
                >
                  <RefreshCw className="w-3.5 h-3.5" strokeWidth={1.5} />
                  <span>Sync NFS</span>
                </button>
              )}
              <button
                onClick={() => setShowAddShare((v) => !v)}
                className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
              >
                <Plus className="w-4 h-4" strokeWidth={1.5} />
                Add Share
              </button>
            </div>
          </div>

          {showAddShare && (
            <form onSubmit={handleAddShare} className="kidea-panel p-4 space-y-3">
              {shareErr && (
                <div className="px-3 py-2 rounded bg-[var(--status-danger-bg)] text-xs text-[var(--status-danger)]">
                  {shareErr}
                </div>
              )}
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 items-end">
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Share Name *</label>
                  <input
                    value={shareForm.name}
                    onChange={(e) => setShareForm({ ...shareForm, name: e.target.value })}
                    placeholder="Engineering"
                    className="kidea-input w-full px-2.5 py-1.5 text-xs"
                  />
                </div>
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">NAS Path</label>
                  <input
                    value={shareForm.path}
                    onChange={(e) => setShareForm({ ...shareForm, path: e.target.value })}
                    className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Protokol</label>
                  <select
                    value={shareForm.protocol}
                    onChange={(e) => setShareForm({ ...shareForm, protocol: e.target.value })}
                    className="kidea-input w-full px-2.5 py-1.5 text-xs"
                  >
                    <option value="SMB">SMB (Windows / macOS / HP)</option>
                    <option value="NFS">NFS (Linux / Proxmox / Server)</option>
                    <option value="SMB + NFS">SMB + NFS</option>
                  </select>
                </div>
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">Access</label>
                  <select
                    value={shareForm.access}
                    onChange={(e) => setShareForm({ ...shareForm, access: e.target.value })}
                    className="kidea-input w-full px-2.5 py-1.5 text-xs"
                  >
                    <option value="Read/Write">Read/Write</option>
                    <option value="Read-Only">Read-Only</option>
                  </select>
                </div>
                <button type="submit" className="kidea-btn-primary py-1.5 px-3 text-xs font-medium">
                  Save Share
                </button>
              </div>
              {shareForm.protocol.includes('NFS') && (
                <div>
                  <label className="block text-[11px] text-[var(--text-secondary)] mb-1">
                    Subnet / IP Klien NFS yang Diizinkan (dipisah koma, hindari *)
                  </label>
                  <input
                    value={shareForm.nfsClientsText}
                    onChange={(e) => setShareForm({ ...shareForm, nfsClientsText: e.target.value })}
                    placeholder="192.168.1.0/24, 10.0.0.0/8"
                    className="kidea-input w-full px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
              )}
            </form>
          )}

          <DataTable
            data={overview.shares ?? []}
            columns={shareColumns}
            rowKey={(s) => s.id}
            compact={compact}
            searchPlaceholder="Filter shares..."
            renderExpandedRow={(s) => (
              <div className="grid grid-cols-1 md:grid-cols-3 gap-3 text-[11px]">
                <div>
                  <span className="text-[var(--text-muted)]">SMB di Windows</span>
                  <div className="font-mono text-[var(--text-primary)] mt-0.5">{s.mountWin}</div>
                </div>
                <div>
                  <span className="text-[var(--text-muted)]">SMB di macOS</span>
                  <div className="font-mono text-[var(--text-primary)] mt-0.5">{s.mountMac}</div>
                </div>
                <div>
                  <span className="text-[var(--text-muted)]">
                    {s.protocol.toUpperCase().includes('NFS') ? 'Mount NFS di Linux' : 'Mount CIFS di Linux'}
                  </span>
                  <div className="font-mono text-[var(--text-primary)] mt-0.5 break-all">{s.mountLinux}</div>
                  {s.nfsClients && s.nfsClients.length > 0 && (
                    <div className="text-[10px] text-[var(--text-muted)] mt-1">
                      Klien NFS: {s.nfsClients.join(', ')}
                    </div>
                  )}
                </div>
              </div>
            )}
          />
        </div>
      )}

      {/* File Editor Modal */}
      {editorFile && (
        <div className="fixed inset-0 z-50 bg-black/55 flex items-center justify-center p-4">
          <div className="kidea-popover w-full max-w-2xl overflow-hidden">
            <div className="px-4 py-3 border-b border-[var(--border-default)] flex items-center justify-between gap-3">
              {editorFile.isNew ? (
                <input
                  value={editorFile.path}
                  onChange={(e) => setEditorFile({ ...editorFile, path: e.target.value })}
                  className="kidea-input flex-1 px-2.5 py-1 text-xs font-mono"
                />
              ) : (
                <span className="text-xs font-mono text-[var(--accent)] truncate">{editorFile.path}</span>
              )}
              <button onClick={() => setEditorFile(null)} className="text-[var(--text-muted)] hover:text-[var(--text-primary)]">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="p-4 space-y-3">
              <textarea
                rows={13}
                value={editorFile.content}
                onChange={(e) => setEditorFile({ ...editorFile, content: e.target.value })}
                className="kidea-input w-full p-3 text-xs font-mono"
              />
              <div className="flex justify-end gap-2">
                <button onClick={() => setEditorFile(null)} className="kidea-btn-secondary px-3 py-1.5 text-xs">
                  Cancel
                </button>
                <button
                  onClick={handleSaveFile}
                  className="kidea-btn-primary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium"
                >
                  <Save className="w-3.5 h-3.5" />
                  Save
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={Boolean(deleteFileTarget)}
        title={`Delete "${deleteFileTarget?.name ?? ''}"?`}
        description="This permanently deletes the selected item from host NAS storage."
        confirmLabel="Delete"
        onCancel={() => setDeleteFileTarget(null)}
        onConfirm={async () => {
          if (deleteFileTarget && canRemoveItem(deleteFileTarget, simpleMode)) {
            await api.deleteFile(deleteFileTarget.path);
            setDeleteFileTarget(null);
            onToast('info', 'Item deleted from NAS storage.');
            loadFiles(currentPath);
          }
        }}
      />

      <ConfirmDialog
        open={Boolean(deleteShareTarget)}
        title={`Remove share "${deleteShareTarget?.name ?? ''}"?`}
        description="The network share configuration will be removed. Underlying NAS files will remain intact."
        confirmLabel="Remove Share"
        onCancel={() => setDeleteShareTarget(null)}
        onConfirm={async () => {
          if (deleteShareTarget) {
            await api.deleteShare(deleteShareTarget.id);
            setDeleteShareTarget(null);
            onToast('info', 'Network share removed.');
            loadOverview();
          }
        }}
      />
    </div>
  );
};

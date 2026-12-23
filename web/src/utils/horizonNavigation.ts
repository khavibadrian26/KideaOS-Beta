// SPDX-License-Identifier: Apache-2.0
import type { NavPage, UserRole } from '../types';
import type { UiMode } from './setupStore';

const pages: readonly NavPage[] = [
  'dashboard', 'setup', 'my-files', 'sharing', 'help', 'activity', 'servers',
  'storage', 'network', 'containers', 'applications', 'backups', 'monitoring',
  'logs', 'diagnostics', 'users', 'terminal', 'settings',
];

function resolveRole(access: boolean | UserRole): UserRole {
  if (access === true || access === 'admin') return 'admin';
  if (access === 'member') return 'member';
  return 'viewer';
}

export function canVisit(page: NavPage, access: boolean | UserRole) {
  const role = resolveRole(access);
  if (role === 'admin') return true;
  if (role === 'member') {
    return page === 'dashboard' || page === 'my-files' || page === 'help' || page === 'monitoring' || page === 'network';
  }
  // Viewer sessions receive system metrics but no file, catalog or configuration data.
  return page === 'dashboard' || page === 'help' || page === 'monitoring' || page === 'network';
}

export function readLocation(hash: string, fallback: UiMode, access: boolean | UserRole) {
  const admin = resolveRole(access) === 'admin';
  const [prefix, target, ...extra] = hash.slice(1).split('/');
  const mode: UiMode = admin && (prefix === 'advanced' || (!prefix && fallback === 'advanced'))
    ? 'advanced' : 'simple';
  const page = pages.find(id => id === target);
  return {
    mode,
    page: prefix === mode && extra.length === 0 && page && canVisit(page, access) ? page : 'dashboard' as NavPage,
  };
}

export function writeLocation(mode: UiMode, page: NavPage, replace = false) {
  const hash = '#' + mode + '/' + page;
  if (location.hash === hash) return;
  if (replace) history.replaceState(null, '', hash);
  else history.pushState(null, '', hash);
}


// SPDX-License-Identifier: Apache-2.0
import type { NavPage } from '../types';
import type { UiMode } from './setupStore';

const pages: readonly NavPage[] = [
  'dashboard', 'setup', 'my-files', 'sharing', 'help', 'activity', 'servers',
  'storage', 'network', 'containers', 'applications', 'backups', 'monitoring',
  'logs', 'diagnostics', 'users', 'terminal', 'settings',
];

export function canVisit(page: NavPage, admin: boolean) {
  // Viewer sessions receive system metrics but no file, catalog or configuration data.
  return admin || page === 'dashboard' || page === 'help' || page === 'monitoring' || page === 'network';
}

export function readLocation(hash: string, fallback: UiMode, admin: boolean) {
  const [prefix, target, ...extra] = hash.slice(1).split('/');
  const mode: UiMode = admin && (prefix === 'advanced' || (!prefix && fallback === 'advanced'))
    ? 'advanced' : 'simple';
  const page = pages.find(id => id === target);
  return {
    mode,
    page: prefix === mode && extra.length === 0 && page && canVisit(page, admin) ? page : 'dashboard' as NavPage,
  };
}

export function writeLocation(mode: UiMode, page: NavPage, replace = false) {
  const hash = '#' + mode + '/' + page;
  if (location.hash === hash) return;
  if (replace) history.replaceState(null, '', hash);
  else history.pushState(null, '', hash);
}


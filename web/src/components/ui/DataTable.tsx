// SPDX-License-Identifier: Apache-2.0

import React, { useMemo, useState } from 'react';
import {
  ArrowUpDown,
  ArrowUp,
  ArrowDown,
  Search,
  Columns3,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  ChevronRight as ChevronExpand,
} from 'lucide-react';
import { TableSkeleton } from './Skeleton';

export interface ColumnDef<T> {
  id: string;
  header: string;
  accessor: (row: T) => string | number | null | undefined;
  render: (row: T) => React.ReactNode;
  sortable?: boolean;
  align?: 'left' | 'right';
  defaultVisible?: boolean;
  widthClass?: string;
}

interface DataTableProps<T> {
  data: T[];
  columns: ColumnDef<T>[];
  rowKey: (row: T) => string;
  searchPlaceholder?: string;
  searchKeys?: (row: T) => string;
  filters?: React.ReactNode;
  bulkActions?: (selectedRows: T[], clearSelection: () => void) => React.ReactNode;
  renderExpandedRow?: (row: T) => React.ReactNode;
  selectable?: boolean;
  compact?: boolean;
  loading?: boolean;
  emptyTitle?: string;
  emptyDescription?: string;
  pageSizeOptions?: number[];
  defaultPageSize?: number;
  toolbarRight?: React.ReactNode;
}

export function DataTable<T>({
  data,
  columns,
  rowKey,
  searchPlaceholder = 'Filter records',
  searchKeys,
  filters,
  bulkActions,
  renderExpandedRow,
  selectable = false,
  compact = false,
  loading = false,
  emptyTitle = 'No records found',
  emptyDescription = 'Try adjusting your search or filter criteria',
  pageSizeOptions = [10, 25, 50],
  defaultPageSize = 10,
  toolbarRight,
}: DataTableProps<T>) {
  const [query, setQuery] = useState('');
  const [sortCol, setSortCol] = useState<string | null>(null);
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('asc');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultPageSize);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [expandedIds, setExpandedIds] = useState<Set<string>>(new Set());
  const [showColMenu, setShowColMenu] = useState(false);
  const [focusedRowIdx, setFocusedRowIdx] = useState<number>(-1);
  const [visibleCols, setVisibleCols] = useState<Record<string, boolean>>(() => {
    const map: Record<string, boolean> = {};
    for (const c of columns) map[c.id] = c.defaultVisible !== false;
    return map;
  });

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return data;
    return data.filter((row) => {
      if (searchKeys) return searchKeys(row).toLowerCase().includes(q);
      return columns.some((c) => String(c.accessor(row) ?? '').toLowerCase().includes(q));
    });
  }, [data, query, searchKeys, columns]);

  const sorted = useMemo(() => {
    if (!sortCol) return filtered;
    const col = columns.find((c) => c.id === sortCol);
    if (!col) return filtered;
    return [...filtered].sort((a, b) => {
      const av = col.accessor(a);
      const bv = col.accessor(b);
      if (av === bv) return 0;
      if (av === null || av === undefined) return 1;
      if (bv === null || bv === undefined) return -1;
      const cmp =
        typeof av === 'number' && typeof bv === 'number'
          ? av - bv
          : String(av).localeCompare(String(bv));
      return sortDir === 'asc' ? cmp : -cmp;
    });
  }, [filtered, sortCol, sortDir, columns]);

  const totalPages = Math.max(1, Math.ceil(sorted.length / pageSize));
  const safePage = Math.min(page, totalPages);
  const paged = sorted.slice((safePage - 1) * pageSize, safePage * pageSize);

  const activeColumns = columns.filter((c) => visibleCols[c.id] !== false);
  const selectedRows = useMemo(
    () => data.filter((r) => selectedIds.has(rowKey(r))),
    [data, selectedIds, rowKey]
  );

  const toggleSort = (id: string) => {
    if (sortCol === id) {
      setSortDir((d) => (d === 'asc' ? 'desc' : 'asc'));
    } else {
      setSortCol(id);
      setSortDir('asc');
    }
  };

  const toggleAllVisible = () => {
    const pageIds = paged.map(rowKey);
    const allSelected = pageIds.length > 0 && pageIds.every((id) => selectedIds.has(id));
    const next = new Set(selectedIds);
    if (allSelected) {
      pageIds.forEach((id) => next.delete(id));
    } else {
      pageIds.forEach((id) => next.add(id));
    }
    setSelectedIds(next);
  };

  const toggleOne = (id: string) => {
    const next = new Set(selectedIds);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setSelectedIds(next);
  };

  const toggleExpand = (id: string) => {
    const next = new Set(expandedIds);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setExpandedIds(next);
  };

  const handleTableKeyDown = (e: React.KeyboardEvent<HTMLTableElement>) => {
    if (paged.length === 0) return;
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setFocusedRowIdx((i) => Math.min(paged.length - 1, i + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setFocusedRowIdx((i) => Math.max(0, i - 1));
    } else if (e.key === 'Enter' && focusedRowIdx >= 0 && renderExpandedRow) {
      e.preventDefault();
      toggleExpand(rowKey(paged[focusedRowIdx]));
    }
  };

  if (loading) return <TableSkeleton />;

  const cellPad = compact ? 'py-2 px-4' : 'py-3 px-4';

  return (
    <div className="kidea-panel overflow-visible">
      {/* Toolbar */}
      <div className="p-4 border-b border-[var(--border-subtle)] flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2 flex-1 min-w-0">
          <div className="relative w-full sm:w-64">
            <Search className="w-4 h-4 text-[var(--text-muted)] absolute left-3 top-1/2 -translate-y-1/2" strokeWidth={1.5} />
            <input
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setPage(1);
              }}
              placeholder={searchPlaceholder}
              className="kidea-input w-full pl-9 pr-3 py-1.5 text-xs"
            />
          </div>
          {filters}
        </div>

        <div className="flex items-center gap-2 relative">
          {toolbarRight}
          <button
            type="button"
            onClick={() => setShowColMenu((v) => !v)}
            className="kidea-btn-secondary px-3 py-1.5 text-xs inline-flex items-center gap-2"
            title="Toggle columns"
          >
            <Columns3 className="w-4 h-4 text-[var(--text-muted)]" strokeWidth={1.5} />
            <span className="hidden sm:inline">Columns</span>
          </button>

          {showColMenu && (
            <div className="absolute right-0 top-10 w-48 kidea-popover p-2 z-30 space-y-1">
              <div className="px-2 py-1 text-xs font-medium text-[var(--text-muted)]">
                Visible columns
              </div>
              {columns.map((c) => (
                <label
                  key={c.id}
                  className="flex items-center gap-2 px-2 py-1 rounded hover:bg-[var(--bg-hover)] text-xs text-[var(--text-primary)] cursor-pointer"
                >
                  <input
                    type="checkbox"
                    checked={visibleCols[c.id] !== false}
                    onChange={() =>
                      setVisibleCols((prev) => ({
                        ...prev,
                        [c.id]: prev[c.id] === false,
                      }))
                    }
                  />
                  <span className="truncate">{c.header}</span>
                </label>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* Bulk Selection Bar */}
      {selectable && selectedRows.length > 0 && bulkActions && (
        <div className="px-3.5 py-2 bg-[var(--accent-subtle)] border-b border-[var(--border-default)] flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="font-medium text-[var(--text-primary)]">
            {selectedRows.length} item dipilih
          </span>
          <div className="flex items-center gap-2">
            {bulkActions(selectedRows, () => setSelectedIds(new Set()))}
          </div>
        </div>
      )}

      {/* Table */}
      <div className="overflow-x-auto">
        <table
          tabIndex={0}
          onKeyDown={handleTableKeyDown}
          className="w-full text-left border-collapse text-xs focus:outline-none"
        >
          <thead>
            <tr className="border-b border-[var(--border-default)] bg-[var(--bg-inset)] text-xs font-medium text-[var(--text-secondary)]">
              {selectable && (
                <th className={`${cellPad} w-9`}>
                  <input
                    type="checkbox"
                    aria-label="Select all rows"
                    checked={paged.length > 0 && paged.every((r) => selectedIds.has(rowKey(r)))}
                    onChange={toggleAllVisible}
                  />
                </th>
              )}
              {renderExpandedRow && <th className={`${cellPad} w-8`} />}
              {activeColumns.map((col) => (
                <th
                  key={col.id}
                  className={`${cellPad} ${col.align === 'right' ? 'text-right' : 'text-left'} ${
                    col.widthClass ?? ''
                  }`}
                >
                  {col.sortable !== false ? (
                    <button
                      type="button"
                      onClick={() => toggleSort(col.id)}
                      className={`inline-flex items-center gap-1 hover:text-[var(--text-primary)] ${
                        col.align === 'right' ? 'flex-row-reverse' : ''
                      }`}
                    >
                      <span>{col.header}</span>
                      {sortCol === col.id ? (
                        sortDir === 'asc' ? (
                          <ArrowUp className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.5} />
                        ) : (
                          <ArrowDown className="w-4 h-4 text-[var(--accent)]" strokeWidth={1.5} />
                        )
                      ) : (
                        <ArrowUpDown className="w-4 h-4 opacity-40" strokeWidth={1.5} />
                      )}
                    </button>
                  ) : (
                    col.header
                  )}
                </th>
              ))}
            </tr>
          </thead>

          <tbody className="divide-y divide-[var(--border-subtle)]">
            {paged.length === 0 ? (
              <tr>
                <td
                  colSpan={activeColumns.length + (selectable ? 1 : 0) + (renderExpandedRow ? 1 : 0)}
                  className="py-10 px-4 text-center"
                >
                  <div className="text-xs font-medium text-[var(--text-primary)]">{emptyTitle}</div>
                  <div className="text-[11px] text-[var(--text-secondary)] mt-1">{emptyDescription}</div>
                </td>
              </tr>
            ) : (
              paged.map((row, idx) => {
                const id = rowKey(row);
                const isExpanded = expandedIds.has(id);
                const isFocused = focusedRowIdx === idx;
                return (
                  <React.Fragment key={id}>
                    <tr
                      onClick={() => setFocusedRowIdx(idx)}
                      className={`transition-colors ${
                        selectedIds.has(id)
                          ? 'bg-[var(--accent-subtle)]'
                          : isFocused
                          ? 'bg-[var(--bg-hover)] ring-1 ring-inset ring-[var(--accent)]'
                          : 'hover:bg-[var(--bg-hover)]'
                      }`}
                    >
                      {selectable && (
                        <td className={cellPad}>
                          <input
                            type="checkbox"
                            aria-label={`Select row ${id}`}
                            checked={selectedIds.has(id)}
                            onChange={() => toggleOne(id)}
                          />
                        </td>
                      )}
                      {renderExpandedRow && (
                        <td className={cellPad}>
                          <button
                            type="button"
                            onClick={() => toggleExpand(id)}
                            className="p-0.5 rounded text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                            aria-label="Toggle row details"
                          >
                            {isExpanded ? (
                              <ChevronDown className="w-4 h-4" strokeWidth={1.5} />
                            ) : (
                              <ChevronExpand className="w-4 h-4" strokeWidth={1.5} />
                            )}
                          </button>
                        </td>
                      )}
                      {activeColumns.map((col) => (
                        <td
                          key={col.id}
                          className={`${cellPad} ${
                            col.align === 'right' ? 'text-right' : 'text-left'
                          }`}
                        >
                          {col.render(row)}
                        </td>
                      ))}
                    </tr>
                    {renderExpandedRow && isExpanded && (
                      <tr className="bg-[var(--bg-inset)]">
                        <td
                          colSpan={
                            activeColumns.length + (selectable ? 1 : 0) + 1
                          }
                          className="px-4 py-3 border-t border-[var(--border-subtle)]"
                        >
                          {renderExpandedRow(row)}
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {/* Pagination Footer */}
      <div className="px-4 py-3 border-t border-[var(--border-subtle)] flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--text-secondary)]">
        <div className="tabular-nums">
          Showing{' '}
          <span className="font-mono text-[var(--text-primary)]">
            {sorted.length === 0 ? 0 : (safePage - 1) * pageSize + 1}–
            {Math.min(safePage * pageSize, sorted.length)}
          </span>{' '}
          of <span className="font-mono text-[var(--text-primary)]">{sorted.length}</span>
        </div>

        <div className="flex items-center gap-2">
          <select
            value={pageSize}
            onChange={(e) => {
              setPageSize(Number(e.target.value));
              setPage(1);
            }}
            className="kidea-input px-2 py-1 text-xs"
            aria-label="Rows per page"
          >
            {pageSizeOptions.map((n) => (
              <option key={n} value={n}>
                {n} / page
              </option>
            ))}
          </select>

          <div className="inline-flex items-center gap-1">
            <button
              type="button"
              disabled={safePage <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              className="kidea-btn-secondary p-1.5 disabled:opacity-40"
              aria-label="Previous page"
            >
              <ChevronLeft className="w-4 h-4" strokeWidth={1.5} />
            </button>
            <span className="px-2 font-mono tabular-nums text-[var(--text-primary)]">
              {safePage}/{totalPages}
            </span>
            <button
              type="button"
              disabled={safePage >= totalPages}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              className="kidea-btn-secondary p-1.5 disabled:opacity-40"
              aria-label="Next page"
            >
              <ChevronRight className="w-4 h-4" strokeWidth={1.5} />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

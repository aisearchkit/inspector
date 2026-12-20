import React, { useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import '@/shared/i18n/features';
import { flexRender, getCoreRowModel, useReactTable, type ColumnDef } from '@tanstack/react-table';
import { useVirtualizer } from '@tanstack/react-virtual';
import { formatBytes, formatNumber } from '@/shared/lib/format';
import type { ExplorerShard } from '@/services/api';
import { useDataGridState } from '@/components/ui/use-data-grid-state';
import { Popover, PopoverContent } from '@/components/ui/popover';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Settings2, RefreshCw, ArrowUp, ArrowDown, ArrowUpDown } from 'lucide-react';

type Props = { data: ExplorerShard[]; total: number; height?: number; storageKey?: string; sorting?: {id:string;direction:'asc'|'desc'} | null; refreshing?: boolean; onRefresh?: () => void; onSort?: (id:string) => void };
const widths: Record<string, number> = { index: 240, shard: 72, primary: 90, state: 120, node: 160, ip: 130, docs: 110, store: 120, unassigned_reason: 220 };
function createColumns(t: (key: string) => string): ColumnDef<ExplorerShard>[] {
  return [
  { accessorKey: 'index', header: t("Index"), cell: ({ getValue }) => <strong className="truncate">{String(getValue())}</strong> },
  { accessorKey: 'shard', header: t("Shard") },
  { accessorKey: 'primary', header: t("Copy"), cell: ({ getValue }) => <span className={`shard-pill ${getValue() === 'p' ? 'is-primary' : ''}`}>{getValue() === 'p' ? t("Primary") : t("Replica")}</span> },
  { accessorKey: 'state', header: t("State"), cell: ({ getValue }) => { const state = String(getValue()); return <span className={`shard-pill ${state === 'STARTED' ? 'is-started' : state === 'UNASSIGNED' ? 'is-unassigned' : ''}`}>{t(state)}</span>; } },
  { accessorKey: 'node', header: t("Node"), cell: ({ getValue }) => String(getValue() || '—') },
  { accessorKey: 'ip', header: t("IP"), cell: ({ getValue }) => String(getValue() || '—') },
  { accessorKey: 'docs', header: t("Docs"), cell: ({ getValue }) => { const value = Number(getValue()); return Number.isFinite(value) ? formatNumber(value) : '—'; } },
  { accessorKey: 'store', header: t("Store"), cell: ({ getValue }) => { const value = Number(getValue()); return Number.isFinite(value) ? formatBytes(value) : String(getValue() || '—'); } },
  { accessorKey: 'unassigned_reason', header: t("Unassigned reason"), cell: ({ getValue }) => <span className="text-muted-foreground">{String(getValue() || '—')}</span> },
  ];
}

export function VirtualShardTable({ data, total, height = 620, storageKey = 'cluster-shards-columns', sorting = null, refreshing = false, onRefresh, onSort }: Props) {
  const { t } = useTranslation('features');
  const columns = useMemo(() => createColumns(t), [t]);
  const parentRef = useRef<HTMLDivElement>(null);
  const grid = useDataGridState({ storageKey, initialState: { columnVisibility: { unassigned_reason: false } } });
  const columnVisibility = grid.state.columnVisibility;
  const columnOrder = grid.state.columnOrder; const columnSizing = grid.state.columnSizing;
  const table = useReactTable({ data, columns, state: { columnVisibility, columnOrder, columnSizing }, onColumnOrderChange: updater=>grid.setState({columnOrder:typeof updater==='function'?updater(columnOrder):updater}), onColumnSizingChange: updater=>grid.setState({columnSizing:typeof updater==='function'?updater(columnSizing):updater}), columnResizeMode:'onChange', onColumnVisibilityChange: updater => grid.setState({ columnVisibility: typeof updater === 'function' ? updater(columnVisibility) : updater }), getCoreRowModel: getCoreRowModel(), getRowId: row => `${row.index}:${row.shard}:${row.primary}:${row.node}` });
  const rows = table.getRowModel().rows;
  const virtualizer = useVirtualizer({ count: rows.length, getScrollElement: () => parentRef.current, estimateSize: () => 42, overscan: 12 });
  const virtualRows = virtualizer.getVirtualItems();
  const visibleColumns = table.getVisibleLeafColumns();
  const totalWidth = useMemo(() => visibleColumns.reduce((sum, column) => sum + (columnSizing[column.id] ?? widths[column.id] ?? 120), 0), [visibleColumns, columnSizing]);
  return <section className="virtual-shard-table" aria-label={t("Virtualized shard table")}><div className="mb-2 flex items-center justify-end gap-1"><Button type="button" variant="ghost" size="icon" aria-label={t("Refresh")} title={t("Refresh")} onClick={onRefresh} disabled={refreshing}><RefreshCw size={15} className={refreshing?"animate-spin":""}/></Button><Popover.Root><Popover.Trigger render={<Button type="button" variant="ghost" size="icon" aria-label={t("Column settings")} title={t("Column settings")}/>}><Settings2 size={16}/></Popover.Trigger><PopoverContent align="end" aria-label={t("Visible columns")} className="min-w-48"><div className="px-2 pb-2 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">{t("Visible columns")}</div>{table.getAllLeafColumns().map(column=><div key={column.id} className="ui-popover-check"><Checkbox checked={column.getIsVisible()} onCheckedChange={column.getToggleVisibilityHandler()}/><span className="flex-1">{String(column.columnDef.header)}</span><button type="button" aria-label={t('Move column left', { column: String(column.columnDef.header) })} onClick={()=>table.setColumnOrder(current=>{const order=current.length?[...current]:table.getAllLeafColumns().map(item=>item.id);const i=order.indexOf(column.id);if(i>0)[order[i-1],order[i]]=[order[i],order[i-1]];return order;})}>←</button><button type="button" aria-label={t('Move column right', { column: String(column.columnDef.header) })} onClick={()=>table.setColumnOrder(current=>{const order=current.length?[...current]:table.getAllLeafColumns().map(item=>item.id);const i=order.indexOf(column.id);if(i>=0&&i<order.length-1)[order[i+1],order[i]]=[order[i],order[i+1]];return order;})}>→</button></div>)}</PopoverContent></Popover.Root></div>
    <div ref={parentRef} className="virtual-shard-scroll" style={{ height }} role="region" aria-label={t("Scrollable shard results")} tabIndex={0}>
      <table className="virtual-shard-grid" style={{ width: `${totalWidth}px`, minWidth: `${totalWidth}px`, tableLayout: 'fixed' }}>
        <thead><tr style={{ width: `${totalWidth}px` }}>{table.getHeaderGroups().map(group => group.headers.map(header => header.column.getIsVisible() && <th key={header.id} style={{ width: columnSizing[header.column.id] ?? widths[header.column.id] ?? 120, minWidth: columnSizing[header.column.id] ?? widths[header.column.id] ?? 120, flex: `0 0 ${columnSizing[header.column.id] ?? widths[header.column.id] ?? 120}px`, position:'relative' }}><button type="button" className="virtual-shard-sort" onClick={()=>onSort?.(header.column.id)}>{flexRender(header.column.columnDef.header, header.getContext())}{sorting?.id===header.column.id?(sorting.direction==='asc'?<ArrowUp size={12}/>:<ArrowDown size={12}/>):<ArrowUpDown size={12}/>}</button><button type="button" aria-label={t('Resize column', { column: String(header.column.columnDef.header) })} onMouseDown={header.getResizeHandler()} onTouchStart={header.getResizeHandler()} className="absolute right-0 top-0 h-full w-1 cursor-col-resize touch-none hover:bg-primary/40"/></th>))}</tr></thead>
        <tbody style={{ height: virtualizer.getTotalSize(), position: 'relative', display: 'block', width: `${totalWidth}px` }}>
          {virtualRows.map(virtualRow => {
            const row = rows[virtualRow.index];
            return <tr key={row.id} data-index={virtualRow.index} className="virtual-shard-row" style={{ position: 'absolute', transform: `translateY(${virtualRow.start}px)`, display: 'flex', width: `${totalWidth}px`, minWidth: `${totalWidth}px`, height: 42 }}>
              {row.getVisibleCells().map(cell => <td key={cell.id} style={{ width: columnSizing[cell.column.id] ?? widths[cell.column.id] ?? 120, minWidth: columnSizing[cell.column.id] ?? widths[cell.column.id] ?? 120, flex: `0 0 ${columnSizing[cell.column.id] ?? widths[cell.column.id] ?? 120}px` }}>{flexRender(cell.column.columnDef.cell, cell.getContext())}</td>)}
            </tr>;
          })}
          {!rows.length && <tr className="virtual-shard-empty"><td colSpan={Math.max(1,visibleColumns.length)}>{t("No shards match the current filters")}</td></tr>}
        </tbody>
      </table>
    </div>
    <p className="virtual-shard-hint" aria-live="polite">{t("Showing")} {virtualRows.length} {t("rendered rows of")} {formatNumber(data.length)} {t("on this server page ·")} {formatNumber(total)} {t("matching shard copies in total.")}</p>
  </section>;
}

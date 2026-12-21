import * as React from 'react';
import { useTranslation } from 'react-i18next';
import '@/shared/i18n/features';
import { useDeferredValue } from 'react';
import {
  flexRender,
  getCoreRowModel,
  useReactTable,
  type ColumnDef,
  type SortingState,
  type VisibilityState,
} from '@tanstack/react-table';
import { useVirtualizer } from '@tanstack/react-virtual';
import { ChevronDown, ChevronUp, ChevronsUpDown } from 'lucide-react';
import { Input } from '@/components/ui/input';
import { SelectField } from '@/components/ui/select';
import { formatBytes, formatNumber } from '@/shared/lib/format';
import type { IndexInfo } from '@/services/api';
import { Popover, PopoverContent } from '@/components/ui/popover';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { Button } from '@/components/ui/button';
import { useDataGridState } from '@/components/ui/use-data-grid-state';
import type { DataGridState } from '@/components/ui/data-grid-state';

type Props = { data: IndexInfo[]; onSelect?: (index: IndexInfo) => void; height?: number; compact?: boolean; storageKey?: string };

function createColumns(t: (key: string) => string): ColumnDef<IndexInfo>[] {
  return [
  { accessorKey: 'name', header: t('Index'), cell: ({ row }) => <span className="virtual-index-name">{row.original.name}</span>, size: 280 },
  { accessorKey: 'health', header: t('Health'), cell: ({ getValue }) => { const value = String(getValue() || 'unknown').toLowerCase(); const tone = value === 'green' ? 'green' : value === 'yellow' ? 'yellow' : 'red'; return <span className={`index-health-indicator is-${tone}`} role="img" aria-label={t(value)} title={t(value)}><i aria-hidden="true"/></span>; }, size: 64 },
  { accessorKey: 'primaries', sortUndefined: 'last', header: t('Primary shards'), cell: ({ getValue }) => formatNumber(Number(getValue())), size: 120 },
  { accessorKey: 'replicas', sortUndefined: 'last', header: t('Replicas'), cell: ({ getValue }) => formatNumber(Number(getValue())), size: 95 },
  { accessorKey: 'docs', sortUndefined: 'last', header: t('Documents'), cell: ({ getValue }) => formatNumber(Number(getValue())), size: 130 },
  { accessorKey: 'field_count', sortUndefined: 'last', header: t('Fields'), cell: ({ getValue }) => formatNumber(Number(getValue() ?? 0)), size: 90 },
  { accessorKey: 'deleted_docs', sortUndefined: 'last', header: t('Deleted docs'), cell: ({ getValue }) => formatNumber(Number(getValue() ?? 0)), size: 120 },
  { accessorKey: 'store_bytes', sortUndefined: 'last', header: t('Store size'), cell: ({ getValue }) => formatBytes(Number(getValue())), size: 130 },
  { accessorKey: 'primary_store_bytes', sortUndefined: 'last', header: t('Primary size'), cell: ({ getValue }) => formatBytes(Number(getValue())), size: 130 },
  ];
}

export function VirtualIndexTable({ data, onSelect, height = 620, compact = false, storageKey = 'indices-v2' }: Props) {
  const { t } = useTranslation('features');
  const columns = React.useMemo(() => createColumns(t), [t]);
  const grid = useDataGridState({ storageKey, initialState: { sorting: { id: 'store_bytes', direction: 'desc' }, columnVisibility: {} } });
  const { state: gridState, setState: setGridState } = grid;
  const deferredFilter = useDeferredValue(gridState.globalFilter);
  const validSortColumns = new Set(['name','health','primaries','replicas','docs','field_count','deleted_docs','store_bytes','primary_store_bytes']);
  const safeSorting = gridState.sorting && validSortColumns.has(gridState.sorting.id) ? gridState.sorting : { id: 'store_bytes', direction: 'desc' as const };
  const sorting: SortingState = [{ id: safeSorting.id, desc: safeSorting.direction === 'desc' }];

  const columnVisibility: VisibilityState = gridState.columnVisibility;
  const columnOrder = gridState.columnOrder;
  const columnSizing = gridState.columnSizing;
  const setSorting = (updater: SortingState | ((current: SortingState) => SortingState)) => { const next = typeof updater === 'function' ? updater(sorting) : updater; setGridState({ sorting: next[0] ? { id: next[0].id, direction: next[0].desc ? 'desc' : 'asc' } : null }); };
  const setColumnVisibility = (updater: VisibilityState | ((current: VisibilityState) => VisibilityState)) => { const next = typeof updater === 'function' ? updater(columnVisibility) : updater; setGridState({ columnVisibility: next }); };
  const parentRef = React.useRef<HTMLDivElement>(null);
  const filtered = React.useMemo(() => {
    const query = deferredFilter.trim().toLocaleLowerCase();
    const health = gridState.filters['health.eq'] || '';
    return data.filter(item => (!query || item.name.toLocaleLowerCase().includes(query)) && (!health || String(item.health || 'unknown').toLowerCase() === health));
  }, [data, deferredFilter, gridState.filters]);
  const sortedData = React.useMemo(() => {
    const key = safeSorting.id; const direction = safeSorting.direction === 'desc' ? -1 : 1;
    const healthRank: Record<string,number> = { green:0, yellow:1, red:2, unknown:3 };
    return [...filtered].sort((left,right) => {
      const a = left[key as keyof IndexInfo]; const b = right[key as keyof IndexInfo];
      if (a == null && b == null) return 0; if (a == null) return 1; if (b == null) return -1;
      let result = 0;
      if (typeof a === 'number' && typeof b === 'number') result = a === b ? 0 : a < b ? -1 : 1;
      else if (key === 'health') result = (healthRank[String(a).toLowerCase()] ?? 3) - (healthRank[String(b).toLowerCase()] ?? 3);
      else result = String(a).localeCompare(String(b), undefined, { numeric:true, sensitivity:'base' });
      if (result === 0) result = left.name.localeCompare(right.name, undefined, { numeric:true, sensitivity:'base' });
      return result * direction;
    });
  }, [filtered, safeSorting.id, safeSorting.direction]);
  const table = useReactTable({ data: sortedData, columns, state: { sorting, columnVisibility, columnOrder, columnSizing }, onSortingChange: setSorting, onColumnVisibilityChange: setColumnVisibility, onColumnOrderChange: updater => setGridState({columnOrder: typeof updater === 'function' ? updater(columnOrder) : updater}), onColumnSizingChange: updater => setGridState({columnSizing: typeof updater === 'function' ? updater(columnSizing) : updater}), columnResizeMode: 'onChange', getCoreRowModel: getCoreRowModel(), getRowId: row => row.name });
  const rows = table.getRowModel().rows;
  const virtualizer = useVirtualizer({ count: rows.length, getScrollElement: () => parentRef.current, estimateSize: () => compact ? 38 : 44, overscan: 12 });
  const virtualRows = virtualizer.getVirtualItems();
  const visibleColumns = table.getVisibleLeafColumns();

  return <section className="virtual-index-table" aria-label={t('Index table')}>
    <div className="virtual-index-toolbar">
      <Input aria-label={t('Filter indices')} placeholder={t('Filter indices…')} value={gridState.globalFilter} onChange={event => { setGridState({ globalFilter: event.target.value, pageIndex: 0 }); virtualizer.scrollToOffset(0); }} />
      <SelectField aria-label={t('Filter health')} className="virtual-index-health-filter" value={gridState.filters['health.eq'] || ''} onValueChange={value => setGridState({filters:{...gridState.filters, ...(value ? {'health.eq':value} : {}) , ...(value ? {} : Object.fromEntries(Object.entries(gridState.filters).filter(([key])=>key!=='health.eq')))},pageIndex:0})} options={[{value:'',label:t('All health')},{value:'green',label:t('Green')},{value:'yellow',label:t('Yellow')},{value:'red',label:t('Red')},{value:'unknown',label:t('Unknown')}]}/>
      <span className="virtual-index-count" aria-live="polite">{formatNumber(filtered.length)} {t('indices')}</span>
      <Popover.Root><Popover.Trigger render={<Button type="button" variant="outline" size="sm"/>}>{t('Columns')}</Popover.Trigger><PopoverContent aria-label={t('Visible columns')} align="end" className="min-w-48"><div className="px-2 pb-2 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">{t('Visible columns')}</div>{table.getAllLeafColumns().map(column => <div className="ui-popover-check" key={column.id}><input type="checkbox" checked={column.getIsVisible()} onChange={column.getToggleVisibilityHandler()}/><span className="flex-1">{String(column.columnDef.header)}</span><button type="button" aria-label={`Move ${column.id} left`} onClick={()=>table.setColumnOrder(current=>{const next=[...current];const order=next.length?next:table.getAllLeafColumns().map(item=>item.id);const index=order.indexOf(column.id);if(index>0)[order[index-1],order[index]]=[order[index],order[index-1]];return order;})}>←</button><button type="button" aria-label={`Move ${column.id} right`} onClick={()=>table.setColumnOrder(current=>{const order=current.length?[...current]:table.getAllLeafColumns().map(item=>item.id);const index=order.indexOf(column.id);if(index>=0&&index<order.length-1)[order[index+1],order[index]]=[order[index],order[index+1]];return order;})}>→</button></div>)}</PopoverContent></Popover.Root>
    </div>
    <div ref={parentRef} className="virtual-index-scroll" style={{ height }} role="region" aria-label={t('Scrollable index results')} tabIndex={0}>
      <table className="virtual-index-grid" style={{ width: '100%', minWidth: table.getTotalSize() }}>
        <thead><tr>{table.getHeaderGroups().map(group => group.headers.map(header => <th key={header.id} aria-sort={header.column.getIsSorted() === 'asc' ? 'ascending' : header.column.getIsSorted() === 'desc' ? 'descending' : 'none'} style={{ width: header.getSize(), flex: header.column.id === 'name' ? `1 1 ${header.getSize()}px` : `0 0 ${header.getSize()}px`, position:'relative' }}><Tooltip><TooltipTrigger render={<button type="button" aria-label={`${t('Sort column')}: ${String(header.column.columnDef.header)}`} onClick={header.column.getToggleSortingHandler()}/>}>{flexRender(header.column.columnDef.header, header.getContext())}{header.column.getIsSorted() === 'asc' ? <ChevronUp size={13}/> : header.column.getIsSorted() === 'desc' ? <ChevronDown size={13}/> : <ChevronsUpDown size={13}/>}</TooltipTrigger><TooltipContent>{t('Sort column')}</TooltipContent></Tooltip><button type="button" aria-label={`Resize ${header.column.id}`} onMouseDown={header.getResizeHandler()} onTouchStart={header.getResizeHandler()} className="absolute right-0 top-0 h-full w-1 cursor-col-resize touch-none bg-transparent hover:bg-primary/40"/></th>))}</tr></thead>
        <tbody style={{ height: virtualizer.getTotalSize(), position: 'relative' }}>
          {virtualRows.map(virtualRow => {
            const row = rows[virtualRow.index];
            return <tr key={row.id} data-index={virtualRow.index} onDoubleClick={() => onSelect?.(row.original)} className="virtual-index-row" style={{ position: 'absolute', transform: `translateY(${virtualRow.start}px)`, display: 'flex', width: '100%', height: compact ? 38 : 44 }}>
              {row.getVisibleCells().map(cell => <td key={cell.id} className={cell.column.id === 'name' ? 'is-selectable' : undefined} style={{ width: cell.column.getSize(), flex: cell.column.id === 'name' ? `1 1 ${cell.column.getSize()}px` : `0 0 ${cell.column.getSize()}px` }} onClick={cell.column.id === 'name' ? () => onSelect?.(row.original) : undefined}>{flexRender(cell.column.columnDef.cell, cell.getContext())}</td>)}
            </tr>;
          })}
          {!rows.length && <tr className="virtual-index-empty"><td colSpan={visibleColumns.length}>{t('No matching indices')}</td></tr>}
        </tbody>
      </table>
    </div>
    <p className="virtual-index-hint">{t('Showing')} {virtualRows.length} {t('rendered rows of')} {formatNumber(rows.length)}. {t('Click an index name to inspect its details.')}</p>
  </section>;
}

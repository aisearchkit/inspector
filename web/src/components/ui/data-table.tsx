import * as React from 'react';
import { ArrowDown, ArrowUp, ArrowUpDown } from 'lucide-react';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

export interface DataTableProps {
  columns: string[];
  rows: React.ReactNode[][];
  empty?: React.ReactNode;
  onRowClick?: (row: React.ReactNode[], index: number) => void;
  selectedRowIndex?: number;
}
export function DataTable({ columns, rows, empty = 'No data available', onRowClick, selectedRowIndex }: DataTableProps) {
  const [sorting, setSorting] = React.useState<{ id: number; direction: 'asc' | 'desc' } | null>(null);
  const sortedRows = React.useMemo(() => {
    if (!sorting) return rows.map((row,index)=>({row,index}));
    const value = (cell: React.ReactNode) => {
      if (cell === null || cell === undefined) return '';
      if (typeof cell === 'string' || typeof cell === 'number') return String(cell);
      if (typeof cell === 'bigint') return String(cell);
      if (React.isValidElement(cell)) {
        const props = cell.props as { children?: React.ReactNode; value?: React.ReactNode };
        return value(props.children ?? props.value ?? '');
      }
      return '';
    };
    return rows.map((row,index)=>({row,index})).sort((a,b) => {
      const av = value(a.row[sorting.id]); const bv = value(b.row[sorting.id]);
      const an = Number(av.replace(/[, %]/g,'')); const bn = Number(bv.replace(/[, %]/g,''));
      const result = av === '' ? (bv === '' ? 0 : 1) : bv === '' ? -1 : Number.isFinite(an) && Number.isFinite(bn) ? an - bn : av.localeCompare(bv,undefined,{numeric:true,sensitivity:'base'});
      return sorting.direction === 'asc' ? result : -result;
    });
  }, [rows,sorting]);
  if (!rows.length) return <div className="ui-table-empty" role="status">{empty}</div>;
  return <Table><TableHeader><TableRow>{columns.map((column,index)=><TableHead key={`${column}-${index}`} aria-sort={column.trim() ? sorting?.id===index ? (sorting.direction==='asc'?'ascending':'descending') : 'none' : undefined}>{column.trim() ? <button type="button" className="ui-data-table-sort" title={column} onClick={()=>setSorting(current=>current?.id===index?{id:index,direction:current.direction==='asc'?'desc':'asc'}:{id:index,direction:'asc'})}><span>{column}</span>{sorting?.id===index?(sorting.direction==='asc'?<ArrowUp size={12}/>:<ArrowDown size={12}/>):<ArrowUpDown size={12} className="ui-data-grid-sort-idle"/>}</button>:column}</TableHead>)}</TableRow></TableHeader><TableBody>{sortedRows.map(({row,index})=><TableRow key={index} aria-selected={selectedRowIndex===index || undefined} data-interactive={onRowClick ? '' : undefined} tabIndex={onRowClick ? 0 : undefined} onClick={onRowClick ? () => onRowClick(row,index) : undefined} onKeyDown={onRowClick ? event => { if ((event.key==='Enter'||event.key===' ') && event.target===event.currentTarget) { event.preventDefault(); onRowClick(row,index); } } : undefined}>{row.map((cell,cellIndex)=><TableCell key={cellIndex}>{cell}</TableCell>)}</TableRow>)}</TableBody></Table>;
}

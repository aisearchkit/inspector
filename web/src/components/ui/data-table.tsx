import * as React from 'react';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';

export interface DataTableProps {
  columns: string[];
  rows: React.ReactNode[][];
  empty?: React.ReactNode;
  onRowClick?: (row: React.ReactNode[], index: number) => void;
  selectedRowIndex?: number;
}
export function DataTable({ columns, rows, empty = 'No data available', onRowClick, selectedRowIndex }: DataTableProps) {
  if (!rows.length) return <div className="ui-table-empty" role="status">{empty}</div>;
  return <Table><TableHeader><TableRow>{columns.map((column,index)=><TableHead key={`${column}-${index}`}>{column}</TableHead>)}</TableRow></TableHeader><TableBody>{rows.map((row,index)=><TableRow key={index} aria-selected={selectedRowIndex===index || undefined} data-interactive={onRowClick ? '' : undefined} tabIndex={onRowClick ? 0 : undefined} onClick={onRowClick ? () => onRowClick(row,index) : undefined} onKeyDown={onRowClick ? event => { if ((event.key==='Enter'||event.key===' ') && event.target===event.currentTarget) { event.preventDefault(); onRowClick(row,index); } } : undefined}>{row.map((cell,cellIndex)=><TableCell key={cellIndex}>{cell}</TableCell>)}</TableRow>)}</TableBody></Table>;
}

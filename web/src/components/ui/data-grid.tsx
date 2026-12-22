import * as React from 'react';
import { useTranslation } from 'react-i18next';
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronLeft, ChevronRight, Settings2, MoreHorizontal, Filter } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Popover, PopoverContent } from '@/components/ui/popover';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { cn } from '@/shared/lib/utils';
import { useDataGridState } from './use-data-grid-state';
import type { DataGridState } from './data-grid-state';

export interface DataGridColumn<T> {
  id: string;
  header: React.ReactNode;
  cell: (row: T) => React.ReactNode;
  sortValue?: (row: T) => string | number | null | undefined;
  filterValue?: (row: T) => string | number | null | undefined;
  filterOptions?: Array<{ value: string; label: string }>;
  filterType?: 'multi' | 'single' | 'text';
  defaultVisible?: boolean;
  className?: string;
}
export interface DataGridAction<T> { label: string; onSelect: (row: T) => void; destructive?: boolean; disabled?: (row: T) => boolean; }
export interface DataGridProps<T> {
  rows: T[];
  columns: DataGridColumn<T>[];
  getRowId: (row: T) => string | number;
  empty: React.ReactNode;
  labels: { columns: string; search?: string; selected: string; rowsPerPage: string; previous: string; next: string; page: string; of: string; selectAll: string; actions: string; noColumns?: string };
  pageSize?: number;
  pageSizeOptions?: number[];
  searchable?: (row: T, query: string) => boolean;
  rowActions?: (row: T) => DataGridAction<T>[];
  bulkActions?: { label: string; onSelect: (rows: T[]) => void; destructive?: boolean }[];
  expandedRowId?: string | number | null;
  renderExpanded?: (row: T) => React.ReactNode;
  onExpandedRowChange?: (id: string | number | null) => void;
  selection?: boolean;
  className?: string;
  storageKey?: string;
  state?: DataGridState;
  onStateChange?: (state: DataGridState) => void;
  manualPagination?: boolean;
  manualSorting?: boolean;
  manualFiltering?: boolean;
  totalRows?: number;
  serverSearch?: boolean;
  toolbarActions?: React.ReactNode;
}
export function DataGrid<T>({ rows, columns, getRowId, empty, labels, pageSize: initialPageSize=10, pageSizeOptions=[10,20,50], searchable, rowActions, bulkActions=[], expandedRowId, renderExpanded, onExpandedRowChange, selection=false, className, storageKey, state: controlledState, onStateChange, manualPagination=false, manualSorting=false, manualFiltering=false, totalRows, serverSearch=false, toolbarActions }: DataGridProps<T>) {
  const { t } = useTranslation('features');
  const gridState = useDataGridState({ storageKey, initialState: { pageSize: initialPageSize, columnVisibility: Object.fromEntries(columns.filter(column=>column.defaultVisible===false).map(column=>[column.id,false])) } });
  const state = controlledState ?? gridState.state;
  const updateState = (patch: Partial<DataGridState> | ((current: DataGridState) => DataGridState)) => { const next = typeof patch === 'function' ? patch(state) : { ...state, ...patch }; if (!controlledState) gridState.setState(next); onStateChange?.(next); };
  const sort=state.sorting; const page=state.pageIndex; const pageSize=state.pageSize;
  const orderedColumns=[...columns].sort((a,b)=>{const ai=state.columnOrder.indexOf(a.id),bi=state.columnOrder.indexOf(b.id);return (ai<0?columns.indexOf(a):ai)-(bi<0?columns.indexOf(b):bi);});
  const visibleColumns=orderedColumns.filter(column=>state.columnVisibility[column.id]!==false);
  const resizeColumn=(id:string,event:React.PointerEvent<HTMLButtonElement>)=>{event.preventDefault();const start=event.clientX;const width=state.columnSizing[id]??event.currentTarget.parentElement?.getBoundingClientRect().width??120;const move=(next:PointerEvent)=>updateState(current=>({...current,columnSizing:{...current.columnSizing,[id]:Math.max(64,Math.min(800,width+next.clientX-start))}}));const done=()=>{window.removeEventListener('pointermove',move);window.removeEventListener('pointerup',done);};window.addEventListener('pointermove',move);window.addEventListener('pointerup',done,{once:true});};
  const [selected,setSelected]=React.useState<Set<string|number>>(()=>new Set());
  const [openMenu,setOpenMenu]=React.useState<string|number|null>(null);
  const filtered=React.useMemo(()=>manualFiltering?rows:rows.filter(row=>columns.every(column=>{const selected=state.filters[column.id];if(!selected||!column.filterValue)return true;const actual=String(column.filterValue(row)??'');if(column.filterType==='text')return actual.toLocaleLowerCase().includes(selected.toLocaleLowerCase());if(column.filterType==='single')return actual===selected;let values:string[];try{const parsed=JSON.parse(selected);values=Array.isArray(parsed)?parsed:[selected];}catch{values=[selected];}return values.length===0||values.includes(actual);})),[rows,manualFiltering,columns,state.filters]);
  const sorted=React.useMemo(()=>{if(manualSorting||!sort)return filtered;const column=columns.find(item=>item.id===sort.id);if(!column?.sortValue)return filtered;return [...filtered].sort((a,b)=>{const av=column.sortValue!(a);const bv=column.sortValue!(b);const result=av==null?(bv==null?0:1):bv==null?-1:typeof av==='number'&&typeof bv==='number'?av-bv:String(av).localeCompare(String(bv),undefined,{numeric:true,sensitivity:'base'});return sort.direction==='asc'?result:-result;});},[filtered,sort,columns,manualSorting]);
  const rowCount=totalRows??sorted.length;
  const pageCount=Math.max(1,Math.ceil(rowCount/pageSize));
  React.useEffect(()=>{if(page>pageCount-1)updateState({pageIndex:pageCount-1});},[page,pageCount]);
  React.useEffect(()=>{setSelected(current=>{const valid=new Set(rows.map(getRowId));const next=new Set([...current].filter(id=>valid.has(id)));return next.size===current.size?current:next;});},[rows,getRowId]);
  const pageRows=manualPagination?sorted:sorted.slice(page*pageSize,(page+1)*pageSize);
  const selectedRows=rows.filter(row=>selected.has(getRowId(row)));
  const pageIds=pageRows.map(getRowId);
  const allPageSelected=pageIds.length>0&&pageIds.every(id=>selected.has(id));
  const togglePage=()=>setSelected(current=>{const next=new Set(current);if(allPageSelected)pageIds.forEach(id=>next.delete(id));else pageIds.forEach(id=>next.add(id));return next;});
  const toggleRow=(id:string|number)=>setSelected(current=>{const next=new Set(current);next.has(id)?next.delete(id):next.add(id);return next;});
  const colspan=visibleColumns.length+(selection?1:0)+(rowActions?1:0);
  return <div className={cn('ui-data-grid',className)}>
    <div className="ui-data-grid-toolbar">

      <div className="ui-data-grid-toolbar-actions">
        {serverSearch && labels.search && <input aria-label={labels.search} placeholder={labels.search} value={state.globalFilter} onChange={event=>updateState({globalFilter:event.target.value,pageIndex:0})} className="h-8 min-w-40 rounded-md border bg-background px-2 text-sm" />}
        {toolbarActions}
        {selectedRows.length>0&&<><span className="ui-data-grid-selected">{selectedRows.length} {labels.selected}</span>{bulkActions.map(action=><Button key={action.label} size="sm" variant={action.destructive?'destructive':'outline'} onClick={()=>{action.onSelect(selectedRows);setSelected(new Set());}}>{action.label}</Button>)}</>}
        <Popover.Root><Popover.Trigger render={<Button size="icon" variant="ghost" className="ui-data-grid-column-trigger" aria-label={labels.columns} title={labels.columns}/>}><Settings2 size={16}/></Popover.Trigger><PopoverContent align="end" className="ui-data-grid-column-menu" aria-label={labels.columns}><div className="ui-data-grid-menu-title">{labels.columns}</div>{orderedColumns.map((column,index)=><div key={column.id} className="ui-data-grid-column-option"><Checkbox aria-label={String(column.header)} checked={state.columnVisibility[column.id]!==false} onCheckedChange={checked=>updateState(current=>({...current,columnVisibility:{...current.columnVisibility,[column.id]:checked}}))}/><span className="min-w-0 flex-1">{column.header}</span><button type="button" aria-label={`Move ${column.id} left`} disabled={index===0} onClick={()=>updateState(current=>({...current,columnOrder:orderedColumns.map(item=>item.id).filter(id=>id!==column.id).flatMap((id,i)=>i===index-1?[column.id,id]:[id])}))}>←</button><button type="button" aria-label={`Move ${column.id} right`} disabled={index===orderedColumns.length-1} onClick={()=>updateState(current=>({...current,columnOrder:orderedColumns.map(item=>item.id).filter(id=>id!==column.id).flatMap((id,i)=>i===index?[id,column.id]:[id])}))}>→</button></div>)}{!columns.length&&<span className="text-muted-foreground">{labels.noColumns}</span>}</PopoverContent></Popover.Root>
      </div>
    </div>
    <Table><TableHeader><TableRow>{selection&&<TableHead className="ui-data-grid-select-cell"><Checkbox aria-label={labels.selectAll} checked={allPageSelected} indeterminate={pageIds.some(id=>selected.has(id))&&!allPageSelected} onCheckedChange={togglePage}/></TableHead>}{visibleColumns.map(column=><TableHead key={column.id} className={column.className} style={state.columnSizing[column.id]?{width:state.columnSizing[column.id],minWidth:state.columnSizing[column.id]}:undefined} aria-sort={sort?.id===column.id?(sort.direction==='asc'?'ascending':'descending'):column.sortValue?'none':undefined}><span className="inline-flex items-center gap-1">{column.sortValue?<button type="button" className="ui-data-grid-sort" onClick={()=>updateState({sorting:sort?.id===column.id?{id:column.id,direction:sort.direction==='asc'?'desc':'asc'}:{id:column.id,direction:'asc'},pageIndex:0})}>{column.header}{sort?.id===column.id?(sort.direction==='asc'?<ArrowUp size={12}/>:<ArrowDown size={12}/>):<ArrowUpDown size={12} className="ui-data-grid-sort-idle"/>}</button>:column.header}{(column.filterOptions?.length || column.filterType==='text') ? <details className="ui-data-grid-filter-menu"><summary aria-label={`Filter ${column.id}`} title={`Filter ${column.id}`} data-active={Boolean(state.filters[column.id])}><Filter size={12}/></summary><div className="ui-data-grid-filter-popover"><div className="ui-data-grid-filter-heading">{t("Filter")} · {column.header}</div>{column.filterType==='text'?<input aria-label={`Filter ${column.id}`} className="ui-data-grid-filter-text" value={state.filters[column.id]??''} placeholder={t("Contains")} onChange={event=>updateState(current=>({...current,filters:{...current.filters,[column.id]:event.target.value},pageIndex:0}))}/>:<><button type="button" className="ui-data-grid-filter-reset" onClick={()=>updateState(current=>({...current,filters:{...current.filters,[column.id]:''},pageIndex:0}))}>{t("All")}</button><div className="ui-data-grid-filter-options">{column.filterOptions?.map(option=>{let selected:string[];try{const parsed=JSON.parse(state.filters[column.id]??'[]');selected=Array.isArray(parsed)?parsed:[];}catch{selected=[];}const checked=column.filterType==='single'?state.filters[column.id]===option.value:selected.includes(option.value);return <label key={option.value} className="ui-data-grid-filter-option"><input type={column.filterType==='single'?'radio':'checkbox'} name={`filter-${column.id}`} checked={checked} onChange={event=>updateState(current=>{let currentSelected:string[]=[];try{const parsed=JSON.parse(current.filters[column.id]??'[]');currentSelected=Array.isArray(parsed)?parsed:[];}catch{currentSelected=[];}const next=column.filterType==='single'?(event.target.checked?option.value:''):JSON.stringify(event.target.checked?[...currentSelected.filter(value=>value!==option.value),option.value]:currentSelected.filter(value=>value!==option.value));return {...current,filters:{...current.filters,[column.id]:next},pageIndex:0};})}/><span>{option.label}</span></label>;})}</div></>}</div></details>:null}<button type="button" aria-label={`Resize ${column.id}`} className="ml-auto h-5 w-1 cursor-col-resize touch-none opacity-30 hover:opacity-100" onPointerDown={event=>resizeColumn(column.id,event)}/></span></TableHead>)}{rowActions&&<TableHead className="ui-data-grid-actions-head">{labels.actions}</TableHead>}</TableRow></TableHeader>
      <TableBody>{pageRows.length===0?<TableRow><TableCell colSpan={Math.max(1,colspan)}><div className="ui-table-empty">{empty}</div></TableCell></TableRow>:pageRows.map(row=>{const id=getRowId(row);const actions=rowActions?.(row)??[];return <React.Fragment key={id}><TableRow aria-selected={selected.has(id)||undefined}>{selection&&<TableCell className="ui-data-grid-select-cell"><Checkbox aria-label={`${labels.selectAll} ${id}`} checked={selected.has(id)} onCheckedChange={()=>toggleRow(id)}/></TableCell>}{visibleColumns.map(column=><TableCell key={column.id} className={column.className} style={state.columnSizing[column.id]?{width:state.columnSizing[column.id],minWidth:state.columnSizing[column.id]}:undefined}>{column.cell(row)}</TableCell>)}{rowActions&&<TableCell className="ui-data-grid-actions-cell">{actions.length>0&&<Popover.Root open={openMenu===id} onOpenChange={open=>setOpenMenu(open?id:null)}><Popover.Trigger render={<Button size="icon" variant="ghost" aria-label={`${labels.actions} ${id}`}/>}><MoreHorizontal size={16}/></Popover.Trigger><PopoverContent align="end" className="ui-data-grid-row-menu">{actions.map(action=><button type="button" key={action.label} disabled={action.disabled?.(row)} className={cn('ui-data-grid-row-action',action.destructive&&'is-destructive')} onClick={()=>{action.onSelect(row);setOpenMenu(null);}}>{action.label}</button>)}</PopoverContent></Popover.Root>}</TableCell>}</TableRow>{expandedRowId===id&&renderExpanded&&<TableRow><TableCell colSpan={Math.max(1,colspan)} className="ui-data-grid-expanded">{renderExpanded(row)}</TableCell></TableRow>}</React.Fragment>;})}</TableBody></Table>
    <footer className="ui-data-grid-footer"><span>{rowCount===0?'0':`${page*pageSize+1}–${Math.min((page+1)*pageSize,rowCount)}`} / {rowCount}</span><div className="ui-data-grid-pagination"><label>{labels.rowsPerPage}<select value={pageSize} onChange={event=>updateState({pageSize:Number(event.target.value),pageIndex:0})}>{pageSizeOptions.map(size=><option key={size} value={size}>{size}</option>)}</select></label><span>{labels.page} {page+1} {labels.of} {pageCount}</span><Button size="icon" variant="outline" aria-label={labels.previous} disabled={page===0} onClick={()=>updateState({pageIndex:Math.max(0,page-1)})}><ChevronLeft size={15}/></Button><Button size="icon" variant="outline" aria-label={labels.next} disabled={page+1>=pageCount} onClick={()=>updateState({pageIndex:Math.min(pageCount-1,page+1)})}><ChevronRight size={15}/></Button></div></footer>
  </div>;
}

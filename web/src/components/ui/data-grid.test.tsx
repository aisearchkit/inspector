import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { DataGrid, type DataGridColumn } from './data-grid';

type Row = { id: number; name: string; score: number };
const rows: Row[] = Array.from({length:23},(_,index)=>({id:index+1,name:`node-${String(index+1).padStart(2,'0')}`,score:23-index}));
const columns: DataGridColumn<Row>[]=[
  {id:'name',header:'Node',sortValue:row=>row.name,cell:row=>row.name},
  {id:'score',header:'Score',sortValue:row=>row.score,cell:row=>row.score},
];
const labels={columns:'Columns',search:'Search',selected:'selected',rowsPerPage:'Rows per page',previous:'Previous',next:'Next',page:'Page',of:'of',selectAll:'Select all',actions:'Actions'};
function renderGrid(overrides:Partial<React.ComponentProps<typeof DataGrid<Row>>>={}) { return render(<DataGrid<Row> rows={rows} columns={columns} getRowId={row=>row.id} labels={labels} empty="No rows" {...overrides}/>); }

describe('DataGrid',()=>{
  it('sorts columns and paginates with selectable page sizes',()=>{
    renderGrid();
    fireEvent.click(screen.getByRole('button',{name:/Node/}));
    expect(screen.getAllByRole('row')[1].textContent).toContain('node-01');
    fireEvent.click(screen.getByRole('button',{name:/Node/}));
    expect(screen.getAllByRole('row')[1].textContent).toContain('node-23');
    fireEvent.click(screen.getByRole('button',{name:'Next'}));
    expect(screen.getAllByRole('row')[1].textContent).toContain('node-13');
    fireEvent.change(screen.getByLabelText('Rows per page'),{target:{value:'20'}});
    expect(screen.getAllByRole('row')).toHaveLength(21);
  });
  it('supports server-managed pagination, sorting and filtering without re-slicing server rows',()=>{
    renderGrid({rows:[rows[20],rows[21]],manualPagination:true,manualSorting:true,manualFiltering:true,totalRows:102,pageSize:20});
    expect(screen.getByText('node-21')).toBeTruthy();
    expect(screen.getByText('1–20 / 102')).toBeTruthy();
    fireEvent.click(screen.getByRole('button',{name:'Next'}));
    expect(screen.getByText('Page 2 of 6')).toBeTruthy();
    expect(screen.getByText('node-21')).toBeTruthy();
  });
  it('keeps filtering in column headers and toggles column visibility',()=>{
    const filterColumns: DataGridColumn<Row>[] = [{ ...columns[0], filterType:'text', filterValue:row=>row.name }, columns[1]];
    renderGrid({ columns: filterColumns, searchable:(row,query)=>row.name.includes(query) });
    expect(screen.queryByRole('textbox',{name:'Search'})).toBeNull();
    fireEvent.click(screen.getAllByLabelText('Filter name')[0]);
    fireEvent.change(screen.getByRole('textbox',{name:'Filter name'}),{target:{value:'node-22'}});
    expect(screen.getByText('node-22')).toBeTruthy();
    expect(screen.queryByText('node-01')).toBeNull();
    fireEvent.click(screen.getByRole('button',{name:'Columns'}));
    fireEvent.click(screen.getByRole('checkbox',{name:'Score'}));
    expect(screen.getAllByRole('columnheader')).toHaveLength(1);
  });
  it('filters categorical columns with a checkbox list in the header', () => {
    const filterColumns: DataGridColumn<Row>[] = [columns[0], { ...columns[1], filterValue: row => row.score > 10 ? 'high' : 'low', filterOptions: [{ value: 'high', label: 'High' }, { value: 'low', label: 'Low' }] }];
    renderGrid({ columns: filterColumns });
    fireEvent.click(screen.getByLabelText('Filter score'));
    fireEvent.click(screen.getByRole('checkbox', { name: 'High' }));
    expect(screen.getAllByRole('row')).toHaveLength(11);
    expect(screen.getByText('node-01')).toBeTruthy();
    expect(screen.queryByText('node-20')).toBeNull();
  });
  it('uses an icon-only settings control for column visibility', () => {
    renderGrid();
    const trigger = screen.getByRole('button', { name: 'Columns' });
    expect(trigger.textContent).toBe('');
    fireEvent.click(trigger);
    expect(screen.getByRole('dialog', { name: 'Columns' })).toBeTruthy();
  });
  it('selects rows and invokes bulk actions with the selected data',()=>{
    const onSelect=vi.fn();
    renderGrid({selection:true,bulkActions:[{label:'Archive selected',onSelect}]});
    fireEvent.click(screen.getByRole('checkbox',{name:'Select all 1'}));
    fireEvent.click(screen.getByRole('button',{name:'Archive selected'}));
    expect(onSelect).toHaveBeenCalledWith([rows[0]]);
  });
  it('invokes row actions and renders expanded content',()=>{
    const onSelect=vi.fn();
    renderGrid({rowActions:row=>[{label:'Inspect row',onSelect:()=>onSelect(row)}],expandedRowId:1,renderExpanded:row=><p>Expanded {row.name}</p>});
    expect(screen.getByText('Expanded node-01')).toBeTruthy();
    fireEvent.click(screen.getByRole('button',{name:'Actions 1'}));
    fireEvent.click(screen.getByRole('button',{name:'Inspect row'}));
    expect(onSelect).toHaveBeenCalledWith(rows[0]);
  });
});

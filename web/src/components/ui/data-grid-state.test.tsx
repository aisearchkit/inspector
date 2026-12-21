import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { dataGridQueryKey, dataGridQueryParams, dataGridUrlParams, parseDataGridUrl, parseDataGridState, validateSortField } from './data-grid-state';
import { useDataGridState } from './use-data-grid-state';

describe('shared DataGrid state and server query contract',()=>{
  beforeEach(()=>localStorage.clear());
  it('serializes page, sort, search and filters into the server paging protocol',()=>{
    const params=dataGridQueryParams({pageIndex:2,pageSize:50,sorting:{id:'store_bytes',direction:'desc'},globalFilter:' logs ',filters:{state:'UNASSIGNED',node:''}});
    expect(params.toString()).toBe('page=3&page_size=50&sort=store_bytes&order=desc&q=logs&filter.state.eq=UNASSIGNED');
  });
  it('uses the shared query encoder for deterministic server filters',()=>{
    const params=dataGridQueryParams({pageIndex:0,pageSize:25,sorting:{id:'created_at',direction:'desc'},globalFilter:' audit ',filters:{'outcome.eq':'success','method.in':'POST,PUT'}});
    expect(params.get('page')).toBe('1'); expect(params.get('page_size')).toBe('25');
    expect(params.get('sort')).toBe('created_at'); expect(params.get('order')).toBe('desc');
    expect(params.get('q')).toBe('audit'); expect(params.get('filter.outcome.eq')).toBe('success');
  });
  it('round-trips shareable URL state while leaving column preferences out of the URL',()=>{
    const state={...parseDataGridState({}),pageIndex:4,pageSize:50,sorting:{id:'store',direction:'desc' as const},globalFilter:'logs',filters:{state:'UNASSIGNED'},columnVisibility:{node:false}};
    const params=dataGridUrlParams(state,'shards_');
    const restored=parseDataGridUrl(`?${params.toString()}`,parseDataGridState({}),'shards_');
    expect(restored).toMatchObject({pageIndex:4,pageSize:50,sorting:state.sorting,globalFilter:'logs',filters:{state:'UNASSIGNED'}});
    expect(restored.columnOrder).toEqual([]);
  });
  it('validates sort fields against an explicit allowlist',()=>{expect(validateSortField('docs',['index','docs'],'index')).toBe('docs');expect(validateSortField('bad',['index','docs'],'index')).toBe('index');});
  it('encodes structured filters using field/operator query names',()=>{
    const params=dataGridQueryParams({pageIndex:0,pageSize:50,sorting:null,globalFilter:'',filters:{'docs.gte':'100','index.contains':'logs'}});
    expect(params.get('filter.docs.gte')).toBe('100');
    expect(params.get('filter.index.contains')).toBe('logs');
  });
  it('creates deterministic query keys regardless of filter insertion order',()=>{
    const base={pageIndex:0,pageSize:20,sorting:null,globalFilter:''};
    expect(dataGridQueryKey({...base,filters:{state:'STARTED',node:'n1'}})).toEqual(dataGridQueryKey({...base,filters:{node:'n1',state:'STARTED'}}));
  });
  it('sanitizes invalid persisted state without discarding valid preferences',()=>{
    const parsed=parseDataGridState({pageIndex:-1,pageSize:0,globalFilter:'logs',sorting:{id:'node',direction:'desc'},filters:{state:'STARTED',bad:4},columnVisibility:{node:false,other:'no'}});
    expect(parsed).toMatchObject({pageIndex:0,pageSize:20,globalFilter:'logs',sorting:{id:'node',direction:'desc'},filters:{state:'STARTED'},columnVisibility:{node:false}});
  });
  it('persists and restores grid preferences per storage key',()=>{
    const first=renderHook(()=>useDataGridState({storageKey:'shards',initialState:{pageSize:50}}));
    act(()=>first.result.current.setState({pageIndex:3,globalFilter:'logs',sorting:{id:'store',direction:'desc'},columnVisibility:{node:false},columnOrder:['store','node'],columnSizing:{store:240}}));
    first.unmount();
    const second=renderHook(()=>useDataGridState({storageKey:'shards',initialState:{pageSize:10}}));
    expect(second.result.current.state).toMatchObject({pageIndex:3,pageSize:50,globalFilter:'logs',sorting:{id:'store',direction:'desc'},columnVisibility:{node:false},columnOrder:['store','node'],columnSizing:{store:240}});
  });
  it('restores column layout after a full hook remount using browser localStorage',()=>{
    const first=renderHook(()=>useDataGridState({storageKey:'indices:cluster-7'}));
    act(()=>first.result.current.setState({columnVisibility:{health:false},columnOrder:['store_bytes','name'],columnSizing:{name:310,store_bytes:180}}));
    first.unmount();
    const reloaded=renderHook(()=>useDataGridState({storageKey:'indices:cluster-7'}));
    expect(reloaded.result.current.state.columnVisibility).toEqual({health:false});
    expect(reloaded.result.current.state.columnOrder).toEqual(['store_bytes','name']);
    expect(reloaded.result.current.state.columnSizing).toEqual({name:310,store_bytes:180});
  });
  it('keeps separate feature preferences isolated',()=>{
    const first=renderHook(()=>useDataGridState({storageKey:'indices'}));
    act(()=>first.result.current.setState({globalFilter:'orders'}));
    first.unmount();
    const second=renderHook(()=>useDataGridState({storageKey:'shards'}));
    expect(second.result.current.state.globalFilter).toBe('');
  });
});

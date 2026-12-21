export type DataGridSort = { id: string; direction: 'asc' | 'desc' } | null;
export type DataGridState = {
  sorting: DataGridSort;
  pageIndex: number;
  pageSize: number;
  globalFilter: string;
  filters: Record<string, string>;
  columnVisibility: Record<string, boolean>;
  columnOrder: string[];
  columnSizing: Record<string, number>;
};
export type DataGridQuery = {
  pageIndex: number;
  pageSize: number;
  sorting: DataGridSort;
  globalFilter: string;
  filters?: Record<string, string>;
};
export type DataGridPage<T> = { items: T[]; total: number; page: number; page_size: number };
export type DataGridServerQuery = { pageIndex:number; pageSize:number; sorting:DataGridSort; globalFilter:string; filters?:Record<string,string> };
export function toDataGridServerParams(query:DataGridServerQuery):URLSearchParams {
  const params=new URLSearchParams();
  params.set('page',String(query.pageIndex+1)); params.set('page_size',String(query.pageSize));
  if(query.sorting){params.set('sort',query.sorting.id);params.set('order',query.sorting.direction);}
  if(query.globalFilter.trim())params.set('q',query.globalFilter.trim());
  for(const [key,value] of Object.entries(query.filters??{}).sort(([a],[b])=>a.localeCompare(b))){if(!value.trim())continue; const expression=key.includes('.')?key:`${key}.eq`; params.set(`filter.${expression}`,value.trim());}
  return params;
}
export const DEFAULT_DATA_GRID_STATE: DataGridState = {
  sorting: null, pageIndex: 0, pageSize: 20, globalFilter: '', filters: {}, columnVisibility: {}, columnOrder: [], columnSizing: {},
};

export function dataGridQueryParams(query: DataGridQuery): URLSearchParams { return toDataGridServerParams(query); }

export function dataGridQueryKey(query: DataGridQuery): readonly unknown[] {
  return ['data-grid', query.pageIndex, query.pageSize, query.sorting?.id ?? '', query.sorting?.direction ?? '', query.globalFilter.trim(), ...Object.entries(query.filters ?? {}).sort(([a], [b]) => a.localeCompare(b)).flatMap(([key, value]) => [key, value])];
}

export function parseDataGridState(value: unknown, fallback: DataGridState = DEFAULT_DATA_GRID_STATE): DataGridState {
  if (!value || typeof value !== 'object') return fallback;
  const candidate = value as Partial<DataGridState>;
  const sorting = candidate.sorting && typeof candidate.sorting.id === 'string' && (candidate.sorting.direction === 'asc' || candidate.sorting.direction === 'desc') ? candidate.sorting : fallback.sorting;
  const pageIndex = Number.isInteger(candidate.pageIndex) && (candidate.pageIndex ?? -1) >= 0 ? candidate.pageIndex! : fallback.pageIndex;
  const pageSize = Number.isInteger(candidate.pageSize) && (candidate.pageSize ?? 0) > 0 ? candidate.pageSize! : fallback.pageSize;
  const filters = candidate.filters && typeof candidate.filters === 'object' ? Object.fromEntries(Object.entries(candidate.filters).filter((entry): entry is [string, string] => typeof entry[1] === 'string')) : fallback.filters;
  const columnVisibility = candidate.columnVisibility && typeof candidate.columnVisibility === 'object' ? Object.fromEntries(Object.entries(candidate.columnVisibility).filter((entry): entry is [string, boolean] => typeof entry[1] === 'boolean')) : fallback.columnVisibility;
  const columnOrder = Array.isArray(candidate.columnOrder) ? candidate.columnOrder.filter((item): item is string => typeof item === 'string') : fallback.columnOrder;
  const columnSizing = candidate.columnSizing && typeof candidate.columnSizing === 'object' ? Object.fromEntries(Object.entries(candidate.columnSizing).filter((entry): entry is [string, number] => typeof entry[1] === 'number' && Number.isFinite(entry[1]) && entry[1] >= 40 && entry[1] <= 1200)) : fallback.columnSizing;
  return { sorting, pageIndex, pageSize, globalFilter: typeof candidate.globalFilter === 'string' ? candidate.globalFilter : fallback.globalFilter, filters, columnVisibility, columnOrder, columnSizing };
}

export type FilterDefinition = { id: string; label: string; type: 'select' | 'text' | 'number' | 'date'; operators: Array<'eq' | 'neq' | 'contains' | 'gt' | 'gte' | 'lt' | 'lte' | 'in'>; options?: Array<{ value: string; label: string }> };
export function validateSortField(sort: string | null | undefined, allowed: readonly string[], fallback: string): string { return sort && allowed.includes(sort) ? sort : fallback; }
export function dataGridUrlParams(state: DataGridState, prefix = 'grid_'): URLSearchParams { const params = new URLSearchParams(); params.set(`${prefix}page`, String(state.pageIndex + 1)); params.set(`${prefix}size`, String(state.pageSize)); if (state.sorting) { params.set(`${prefix}sort`, state.sorting.id); params.set(`${prefix}order`, state.sorting.direction); } if (state.globalFilter) params.set(`${prefix}q`, state.globalFilter); Object.entries(state.filters).forEach(([key,value]) => { if (value) params.set(`${prefix}f_${key}`, value); }); return params; }
export function parseDataGridUrl(search: string, base: DataGridState = DEFAULT_DATA_GRID_STATE, prefix = 'grid_'): DataGridState { const params = new URLSearchParams(search); const page = Number(params.get(`${prefix}page`)); const size = Number(params.get(`${prefix}size`)); const sort = params.get(`${prefix}sort`); const order = params.get(`${prefix}order`); const filters = { ...base.filters }; params.forEach((value,key) => { if (key.startsWith(`${prefix}f_`)) filters[key.slice((`${prefix}f_`).length)] = value; }); return { ...base, pageIndex: Number.isInteger(page) && page > 0 ? page - 1 : base.pageIndex, pageSize: [10,20,50,100,200].includes(size) ? size : base.pageSize, sorting: sort && (order === 'asc' || order === 'desc') ? { id: sort, direction: order } : base.sorting, globalFilter: params.get(`${prefix}q`) ?? base.globalFilter, filters }; }

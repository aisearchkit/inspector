import { useCallback, useEffect, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { DEFAULT_DATA_GRID_STATE, dataGridQueryKey, type DataGridState } from '@/components/ui/data-grid-state';
import type { DataGridPage, ServerGridParams } from '@/services/api';

export function useServerDiagnosticGrid<T>(
  clusterId: number,
  resource: string,
  load: (params: ServerGridParams, signal: AbortSignal) => Promise<DataGridPage<T>>,
) {
  const [state, setState] = useState<DataGridState>(() => ({ ...DEFAULT_DATA_GRID_STATE, pageSize: 20 }));
  const [snapshot, setSnapshot] = useState<number | undefined>();
  const queryParams = useMemo<ServerGridParams>(() => ({
    pageIndex: state.pageIndex,
    pageSize: state.pageSize,
    sorting: state.sorting,
    globalFilter: state.globalFilter,
    filters: Object.fromEntries(Object.entries(state.filters).map(([field, value]) => [`${field}.${['state', 'severity', 'status', 'transition'].includes(field) ? 'eq' : 'contains'}`, value])),
    snapshot,
  }), [state.pageIndex, state.pageSize, state.sorting, state.globalFilter, state.filters, snapshot]);
  const query = useQuery({
    queryKey: ['cluster', clusterId, 'diagnostics-grid', resource, ...dataGridQueryKey({ ...state, filters: state.filters }), snapshot ?? 'new'],
    queryFn: ({ signal }) => load(queryParams, signal),
    enabled: clusterId > 0,
    placeholderData: previous => previous,
  });
  useEffect(() => {
    if (snapshot === undefined && query.data?.snapshot !== undefined) setSnapshot(query.data.snapshot);
  }, [snapshot, query.data?.snapshot]);
  const onStateChange = useCallback((next: DataGridState) => {
    const criteriaChanged = next.pageSize !== state.pageSize
      || next.sorting?.id !== state.sorting?.id
      || next.sorting?.direction !== state.sorting?.direction
      || next.globalFilter !== state.globalFilter
      || JSON.stringify(next.filters) !== JSON.stringify(state.filters);
    if (criteriaChanged) setSnapshot(undefined);
    setState(next);
  }, [state]);
  const refresh = useCallback(() => { setSnapshot(undefined); return query.refetch(); }, [query.refetch]);
  return { state, onStateChange, query, refresh, snapshot: query.data?.snapshot ?? snapshot };
}

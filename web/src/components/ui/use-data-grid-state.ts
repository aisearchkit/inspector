import { useCallback, useEffect, useMemo, useState } from 'react';
import { DEFAULT_DATA_GRID_STATE, parseDataGridState, dataGridUrlParams, parseDataGridUrl, type DataGridState } from './data-grid-state';

const STORAGE_VERSION = 1;
function readStoredState(key: string | undefined, initial: DataGridState): DataGridState {
  if (!key || typeof window === 'undefined') return initial;
  try {
    const raw = window.localStorage.getItem(`inspect:data-grid:v${STORAGE_VERSION}:${key}`);
    return raw ? parseDataGridState(JSON.parse(raw), initial) : initial;
  } catch { return initial; }
}

export function useDataGridState(options: { storageKey?: string; initialState?: Partial<DataGridState>; urlSync?: boolean; urlPrefix?: string } = {}) {
  const initial = useMemo(() => parseDataGridState(options.initialState, { ...DEFAULT_DATA_GRID_STATE, ...options.initialState }), []);
  const [state, setState] = useState<DataGridState>(() => { const stored = readStoredState(options.storageKey, initial); return options.urlSync && typeof window !== 'undefined' ? parseDataGridUrl(window.location.search, stored, options.urlPrefix) : stored; });
  const [activeStorageKey, setActiveStorageKey] = useState(options.storageKey);
  useEffect(() => { if (!options.urlSync) return; const onPopState = () => setState(current => ({ ...current, ...parseDataGridUrl(window.location.search, current, options.urlPrefix) })); window.addEventListener('popstate', onPopState); return () => window.removeEventListener('popstate', onPopState); }, [options.urlSync, options.urlPrefix]);
  useEffect(() => { if (!options.urlSync || typeof window === 'undefined') return; const params = dataGridUrlParams(state, options.urlPrefix); const url = new URL(window.location.href); for (const key of [...url.searchParams.keys()]) if (key.startsWith(options.urlPrefix ?? 'grid_')) url.searchParams.delete(key); params.forEach((value,key)=>url.searchParams.set(key,value)); window.history.replaceState(window.history.state, '', url); }, [state, options.urlSync, options.urlPrefix]);
  useEffect(() => { if (activeStorageKey !== options.storageKey) { setState(readStoredState(options.storageKey, initial)); setActiveStorageKey(options.storageKey); } }, [activeStorageKey, options.storageKey, initial]);
  useEffect(() => {
    if (!options.storageKey) return;
    try {
      window.localStorage.setItem(`inspect:data-grid:v${STORAGE_VERSION}:${options.storageKey}`, JSON.stringify(state));
    } catch { /* Storage can be disabled or full; the grid remains usable for this session. */ }
  }, [options.storageKey, state]);
  const update = useCallback((patch: Partial<DataGridState> | ((current: DataGridState) => DataGridState)) => {
    setState(current => typeof patch === 'function' ? patch(current) : { ...current, ...patch });
  }, []);
  const reset = useCallback(() => setState(initial), [initial]);
  return { state, setState: update, reset };
}

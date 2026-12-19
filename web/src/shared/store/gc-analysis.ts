import { useSyncExternalStore } from 'react';
import type { GCAnalysis } from '@/features/offline-analysis/lib/gc-parser';

type Snapshot = { clusterId?: number; analyses: GCAnalysis[] };
type State = Snapshot & { setAnalyses: (clusterId: number, value: GCAnalysis[] | ((current: GCAnalysis[]) => GCAnalysis[])) => void };
let snapshot: Snapshot = { clusterId: undefined, analyses: [] };
const listeners = new Set<() => void>();
const subscribe = (listener: () => void) => { listeners.add(listener); return () => listeners.delete(listener); };
const getSnapshot = () => snapshot;
function setAnalyses(clusterId: number, value: GCAnalysis[] | ((current: GCAnalysis[]) => GCAnalysis[])) {
  snapshot = { clusterId, analyses: typeof value === 'function' ? value(snapshot.clusterId === clusterId ? snapshot.analyses : []) : value };
  listeners.forEach(listener => listener());
}
export function useGCAnalysisStore<T>(selector: (state: State) => T): T {
  const state = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  return selector({ ...state, setAnalyses });
}

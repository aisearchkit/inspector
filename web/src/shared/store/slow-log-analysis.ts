import { useSyncExternalStore } from 'react';
import type { SlowLogAnalysis } from '@/features/offline-analysis/lib/slow-log-parser';

type Snapshot = { clusterId?: number; analyses: SlowLogAnalysis[] };
type State = Snapshot & { setAnalyses: (clusterId: number, value: SlowLogAnalysis[] | ((current: SlowLogAnalysis[]) => SlowLogAnalysis[])) => void };
let snapshot: Snapshot = { clusterId: undefined, analyses: [] };
const listeners = new Set<() => void>();
const subscribe = (listener: () => void) => { listeners.add(listener); return () => listeners.delete(listener); };
const getSnapshot = () => snapshot;
function setAnalyses(clusterId: number, value: SlowLogAnalysis[] | ((current: SlowLogAnalysis[]) => SlowLogAnalysis[])) {
  snapshot = { clusterId, analyses: typeof value === 'function' ? value(snapshot.clusterId === clusterId ? snapshot.analyses : []) : value };
  listeners.forEach(listener => listener());
}
export function useSlowLogAnalysisStore<T>(selector: (state: State) => T): T {
  const state = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  return selector({ ...state, setAnalyses });
}

import { useSyncExternalStore } from 'react';

export type IncidentMarker = {
  timestamp: number;
  kind: 'slow-query' | 'gc-pause';
  nodeId?: string;
  nodeName?: string;
  label: string;
  detail: string;
  value?: number;
};
type Snapshot = {
  clusterId?: number;
  timestamp?: number;
  source?: 'slow-log' | 'gc-log' | 'performance';
  window?: [number, number];
  markers: IncidentMarker[];
};
type State = Snapshot & {
  setCursor: (clusterId: number, timestamp: number, source: Snapshot['source'], markers?: IncidentMarker[]) => void;
  setMarkers: (clusterId: number, markers: IncidentMarker[]) => void;
  setWindow: (clusterId: number, window: [number, number] | null) => void;
  clearCursor: (clusterId: number) => void;
};
let snapshot: Snapshot = { markers: [] };
const listeners = new Set<() => void>();
const subscribe = (listener: () => void) => { listeners.add(listener); return () => listeners.delete(listener); };
const getSnapshot = () => snapshot;
function notify() { listeners.forEach(listener => listener()); }
function setCursor(clusterId: number, timestamp: number, source: Snapshot['source'], markers?: IncidentMarker[]) {
  if (!Number.isFinite(timestamp)) return;
  snapshot = snapshot.clusterId === clusterId
    ? { ...snapshot, clusterId, timestamp, source, ...(markers ? { markers } : {}) }
    : { clusterId, timestamp, source, markers: markers ?? [] };
  notify();
}
function setMarkers(clusterId: number, markers: IncidentMarker[]) {
  snapshot = snapshot.clusterId === clusterId
    ? { ...snapshot, markers }
    : { clusterId, markers };
  notify();
}
function setWindow(clusterId: number, window: [number, number] | null) {
  snapshot = snapshot.clusterId === clusterId
    ? { ...snapshot, clusterId, window: window ?? undefined }
    : { clusterId, window: window ?? undefined, markers: [] };
  notify();
}
function clearCursor(clusterId: number) {
  if (snapshot.clusterId !== clusterId) return;
  snapshot = { markers: [] };
  notify();
}
export function useIncidentCursor<T>(selector: (state: State) => T): T {
  const state = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  return selector({ ...state, setCursor, setMarkers, setWindow, clearCursor });
}

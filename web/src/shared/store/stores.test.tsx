import { act, renderHook } from '@testing-library/react';
import { describe, expect, it, beforeEach } from 'vitest';
import { useSettingsStore } from './settings';
import { useGCAnalysisStore } from './gc-analysis';
import { useSlowLogAnalysisStore } from './slow-log-analysis';

describe('lightweight external stores', () => {
  beforeEach(() => localStorage.clear());

  it('persists settings preferences and notifies subscribers', () => {
    const { result } = renderHook(() => useSettingsStore(state => state.theme));
    const { result: setTheme } = renderHook(() => useSettingsStore(state => state.setTheme));
    act(() => setTheme.current('dark'));
    expect(result.current).toBe('dark');
    expect(JSON.parse(localStorage.getItem('inspect-preferences') || '{}')).toMatchObject({ theme: 'dark' });
  });


  it('keeps imported slow-log analysis updates scoped to the active cluster', () => {
    const { result: clusterId } = renderHook(() => useSlowLogAnalysisStore(state => state.clusterId));
    const { result: analyses } = renderHook(() => useSlowLogAnalysisStore(state => state.analyses));
    const { result: setAnalyses } = renderHook(() => useSlowLogAnalysisStore(state => state.setAnalyses));
    act(() => setAnalyses.current(84, []));
    expect(clusterId.current).toBe(84);
    expect(analyses.current).toEqual([]);
    act(() => setAnalyses.current(84, current => [...current]));
    expect(analyses.current).toEqual([]);
  });

  it('keeps imported GC analysis updates scoped to the active cluster', () => {
    const { result: clusterId } = renderHook(() => useGCAnalysisStore(state => state.clusterId));
    const { result: analyses } = renderHook(() => useGCAnalysisStore(state => state.analyses));
    const { result: setAnalyses } = renderHook(() => useGCAnalysisStore(state => state.setAnalyses));
    act(() => setAnalyses.current(42, []));
    expect(clusterId.current).toBe(42);
    expect(analyses.current).toEqual([]);
    act(() => setAnalyses.current(42, current => [...current]));
    expect(analyses.current).toEqual([]);
  });
});

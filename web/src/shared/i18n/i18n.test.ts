import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import i18n from './index';
import { useSettingsStore } from '@/shared/store/settings';
import { diagnosticMessage } from './diagnostics';

describe('application internationalization', () => {
  beforeEach(async () => {
    localStorage.clear();
    await i18n.changeLanguage('en-US');
  });

  it('loads lazy feature catalogs without adding them to the application shell', async () => {
    await import('./features');
    await i18n.changeLanguage('zh-CN');
    expect(i18n.t('Node topology', { ns: 'features' })).toBe('节点拓扑');
    await i18n.changeLanguage('en-US');
    expect(i18n.t('Node topology', { ns: 'features' })).toBe('Node topology');
  });


  it('renders backend diagnostic codes with localized templates and structured parameters', async () => {
    await import('./features');
    await i18n.changeLanguage('zh-CN');
    expect(diagnosticMessage('PERFORMANCE_NODE_CPU_HIGH', 'summary', { node: 'data-a', cpu_percent: 96 }, 'fallback')).toBe('节点 data-a 的 CPU 使用率为 96%。');
    expect(diagnosticMessage('INDEX_NO_REPLICAS', 'summary', undefined, 'Legacy English summary', 'inspection')).toBe('诊断详情暂不可用');
    expect(diagnosticMessage('ROOT_CAUSE_INDEX_NO_REPLICAS', 'description', { index: 'orders' }, 'fallback', 'rootCause')).toContain('orders');
    expect(diagnosticMessage('ROOT_CAUSE_ALLOCATION_DISK_WATERMARK', 'description', { deciders: 'disk_threshold' }, 'fallback', 'rootCause')).toContain('disk_threshold');
    expect(diagnosticMessage('UNKNOWN_LEGACY_CODE', 'summary', undefined, 'Legacy English summary')).toBe('诊断详情暂不可用');
    expect(diagnosticMessage('INDEX_PRIMARY_SHARD_LARGE', 'title', undefined, 'fallback', 'rule')).toBe('主分片过大');
    expect(diagnosticMessage('RECOMMENDATION_INFERRED', 'title', undefined, 'fallback', 'recommendation')).toBe('解决有证据支持的分配阻塞');
    await i18n.changeLanguage('en-US');
    expect(diagnosticMessage('PERFORMANCE_NODE_CPU_HIGH', 'summary', { node: 'data-a', cpu_percent: 96 }, 'fallback')).toBe('Node data-a CPU usage is 96%.');
    expect(diagnosticMessage('UNKNOWN_LEGACY_CODE', 'summary', undefined, '旧版中文摘要')).toBe('Diagnostic details unavailable');
  });

  it('switches languages immediately and persists the preference', async () => {
    const { result } = renderHook(() => useSettingsStore(state => ({ language: state.language, setLanguage: state.setLanguage })));
    act(() => result.current.setLanguage('zh-CN'));
    await waitFor(() => expect(i18n.language).toBe('zh-CN'));
    expect(result.current.language).toBe('zh-CN');
    expect(i18n.t('Overview')).toBe('总览');
    expect(JSON.parse(localStorage.getItem('inspect-preferences') || '{}').language).toBe('zh-CN');
    act(() => result.current.setLanguage('en-US'));
    await waitFor(() => expect(i18n.language).toBe('en-US'));
    expect(i18n.t('Overview')).toBe('Overview');
  });
});

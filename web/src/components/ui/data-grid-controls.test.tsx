import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { DataGridRequestStatus } from './data-grid-controls';
import i18n from '@/shared/i18n';

describe('DataGridRequestStatus', () => {
  it('announces an upstream error and exposes retry', () => {
    const retry = vi.fn(); render(<DataGridRequestStatus loading={false} error="cluster returned 502 Bad Gateway" onRetry={retry}/>);
    expect(screen.getByRole('alert').textContent).toContain('Request failed');
    expect(screen.getByRole('alert').querySelector('[title]')?.getAttribute('title')).toBe('cluster returned 502 Bad Gateway');
    fireEvent.click(screen.getByRole('button',{name:'Retry'})); expect(retry).toHaveBeenCalledOnce();
  });
  it('announces offline state and exposes retry', () => {
    const retry = vi.fn(); render(<DataGridRequestStatus loading={false} error="Unable to reach the Inspect service. Check that it is running and try again." onRetry={retry}/>);
    expect(screen.getByRole('alert').textContent).toContain('Request failed');
    fireEvent.click(screen.getByRole('button',{name:'Retry'})); expect(retry).toHaveBeenCalledOnce();
  });
  it('shows localized cached/partial state and keeps refresh available', async () => {
    await i18n.changeLanguage('zh-CN');
    const refresh = vi.fn(); render(<DataGridRequestStatus loading={false} refreshing={false} partial onRefresh={refresh}/>);
    expect(screen.getByRole('status', { name: '正在更新，当前显示缓存结果' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button',{name:'刷新'})); expect(refresh).toHaveBeenCalledOnce();
    await i18n.changeLanguage('en-US');
  });
  it('shows loading and empty states', () => {
    const {rerender}=render(<DataGridRequestStatus loading/>); expect(screen.getByRole('status')).toBeTruthy();
    rerender(<DataGridRequestStatus loading={false} empty/>); expect(screen.getByText('No results')).toBeTruthy();
  });
});

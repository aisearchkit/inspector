import React from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { NodesPanel } from './NodesPanel';
import '@/shared/i18n/features';

const makeNode = (name: string, heap: number, uptime: number) => ({
  id: `id-${name}`, name, roles: ['data'], heap_percent: heap, cpu_percent: heap / 2,
  disk_percent: 20, thread_pool_queue: 0, thread_pool_active: 2, thread_pool_rejected: 0,
  uptime_millis: uptime,
});
afterEach(() => vi.unstubAllGlobals());

describe('NodesPanel dense inventory', () => {
  it('treats Elasticsearch negative CPU and heap sentinels as unavailable, not zero', async () => {
    const nodes = [makeNode('known', 20, 60_000), makeNode('unavailable', -1, 0)];
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(nodes), { status: 200 })));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { container } = render(<QueryClientProvider client={client}><NodesPanel clusterId={3}/></QueryClientProvider>);
    const table = await screen.findByRole('table', { name: 'Node inventory' });
    const firstNode = () => container.querySelector('.nodes-table tbody tr td:first-child')?.textContent;
    await waitFor(() => expect(firstNode()).toContain('known'));
    expect(container.querySelectorAll('.node-table-pressure.is-unavailable').length).toBeGreaterThanOrEqual(2);
    fireEvent.click(within(table).getByRole('button', { name: /Runtime/ }));
    await waitFor(() => expect(firstNode()).toContain('known'));
    expect(within(table).getAllByText('—').length).toBeGreaterThanOrEqual(3);
  });

  it('filters nodes by an exact Elasticsearch role', async () => {
    const nodes = [makeNode('data-node', 50, 60_000), { ...makeNode('master-node', 20, 60_000), roles: ['master'] }];
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(nodes), { status: 200 })));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { container } = render(<QueryClientProvider client={client}><NodesPanel clusterId={3}/></QueryClientProvider>);
    const table = await screen.findByRole('table', { name: 'Node inventory' });
    fireEvent.click(container.querySelector('.nodes-table th details > summary')!);
    fireEvent.click(screen.getByRole('button', { name: 'Filter by role' }));
    fireEvent.click(await screen.findByRole('option', { name: 'data' }));
    await waitFor(() => expect(within(table).getAllByRole('row')).toHaveLength(2));
    expect(container.querySelector('.nodes-table tbody')?.textContent).toContain('data-node');
    expect(container.querySelector('.nodes-table tbody')?.textContent).not.toContain('master-node');
  });
  it('renders 100 nodes as a sortable table and sorts by heap and runtime', async () => {
    const nodes = Array.from({ length: 100 }, (_, index) => makeNode(`node-${String(index).padStart(3, '0')}`, 100 - index, (index + 1) * 60_000));
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(nodes), { status: 200 })));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { container } = render(<QueryClientProvider client={client}><NodesPanel clusterId={3}/></QueryClientProvider>);
    const table = await screen.findByRole('table', { name: 'Node inventory' });
    await waitFor(() => expect(within(table).getAllByRole('row')).toHaveLength(101));
    expect(screen.getByText('100 / 100 nodes')).toBeTruthy();
    const firstNode = () => container.querySelector('.nodes-table tbody tr td:first-child')?.textContent;
    expect(firstNode()).toContain('node-000');
    fireEvent.click(within(table).getByRole('button', { name: /Runtime/ }));
    await waitFor(() => expect(firstNode()).toContain('node-099'));
    fireEvent.click(screen.getByRole('button', { name: 'Sort by' }));
    fireEvent.click(await screen.findByRole('option', { name: 'Node name' }));
    await waitFor(() => expect(firstNode()).toContain('node-000'));
  });
});

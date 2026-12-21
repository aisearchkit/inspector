import React from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ExplorerPanel } from './ExplorerPanel';

const summary = {
  nodes: [], recoveries: [], cluster_settings: {}, shard_count: 251,
  unassigned_shards: 1, relocating_shards: 0, initializing_shards: 0, shard_distribution: [],
};
const shard = (index: string) => ({ index, shard: '0', primary: 'p', state: 'STARTED', docs: '10', store: '1024', ip: '127.0.0.1', node: 'node-a', unassigned_reason: '' });

afterEach(() => vi.unstubAllGlobals());

describe('ExplorerPanel server-side shard pagination', () => {
  it('requests bounded pages and sends filters to the server', async () => {
    const requests: URL[] = [];
    vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL) => {
      const url = new URL(String(input), 'http://localhost');
      requests.push(url);
      if (url.pathname.endsWith('/explorer/summary')) return new Response(JSON.stringify(summary), { status: 200 });
      const page = Number(url.searchParams.get('page') || '1');
      const query = url.searchParams.get('filter.index.contains') || url.searchParams.get('q') || '';
      const result = query ? { items: [shard('logs-z')], total: 1, page: 1, page_size: 50 } : { items: [shard(page === 1 ? 'logs-a' : 'logs-z')], total: 251, page, page_size: 200 };
      return new Response(JSON.stringify(result), { status: 200 });
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(<QueryClientProvider client={client}><ExplorerPanel clusterId={9} mode="shards"/></QueryClientProvider>);

    expect(await screen.findByText('logs-a')).toBeTruthy();
    expect(requests.some(url => url.pathname.endsWith('/explorer/shards') && url.searchParams.get('page') === '1' && url.searchParams.get('page_size') === '200')).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Next' }));
    expect(await screen.findByText('logs-z')).toBeTruthy();
    await waitFor(() => expect(requests.some(url => url.pathname.endsWith('/explorer/shards') && url.searchParams.get('page') === '2')).toBe(true));

    fireEvent.change(screen.getByRole('textbox', { name: 'Index' }), { target: { value: 'logs-z' } });
    await waitFor(() => expect(requests.some(url => url.pathname.endsWith('/explorer/shards') && url.searchParams.get('filter.index.contains') === 'logs-z' && url.searchParams.get('page') === '1')).toBe(true));
    await waitFor(() => expect(screen.queryByText(/updating/)).toBeNull());
    expect(screen.getByText(content => content.includes('1 shard copies') && content.includes('page 1 of 1'))).toBeTruthy();
  });
});

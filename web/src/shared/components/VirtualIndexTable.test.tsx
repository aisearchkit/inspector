import { afterEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { VirtualIndexTable } from './VirtualIndexTable';
import type { IndexInfo } from '@/services/api';
import i18n from '@/shared/i18n';

function makeIndices(count: number): IndexInfo[] {
  return Array.from({ length: count }, (_, i) => ({
    name: `logs-${String(i).padStart(6, '0')}`,
    health: i % 17 === 0 ? 'yellow' : 'green', status: 'open', primaries: 3,
    replicas: 1, docs: i * 1000, deleted_docs: i * 3, store_bytes: i * 1024 * 1024,
    primary_store_bytes: i * 512 * 1024, field_count: 40 + (i % 100),
  }));
}

describe('VirtualIndexTable', () => {
  afterEach(async () => { window.localStorage.removeItem('inspect:data-grid:v1:indices-v2'); await i18n.changeLanguage('en-US'); });

  it('translates table controls and column headers', async () => {
    await i18n.changeLanguage('zh-CN');
    const { container } = render(<VirtualIndexTable data={makeIndices(10)} />);
    expect(container.querySelector('section')?.getAttribute('aria-label')).toBe('索引表格');
    expect(screen.getByRole('textbox', { name: '筛选索引' })).toBeTruthy();
    expect(container.querySelector('thead')?.textContent).toContain('健康状态');
    expect(screen.getByRole('button', {name:'列显示'})).toBeTruthy();
  });
  it.each([10_000, 50_000])('keeps the rendered row count bounded for %i records', async count => {
    const { container } = render(<VirtualIndexTable data={makeIndices(count)} />);
    expect(screen.getByText(`${count.toLocaleString('en-US')} indices`)).toBeTruthy();
    await waitFor(() => {
      const rows = container.querySelectorAll('tbody tr[data-index]');
      expect(rows.length).toBeGreaterThan(0);
      expect(rows.length).toBeLessThanOrEqual(40);
    });
  });

  it('shows all index columns after upgrading from the previous hidden-primary-size default', async () => {
    window.localStorage.setItem('inspect:data-grid:v1:indices', JSON.stringify({ columnVisibility: { primary_store_bytes: false } }));
    const { container } = render(<VirtualIndexTable data={makeIndices(3)} />);
    expect(container.querySelectorAll('thead th')).toHaveLength(9);
    expect(container.querySelector('thead')?.textContent).toContain('Primary size');
  });

  it('keeps header and body columns on identical fixed widths', async () => {
    const { container } = render(<VirtualIndexTable data={makeIndices(10)} />);
    await waitFor(() => expect(container.querySelector('tbody tr[data-index]')).toBeTruthy());
    const headers = Array.from(container.querySelectorAll('thead th'));
    const cells = Array.from(container.querySelector('tbody tr[data-index]')?.querySelectorAll('td') ?? []);
    expect(headers).toHaveLength(9);
    expect(cells).toHaveLength(headers.length);
    headers.forEach((header, index) => {
      expect((header as HTMLElement).style.flex).toBe((cells[index] as HTMLElement).style.flex);
      expect((header as HTMLElement).style.width).toBe((cells[index] as HTMLElement).style.width);
    });
    expect(headers.map(header => header.textContent).join(' ')).toContain('Primary shards');
    expect(headers.map(header => header.textContent).join(' ')).toContain('Store size');
    expect(headers.map(header => header.textContent).join(' ')).toContain('Primary size');
  });

  it('sorts index rows by numeric and text values in both directions', async () => {
    window.localStorage.removeItem('inspect:data-grid:v1:indices-v2');
    const data = makeIndices(4);
    const { container } = render(<VirtualIndexTable data={data} />);
    const firstName = () => container.querySelector('tbody tr[data-index] td.is-selectable')?.textContent;
    await waitFor(() => expect(firstName()).toBe('logs-000003'));
    fireEvent.click(screen.getByRole('button', { name: /Sort column: Index/i }));
    await waitFor(() => expect(firstName()).toBe('logs-000000'));
    fireEvent.click(screen.getByRole('button', { name: /Sort column: Store size/i }));
    await waitFor(() => expect(firstName()).toBe('logs-000003'));
    expect(container.querySelector('thead th[aria-sort="descending"]')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Sort column: Store size/i }));
    await waitFor(() => expect(firstName()).toBe('logs-000000'));
    expect(container.querySelector('thead th[aria-sort="ascending"]')).toBeTruthy();
  });

  it('filters indices by health using the compact toolbar selector', async () => {
    const { container } = render(<VirtualIndexTable data={makeIndices(20)} />);
    fireEvent.click(screen.getByRole('button', { name: 'Filter health' }));
    fireEvent.click(await screen.findByRole('option', { name: 'Yellow' }));
    await waitFor(() => expect(container.querySelectorAll('tbody tr[data-index]')).toHaveLength(2));
    expect(screen.getByText('2 indices')).toBeTruthy();
  });

  it('renders health as a compact color dot with an accessible status label', async () => {
    const data = makeIndices(3).map((item, index) => ({ ...item, health: ['green', 'yellow', 'red'][index] }));
    const { container } = render(<VirtualIndexTable data={data} />);
    expect(container.querySelectorAll('.index-health-indicator')).toHaveLength(3);
    expect(screen.getByRole('img', { name: 'green' })).toBeTruthy();
    expect(screen.getByRole('img', { name: 'yellow' })).toBeTruthy();
    expect(screen.getByRole('img', { name: 'red' })).toBeTruthy();
    expect(container.querySelector('.index-health-indicator')?.textContent).toBe('');
  });

  it('selects an index from its name cell', async () => {
    const selected: string[] = [];
    const { container } = render(<VirtualIndexTable data={makeIndices(100)} onSelect={record => selected.push(record.name)} />);
    await waitFor(() => expect(container.querySelector('tbody td.is-selectable')).toBeTruthy());
    fireEvent.click(container.querySelector('tbody td.is-selectable')!);
    expect(selected).toHaveLength(1);
    expect(selected[0]).toBe('logs-000099');
  });

  it('filters by index name without rendering the full dataset', () => {
    const { container } = render(<VirtualIndexTable data={makeIndices(10_000)} />);
    const input = screen.getByRole('textbox', { name: 'Filter indices' });
    fireEvent.change(input, { target: { value: 'logs-009999' } });
    expect(screen.getByText('1 indices')).toBeTruthy();
    expect(within(container).getByText('logs-009999')).toBeTruthy();
  });
});

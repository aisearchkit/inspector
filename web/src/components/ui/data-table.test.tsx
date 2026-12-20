import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { DataTable } from './data-table';

describe('DataTable', () => {
  it('renders empty state consistently', () => {
    render(<DataTable columns={['Index']} rows={[]} empty="No indices"/>);
    expect(screen.getByRole('status').textContent).toBe('No indices');
  });
  it('sorts rows from a single sortable column header and shows direction', () => {
    render(<DataTable columns={['Index','Count']} rows={[[ 'logs-10', 10 ],[ 'logs-2', 2 ],[ 'logs-1', 1 ]]} />);
    const table = screen.getByRole('table');
    const header = within(table).getByRole('button', { name: /Index/ });
    fireEvent.click(header);
    expect(within(table).getAllByRole('row')[1].textContent).toContain('logs-1');
    expect(within(table).getAllByRole('columnheader')[0].getAttribute('aria-sort')).toBe('ascending');
    fireEvent.click(header);
    expect(within(table).getAllByRole('row')[1].textContent).toContain('logs-10');
    expect(within(table).getAllByRole('columnheader')[0].getAttribute('aria-sort')).toBe('descending');
  });
  it('supports pointer and keyboard row selection', () => {
    const onRowClick=vi.fn();
    render(<DataTable columns={['Index']} rows={[[ 'logs-01' ],[ 'logs-02' ]]} onRowClick={onRowClick} selectedRowIndex={1}/>);
    const row=screen.getByRole('row',{name:'logs-01'});
    fireEvent.click(row); expect(onRowClick).toHaveBeenCalledWith(['logs-01'],0);
    fireEvent.keyDown(screen.getByRole('row',{name:'logs-02'}),{key:'Enter'});
    expect(onRowClick).toHaveBeenCalledWith(['logs-02'],1);
    expect(screen.getByRole('row',{name:'logs-02'}).getAttribute('aria-selected')).toBe('true');
  });
});

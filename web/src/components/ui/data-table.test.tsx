import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { DataTable } from './data-table';

describe('DataTable', () => {
  it('renders empty state consistently', () => {
    render(<DataTable columns={['Index']} rows={[]} empty="No indices"/>);
    expect(screen.getByRole('status').textContent).toBe('No indices');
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

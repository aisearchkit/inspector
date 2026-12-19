import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from './table';

describe('Table primitives', () => {
  it('renders semantic headers and cells inside the shared scroll container', () => {
    const { container } = render(<Table><TableHeader><TableRow><TableHead>Index</TableHead></TableRow></TableHeader><TableBody><TableRow><TableCell>logs-2026</TableCell></TableRow></TableBody></Table>);
    expect(screen.getByRole('columnheader', {name:'Index'})).toBeTruthy();
    expect(screen.getByRole('cell', {name:'logs-2026'})).toBeTruthy();
    expect(container.querySelector('.ui-table-container')).toBeTruthy();
  });
});

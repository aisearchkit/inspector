import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { DateTimeField } from './date-time-field';

describe('DateTimeField', () => {
  it('supports date-only and time-only fields from the same primitive', () => {
    render(<><DateTimeField label="Maintenance date" type="date"/><DateTimeField label="Maintenance time" type="time"/></>);
    expect((screen.getByLabelText('Maintenance date') as HTMLInputElement).type).toBe('date');
    expect((screen.getByLabelText('Maintenance time') as HTMLInputElement).type).toBe('time');
  });

  it('uses a native datetime-local input with shared label and change behavior', () => {
    const onChange = vi.fn();
    render(<DateTimeField label="Intervention time" value="2026-12-12T18:30" onChange={onChange}/>);
    const input = screen.getByLabelText('Intervention time') as HTMLInputElement;
    expect(input.type).toBe('datetime-local');
    expect(input.value).toBe('2026-12-12T18:30');
    fireEvent.change(input, {target:{value:'2026-12-12T19:00'}});
    expect(onChange).toHaveBeenCalled();
  });
});

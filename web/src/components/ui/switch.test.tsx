import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { Switch } from './switch';

describe('Switch', () => {
  it('exposes checked state and reports changes', () => {
    const onCheckedChange = vi.fn();
    render(<Switch label="Enable feature" description="Feature description" checked={false} onCheckedChange={onCheckedChange}/>);
    const control = screen.getByRole('switch', {name:'Enable feature'});
    expect(control.getAttribute('aria-checked')).toBe('false');
    expect(control.hasAttribute('data-checked')).toBe(false);
    fireEvent.click(control);
    expect(onCheckedChange).toHaveBeenCalledWith(true);
  });

  it('renders the checked visual state for controlled and uncontrolled values', () => {
    const { rerender } = render(<Switch checked={false} label="Visual state"/>);
    const control = screen.getByRole('switch', {name:'Visual state'});
    expect(control.getAttribute('aria-checked')).toBe('false');
    expect(control.hasAttribute('data-checked')).toBe(false);
    rerender(<Switch checked label="Visual state"/>);
    expect(control.getAttribute('aria-checked')).toBe('true');
    expect(control.hasAttribute('data-checked')).toBe(true);
  });

  it('submits the checked value through a named form field', () => {
    const { container } = render(<form><Switch name="enabled" value="yes" defaultChecked label="Enabled"/></form>);
    expect(new FormData(container.querySelector('form')!).get('enabled')).toBe('yes');
  });

  it('supports disabled state', () => {
    render(<Switch label="Locked" checked disabled/>);
    expect((screen.getByRole('switch', {name:'Locked'}) as HTMLButtonElement).disabled).toBe(true);
  });
});

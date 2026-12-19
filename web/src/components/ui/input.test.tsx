import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { PasswordInput } from './input';

describe('PasswordInput', () => {
  it('toggles visibility without changing the field value or name', () => {
    render(<PasswordInput aria-label="Password" name="password" defaultValue="secret-value" showLabel="Show password" hideLabel="Hide password" />);
    const field = screen.getByLabelText('Password') as HTMLInputElement;
    expect(field.type).toBe('password');
    expect(field.parentElement?.classList.contains('ui-password-input')).toBe(true);
    expect(field.parentElement?.querySelector('.ui-password-toggle')).toBeTruthy();
    expect(field.value).toBe('secret-value');
    fireEvent.click(screen.getByRole('button', {name:'Show password'}));
    expect(field.type).toBe('text');
    expect(field.name).toBe('password');
    fireEvent.click(screen.getByRole('button', {name:'Hide password'}));
    expect(field.type).toBe('password');
  });
});

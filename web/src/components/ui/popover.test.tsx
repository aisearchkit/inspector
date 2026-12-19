import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Popover, PopoverContent } from './popover';

describe('Popover', () => {
  it('closes with Escape and restores focus to its trigger', () => {
    render(<Popover.Root><Popover.Trigger>Columns</Popover.Trigger><PopoverContent aria-label="Column options">Visible columns</PopoverContent></Popover.Root>);
    const trigger=screen.getByRole('button',{name:'Columns'}); fireEvent.click(trigger);
    expect(screen.getByRole('dialog',{name:'Column options'})).toBeTruthy();
    fireEvent.keyDown(document,{key:'Escape'});
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('opens a positioned content surface from its trigger', () => {
    render(<Popover.Root><Popover.Trigger>Columns</Popover.Trigger><PopoverContent>Visible columns</PopoverContent></Popover.Root>);
    fireEvent.click(screen.getByRole('button', {name:'Columns'}));
    expect(screen.getByText('Visible columns')).toBeTruthy();
  });
});

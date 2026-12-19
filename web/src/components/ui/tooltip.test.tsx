import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Tooltip, TooltipContent, TooltipTrigger } from './tooltip';

describe('Tooltip', () => {
  afterEach(() => vi.useRealTimers());
  it('appears after the configured delay on hover and hides on leave', () => {
    vi.useFakeTimers();
    render(<Tooltip delay={200}><TooltipTrigger render={<button type="button">Refresh</button>}/><TooltipContent>Refresh cluster data</TooltipContent></Tooltip>);
    fireEvent.mouseEnter(screen.getByRole('button', {name:'Refresh'}));
    expect(screen.queryByRole('tooltip')).toBeNull();
    act(() => vi.advanceTimersByTime(200));
    expect(screen.getByRole('tooltip').textContent).toBe('Refresh cluster data');
    fireEvent.mouseLeave(screen.getByRole('button', {name:'Refresh'}));
    expect(screen.queryByRole('tooltip')).toBeNull();
  });
});

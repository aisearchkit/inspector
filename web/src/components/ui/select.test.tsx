import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { SelectField } from './select';

describe('SelectField', () => {
  it('opens an accessible listbox and reports the selected value', () => {
    const onValueChange = vi.fn();
    render(<SelectField aria-label="Engine" value="auto" onValueChange={onValueChange} options={[{value:'auto',label:'Auto detect'},{value:'elasticsearch',label:'Elasticsearch'},{value:'opensearch',label:'OpenSearch'}]} />);
    fireEvent.click(screen.getByRole('button', {name:'Engine'}));
    const listbox = screen.getByRole('listbox', {name:'Engine'});
    expect(within(listbox).getAllByRole('option')).toHaveLength(3);
    fireEvent.click(within(listbox).getByRole('option', {name:'OpenSearch'}));
    expect(onValueChange).toHaveBeenCalledWith('opensearch');
    expect(screen.queryByRole('listbox')).toBeNull();
  });

  it('supports keyboard navigation and selection', () => {
    const onValueChange = vi.fn();
    render(<SelectField aria-label="Range" value="5m" onValueChange={onValueChange} options={[{value:'5m',label:'5 minutes'},{value:'15m',label:'15 minutes'},{value:'60m',label:'60 minutes'}]} />);
    const trigger = screen.getByRole('button', {name:'Range'});
    fireEvent.keyDown(trigger, {key:'ArrowDown'});
    expect(screen.getByRole('listbox')).toBeTruthy();
    fireEvent.keyDown(trigger, {key:'ArrowDown'});
    fireEvent.keyDown(trigger, {key:'Enter'});
    expect(onValueChange).toHaveBeenCalledWith('15m');
  });


  it('submits its selected value through a named form field', () => {
    const { container } = render(<form><SelectField name="engine" defaultValue="opensearch" options={[{value:'auto',label:'Auto'},{value:'opensearch',label:'OpenSearch'}]} /></form>);
    const form = container.querySelector('form')!;
    expect(new FormData(form).get('engine')).toBe('opensearch');
  });

  it('closes on Escape and restores focus', async () => {
    render(<SelectField aria-label="Theme" defaultValue="light" options={[{value:'light',label:'Light'},{value:'dark',label:'Dark'}]} />);
    const trigger = screen.getByRole('button', {name:'Theme'});
    fireEvent.click(trigger);
    fireEvent.keyDown(document, {key:'Escape'});
    expect(screen.queryByRole('listbox')).toBeNull();
    await waitFor(() => expect(document.activeElement).toBe(trigger));
  });
});

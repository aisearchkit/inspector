import * as React from 'react';
import { createPortal } from 'react-dom';
import { Check, ChevronDown } from 'lucide-react';
import { cn } from '@/shared/lib/utils';

export interface SelectOption { value: string; label: React.ReactNode; disabled?: boolean }
export interface SelectFieldProps {
  value?: string; defaultValue?: string; onValueChange?: (value: string) => void;
  options: SelectOption[]; placeholder?: string; className?: string; popupClassName?: string;
  id?: string; name?: string; disabled?: boolean; required?: boolean;
  'aria-label'?: string; 'aria-labelledby'?: string;
}

/** Lightweight accessible listbox; avoids pulling a second component framework into the entry bundle. */
export function SelectField({ value, defaultValue, onValueChange, options, placeholder = 'Select an option', className, popupClassName, id, name, disabled, required, ...aria }: SelectFieldProps) {
  const [internalValue, setInternalValue] = React.useState(defaultValue ?? '');
  const [open, setOpen] = React.useState(false);
  const [activeIndex, setActiveIndex] = React.useState(0);
  const [position, setPosition] = React.useState<{top:number;left:number;width:number;maxHeight:number}>({top:0,left:0,width:180,maxHeight:280});
  const rootRef = React.useRef<HTMLDivElement>(null);
  const triggerRef = React.useRef<HTMLButtonElement>(null);
  const listRef = React.useRef<HTMLDivElement>(null);
  const generatedId = React.useId();
  const listId = `${id ?? generatedId}-listbox`;
  const selectedValue = value ?? internalValue;
  const selectedIndex = options.findIndex(option => option.value === selectedValue);
  const selected = options[selectedIndex];
  const enabledIndices = options.map((option,index)=>option.disabled?-1:index).filter(index=>index>=0);

  const close = React.useCallback((restoreFocus = false) => {
    setOpen(false);
    if (restoreFocus) requestAnimationFrame(() => triggerRef.current?.focus());
  }, []);
  const updatePosition = React.useCallback(() => {
    if (!triggerRef.current) return;
    const rect = triggerRef.current.getBoundingClientRect();
    const spaceBelow = Math.max(0, window.innerHeight - rect.bottom - 12);
    const spaceAbove = Math.max(0, rect.top - 12);
    const openBelow = spaceBelow >= Math.min(220, spaceAbove) || spaceBelow >= spaceAbove;
    const maxHeight = Math.max(80, Math.min(280, openBelow ? spaceBelow : spaceAbove));
    const top = openBelow ? Math.min(window.innerHeight - maxHeight - 8, rect.bottom + 6) : Math.max(8, rect.top - maxHeight - 6);
    const labelLength = (value: React.ReactNode): number => {
      if (typeof value === 'string' || typeof value === 'number') return String(value).length;
      if (Array.isArray(value)) return value.reduce((sum, item) => sum + labelLength(item), 0);
      return 0;
    };
    const longest = Math.max(0, ...options.map(option => labelLength(option.label)));
    const desiredWidth = Math.max(rect.width, Math.min(440, 48 + longest * 7.2));
    const width = Math.min(desiredWidth, window.innerWidth - 16);
    const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8));
    setPosition({top,left,width,maxHeight});
  }, [options]);
  const show = React.useCallback(() => {
    if (disabled || !triggerRef.current) return;
    updatePosition();
    setActiveIndex(selectedIndex >= 0 ? selectedIndex : enabledIndices[0] ?? 0);
    setOpen(true);
  }, [disabled, selectedIndex, enabledIndices, updatePosition]);
  const choose = React.useCallback((option: SelectOption) => {
    if (option.disabled) return;
    if (value === undefined) setInternalValue(option.value);
    onValueChange?.(option.value);
    close(true);
  }, [value,onValueChange,close]);

  React.useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => { if (!rootRef.current?.contains(event.target as Node) && !listRef.current?.contains(event.target as Node)) close(); };
    const onKeyDown = (event: KeyboardEvent) => { if (event.key === 'Escape') close(true); };
    const onViewportChange = () => updatePosition();
    document.addEventListener('pointerdown',onPointerDown);
    document.addEventListener('keydown',onKeyDown);
    window.addEventListener('resize',onViewportChange);
    window.addEventListener('scroll',onViewportChange,true);
    return () => { document.removeEventListener('pointerdown',onPointerDown); document.removeEventListener('keydown',onKeyDown); window.removeEventListener('resize',onViewportChange); window.removeEventListener('scroll',onViewportChange,true); };
  }, [open,close,updatePosition]);

  React.useEffect(() => {
    if (!open) return;
    listRef.current?.querySelector<HTMLElement>(`[data-option-index="${activeIndex}"]`)?.scrollIntoView?.({block:'nearest'});
  }, [open,activeIndex]);

  const move = (direction:number) => {
    if (!enabledIndices.length) return;
    const current = enabledIndices.indexOf(activeIndex);
    const next = current < 0 ? 0 : (current + direction + enabledIndices.length) % enabledIndices.length;
    setActiveIndex(enabledIndices[next]);
  };
  const onTriggerKeyDown = (event:React.KeyboardEvent<HTMLButtonElement>) => {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') { event.preventDefault(); if (!open) show(); else move(event.key === 'ArrowDown' ? 1 : -1); }
    else if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); if (open) choose(options[activeIndex]); else show(); }
    else if (event.key === 'Home' || event.key === 'End') { event.preventDefault(); const target = event.key === 'Home' ? enabledIndices[0] ?? 0 : enabledIndices.at(-1) ?? 0; if (!open) show(); setActiveIndex(target); }
    else if (event.key.length === 1 && /[\w\u4e00-\u9fff]/.test(event.key)) { const found=options.findIndex(option=>!option.disabled&&String(option.label).toLowerCase().startsWith(event.key.toLowerCase())); if(found>=0){setActiveIndex(found);if(!open)show();} }
  };

  return <div ref={rootRef} className="ui-select-root">
    {name && <input type="hidden" name={name} value={selectedValue} required={required} />}
    <button ref={triggerRef} id={id} type="button" disabled={disabled} aria-haspopup="listbox" aria-expanded={open} aria-controls={listId} aria-activedescendant={open ? `${listId}-option-${activeIndex}` : undefined} aria-label={aria['aria-label']} aria-labelledby={aria['aria-labelledby']} className={cn('ui-select-trigger',open&&'is-open',className)} onClick={()=>open?close():show()} onKeyDown={onTriggerKeyDown}>
      <span className={cn('ui-select-current',!selected&&'is-placeholder')}>{selected?.label ?? placeholder}</span>
      <span className="ui-select-chevron"><ChevronDown size={15}/></span>
    </button>
    {open && createPortal(<div ref={listRef} id={listId} role="listbox" aria-label={aria['aria-label']} className={cn('ui-select-popup',popupClassName)} style={{position:'fixed',top:position.top,left:position.left,width:position.width,maxHeight:position.maxHeight,zIndex:10000}}>
      {options.map((option,index)=><div key={option.value} id={`${listId}-option-${index}`} role="option" aria-selected={option.value===selectedValue} aria-disabled={option.disabled||undefined} data-option-index={index} data-highlighted={index===activeIndex||undefined} data-selected={option.value===selectedValue||undefined} className="ui-select-item" onMouseEnter={()=>!option.disabled&&setActiveIndex(index)} onMouseDown={event=>event.preventDefault()} onClick={()=>choose(option)} title={typeof option.label === 'string' ? option.label : undefined}><span className="ui-select-item-label">{option.label}</span>{option.value===selectedValue&&<Check size={14} className="ui-select-item-indicator"/>}</div>)}
    </div>,document.body)}
  </div>;
}

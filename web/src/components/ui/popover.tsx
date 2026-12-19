import * as React from 'react';
import { cn } from '@/shared/lib/utils';

type PopoverState = { open: boolean; setOpen: (open: boolean) => void; rootRef: React.MutableRefObject<HTMLDivElement | null>; triggerRef: React.MutableRefObject<HTMLElement | null> };
const PopoverContext = React.createContext<PopoverState | null>(null);
function usePopover() { const value = React.useContext(PopoverContext); if (!value) throw new Error('Popover parts must be used inside Popover.Root'); return value; }
function Root({ children, open: controlled, onOpenChange }: { children: React.ReactNode; open?: boolean; onOpenChange?: (open: boolean) => void }) {
  const [uncontrolled, setUncontrolled] = React.useState(false);
  const open = controlled ?? uncontrolled;
  const rootRef = React.useRef<HTMLDivElement | null>(null);
  const triggerRef = React.useRef<HTMLElement | null>(null);
  const setOpen = React.useCallback((next: boolean) => { if (controlled === undefined) setUncontrolled(next); onOpenChange?.(next); }, [controlled,onOpenChange]);
  React.useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => { if (!rootRef.current?.contains(event.target as Node)) setOpen(false); };
    const onKeyDown = (event: KeyboardEvent) => { if (event.key === 'Escape') { setOpen(false); triggerRef.current?.focus(); } };
    document.addEventListener('pointerdown',onPointerDown); document.addEventListener('keydown',onKeyDown);
    return () => { document.removeEventListener('pointerdown',onPointerDown); document.removeEventListener('keydown',onKeyDown); };
  }, [open,setOpen]);
  return <PopoverContext.Provider value={{open,setOpen,rootRef,triggerRef}}><div ref={rootRef} className="ui-popover-root">{children}</div></PopoverContext.Provider>;
}
function Trigger({ children, render, className, ...props }: React.ButtonHTMLAttributes<HTMLButtonElement> & { render?: React.ReactElement }) {
  const {open,setOpen,triggerRef} = usePopover();
  const triggerProps = { ...props, ref: (node: HTMLElement | null) => { triggerRef.current=node; }, 'aria-haspopup': 'dialog' as const, 'aria-expanded': open, onClick: (event: React.MouseEvent<HTMLButtonElement>) => { props.onClick?.(event); setOpen(!open); } };
  if (render) return React.cloneElement(render as React.ReactElement<any>, { ...triggerProps, children: children ?? (render.props as any).children, className: cn((render.props as any).className,className) });
  return <button type="button" className={cn('ui-popover-trigger',className)} {...triggerProps}>{children}</button>;
}
export const Popover = { Root, Trigger };
export function PopoverContent({ className, sideOffset = 8, align = 'start', children, ...props }: React.HTMLAttributes<HTMLDivElement> & { sideOffset?: number; align?: 'start'|'center'|'end' }) {
  const {open} = usePopover();
  if (!open) return null;
  return <div role="dialog" className={cn('ui-popover-content',className)} data-align={align} style={{top:`calc(100% + ${sideOffset}px)`}} {...props}>{children}</div>;
}

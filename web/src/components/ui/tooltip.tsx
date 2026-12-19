import * as React from 'react';
import { cn } from '@/shared/lib/utils';

type TooltipState = { open: boolean; setOpen: (open: boolean) => void; id: string };
const TooltipContext = React.createContext<TooltipState | null>(null);
function useTooltip() { const value=React.useContext(TooltipContext); if(!value) throw new Error('Tooltip parts must be used inside Tooltip.Root'); return value; }
export function Tooltip({ children, delay = 500 }: { children: React.ReactNode; delay?: number }) {
  const [open,setOpen]=React.useState(false); const id=React.useId(); const timer=React.useRef<ReturnType<typeof setTimeout>>();
  const update=React.useCallback((next:boolean)=>{ if(timer.current) clearTimeout(timer.current); if(next) timer.current=setTimeout(()=>setOpen(true),delay); else setOpen(false); },[delay]);
  React.useEffect(()=>()=>{if(timer.current)clearTimeout(timer.current)},[]);
  return <TooltipContext.Provider value={{open,setOpen:update as (open:boolean)=>void,id}}><span className="ui-tooltip-root">{children}</span></TooltipContext.Provider>;
}
export function TooltipTrigger({ children, render, ...props }: React.HTMLAttributes<HTMLElement> & { render?: React.ReactElement }) {
  const {setOpen,id}=useTooltip();
  const handlers={...props,'aria-describedby':id,onMouseEnter:(e:any)=>{props.onMouseEnter?.(e);setOpen(true)},onMouseLeave:(e:any)=>{props.onMouseLeave?.(e);setOpen(false)},onFocus:(e:any)=>{props.onFocus?.(e);setOpen(true)},onBlur:(e:any)=>{props.onBlur?.(e);setOpen(false)}};
  if(render) return React.cloneElement(render as React.ReactElement<any>,{...handlers,children:children??(render.props as any).children});
  return <span tabIndex={0} {...handlers}>{children}</span>;
}
export function TooltipContent({ className, children, ...props }: React.HTMLAttributes<HTMLDivElement> & { sideOffset?: number }) {
  const {open,id}=useTooltip();
  return open ? <span role="tooltip" id={id} className={cn('ui-tooltip-content',className)} {...props}>{children}</span> : null;
}

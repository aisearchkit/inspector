import * as React from 'react';
import { cn } from '@/shared/lib/utils';

export interface SwitchProps { id?: string; name?: string; form?: string; value?: string; checked?: boolean; defaultChecked?: boolean; onCheckedChange?: (checked: boolean) => void; disabled?: boolean; required?: boolean; label?: React.ReactNode; description?: React.ReactNode; className?: string; }
export function Switch({ id, name, form, value='on', checked: controlled, defaultChecked=false, onCheckedChange, disabled=false, required=false, label, description, className }: SwitchProps) {
  const generatedId=React.useId(); const controlId=id??generatedId; const labelId=`${controlId}-label`; const descriptionId=`${controlId}-description`;
  const [uncontrolled,setUncontrolled]=React.useState(defaultChecked); const checked=controlled??uncontrolled;
  const change=()=>{if(disabled)return;const next=!checked;if(controlled===undefined)setUncontrolled(next);onCheckedChange?.(next)};
  return <div className={cn('ui-switch-field',disabled&&'is-disabled')}>
    {(label||description)&&<span className="ui-switch-copy" onClick={change}>{label&&<span id={labelId} className="ui-switch-label">{label}</span>}{description&&<span id={descriptionId} className="ui-switch-description">{description}</span>}</span>}
    <button id={controlId} type="button" role="switch" className={cn('ui-switch',className)} data-checked={checked ? '' : undefined} aria-checked={checked} aria-labelledby={label?labelId:undefined} aria-describedby={description?descriptionId:undefined} aria-required={required||undefined} disabled={disabled} onClick={change}><span className="ui-switch-thumb"/></button>
    <input className="ui-switch-input" type="checkbox" name={name} form={form} value={value} checked={checked} required={required} disabled={disabled} readOnly tabIndex={-1} aria-hidden="true"/>
  </div>;
}

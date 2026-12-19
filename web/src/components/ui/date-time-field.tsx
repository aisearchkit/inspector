import * as React from 'react';
import { CalendarClock } from 'lucide-react';
import { Input } from '@/components/ui/input';
import { cn } from '@/shared/lib/utils';

export interface DateTimeFieldProps extends Omit<React.ComponentProps<typeof Input>, 'type'> { label?: string; description?: string; type?: 'date' | 'time' | 'datetime-local'; }
export function DateTimeField({ className, label, description, id, type='datetime-local', ...props }: DateTimeFieldProps) {
  const generatedId = React.useId();
  const fieldId = id ?? generatedId;
  return <div className="ui-date-time-field">
    {label && <label htmlFor={fieldId} className="ui-field-label">{label}</label>}
    <div className="ui-date-time-control"><Input id={fieldId} type={type} className={cn('ui-date-time-input', className)} {...props}/><CalendarClock size={15} aria-hidden="true" className="ui-date-time-icon"/></div>
    {description && <p className="ui-field-description">{description}</p>}
  </div>;
}

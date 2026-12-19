import * as React from 'react';
import { Eye, EyeOff } from 'lucide-react';
import { cn } from '@/shared/lib/utils';
export const Input = React.forwardRef<HTMLInputElement, React.ComponentProps<'input'>>(({ className, type, ...props }, ref) => <input ref={ref} type={type} className={cn('flex h-9 w-full rounded-md border bg-background px-3 py-1 text-sm shadow-sm transition-colors placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50', className)} {...props} />);
Input.displayName = 'Input';

export function PasswordInput({ className, showLabel = 'Show password', hideLabel = 'Hide password', ...props }: Omit<React.ComponentProps<'input'>, 'type'> & { showLabel?: string; hideLabel?: string }) {
  const [visible, setVisible] = React.useState(false);
  return <span className="ui-password-input">
    <Input {...props} type={visible ? 'text' : 'password'} className={cn('ui-password-input-field', className)} />
    <button type="button" className="ui-password-toggle" onClick={() => setVisible(current => !current)} aria-label={visible ? hideLabel : showLabel} aria-pressed={visible}>
      {visible ? <EyeOff size={16} /> : <Eye size={16} />}
    </button>
  </span>;
}

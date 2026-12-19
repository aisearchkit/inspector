import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/shared/lib/utils';
import { LoaderCircle } from 'lucide-react';

const buttonVariants = cva('ui-button inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-lg text-sm font-medium transition-all duration-150 ease-out focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-none disabled:opacity-45 disabled:shadow-none active:translate-y-px active:scale-[.985] [&_svg]:pointer-events-none [&_svg]:size-4 [&_svg]:shrink-0', {
  variants: {
    variant: {
      default: 'bg-gradient-to-b from-blue-500 to-blue-600 text-white shadow-[0_2px_5px_rgba(37,99,235,.22)] hover:from-blue-500 hover:to-blue-700 hover:shadow-[0_4px_12px_rgba(37,99,235,.24)]',
      destructive: 'bg-gradient-to-b from-rose-500 to-rose-600 text-white shadow-[0_2px_5px_rgba(225,29,72,.18)] hover:from-rose-500 hover:to-rose-700 hover:shadow-[0_4px_12px_rgba(225,29,72,.2)]',
      outline: 'border border-border/90 bg-card/90 text-foreground shadow-sm hover:border-primary/30 hover:bg-primary/[.045] hover:text-primary',
      secondary: 'border border-transparent bg-slate-100 text-slate-700 shadow-sm hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-100 dark:hover:bg-slate-700',
      ghost: 'text-muted-foreground hover:bg-accent hover:text-foreground',
      link: 'text-primary underline-offset-4 hover:underline',
      success: 'border border-emerald-600/10 bg-emerald-600 text-white shadow-sm hover:bg-emerald-700',
      warning: 'border border-amber-500/20 bg-amber-500 text-white shadow-sm hover:bg-amber-600',
      soft: 'border border-primary/10 bg-primary/10 text-primary hover:border-primary/20 hover:bg-primary/15',
      glass: 'border border-white/60 bg-white/65 text-slate-700 shadow-sm backdrop-blur-xl hover:bg-white/85 dark:border-white/10 dark:bg-slate-900/55 dark:text-slate-100 dark:hover:bg-slate-800/75',
    },
    size: { default: 'h-9 px-4 py-2', sm: 'h-8 rounded-lg px-3 text-xs', lg: 'h-11 rounded-xl px-6', icon: 'size-9 rounded-lg' },
  },
  defaultVariants: { variant: 'default', size: 'default' },
});

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement>, VariantProps<typeof buttonVariants> { loading?: boolean; }
export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(({ className, variant, size, loading = false, disabled, children, ...props }, ref) => <button ref={ref} className={cn(buttonVariants({ variant, size }), className)} disabled={disabled || loading} aria-busy={loading || undefined} {...props}>{loading && <LoaderCircle className="animate-spin"/>}{children}</button>);
Button.displayName = 'Button';
export { buttonVariants };

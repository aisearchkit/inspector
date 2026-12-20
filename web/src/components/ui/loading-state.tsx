import { Skeleton } from '@/components/ui/skeleton';

/** Stable, layout-preserving loading placeholder for feature-level data requests. */
export function LoadingState({ label, rows = 3, className = '' }: { label: string; rows?: number; className?: string }) {
  return <section className={`space-y-3 rounded-lg border bg-card p-4 ${className}`} role="status" aria-live="polite" aria-label={label}>
    <div className="flex items-center justify-between gap-3"><Skeleton className="h-4 w-36"/><Skeleton className="h-7 w-20"/></div>
    {Array.from({ length: rows }, (_, index) => <div key={index} className="flex items-center gap-3"><Skeleton className="h-8 w-8 rounded-md"/><div className="min-w-0 flex-1 space-y-2"><Skeleton className="h-3 w-1/3"/><Skeleton className="h-2.5 w-2/3"/></div><Skeleton className="h-6 w-16"/></div>)}
    <span className="sr-only">{label}</span>
  </section>;
}

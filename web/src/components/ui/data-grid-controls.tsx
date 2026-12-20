import { useTranslation } from 'react-i18next';
import { RefreshCw } from 'lucide-react';
import '@/shared/i18n/features';
import type { FilterDefinition } from './data-grid-state';
import { SelectField } from './select';
import { Input } from './input';


export function DataGridFilters({ definitions, values, onChange }: { definitions: FilterDefinition[]; values: Record<string,string>; onChange: (id:string,operator:string,value:string)=>void }) {
  const { t } = useTranslation('features');
  if (!definitions.length) return null;
  return <div className="flex flex-wrap items-center gap-2">{definitions.map(field => {
    const activeOperator = field.operators.find(operator => values[`${field.id}.${operator}`] !== undefined) ?? field.operators[0];
    const activeValue = values[`${field.id}.${activeOperator}`] ?? '';
    return <label key={field.id} className="grid gap-1 text-xs text-muted-foreground"><span>{field.label}</span><div className="flex gap-1">{field.operators.length > 1 && <SelectField className="min-w-24" value={activeOperator} onValueChange={operator=>onChange(field.id,operator,activeValue)} options={field.operators.map(operator=>({value:operator,label:operator.toUpperCase()}))}/ >}{field.type === 'select' ? <SelectField className="min-w-36" value={activeValue} onValueChange={value=>onChange(field.id,activeOperator,value)} options={[{value:'',label:t('All')},...(field.options ?? [])]}/> : <Input className="h-9 min-w-36" type={field.type === 'number' ? 'number' : field.type === 'date' ? 'date' : 'text'} value={activeValue} onChange={event=>onChange(field.id,activeOperator,event.target.value)} />}</div></label>;
  })}</div>;
}

export function DataGridRequestStatus({ loading, refreshing, error, partial, empty, onRetry, onRefresh }: { loading:boolean; refreshing?:boolean; error?:string|null; partial?:boolean; empty?:boolean; onRetry?:()=>void; onRefresh?:()=>void }) {
  const { t } = useTranslation('features');
  if (error) return <div role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm"><span title={error || undefined}>{t('Request failed')}{partial&&<span className="ml-2 text-muted-foreground">{t('Showing cached results')}</span>}</span>{onRetry&&<button type="button" className="underline" onClick={onRetry}>{t('Retry')}</button>}</div>;
  if (loading) return <div role="status" className="p-6 text-center text-sm text-muted-foreground">{t('Loading…')}</div>;
  return <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">{partial?<span role="status" aria-label={t('Showing cached results while updating')} title={t('Showing cached results while updating')} className="inline-flex items-center text-muted-foreground"><RefreshCw size={13} className={refreshing?'animate-spin':''}/></span>:empty?t('No results'):refreshing?t('Updating…'):t('Up to date')}{onRefresh&&<button type="button" onClick={onRefresh} disabled={refreshing} aria-label={t('Refresh')} title={t('Refresh')} className="ui-refresh-icon"><RefreshCw size={14} className={refreshing?'animate-spin':''}/></button>}</div>;
}

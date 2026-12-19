import { useEffect, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Activity, Cpu, Gauge, HardDrive, MemoryStick, RefreshCw, Workflow } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api, type RuntimeProfileSnapshot } from '@/services/api';
import { formatBytes, formatNumber } from '@/shared/lib/format';
import { Button } from '@/components/ui/button';

type Point = { at: number; goroutines: number; heap: number; rss: number; cpu: number; cpuSeconds: number; totalAlloc: number; allocRate: number };
function Sparkline({ values, color = 'currentColor' }: { values: number[]; color?: string }) {
  if (values.length < 2) return <div className="h-12 rounded-md bg-muted/40"/>;
  const min = Math.min(...values); const max = Math.max(...values); const span = Math.max(1, max - min);
  const points = values.map((value, index) => `${(index / (values.length - 1)) * 300},${44 - ((value - min) / span) * 38}`).join(' ');
  return <svg viewBox="0 0 300 48" preserveAspectRatio="none" className="h-12 w-full overflow-visible" aria-hidden="true"><polyline points={points} fill="none" stroke={color} strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke"/></svg>;
}
function Metric({ label, value, detail, icon: Icon, children }: { label: string; value: string; detail: string; icon: typeof Cpu; children?: React.ReactNode }) {
  return <article className="rounded-xl border bg-card p-4 shadow-sm"><div className="flex items-center justify-between gap-2"><span className="text-sm text-muted-foreground">{label}</span><span className="rounded-lg bg-primary/10 p-2 text-primary"><Icon size={16}/></span></div><strong className="mt-2 block text-2xl font-semibold tabular-nums">{value}</strong><p className="mt-1 min-h-5 text-xs text-muted-foreground">{detail}</p>{children}</article>;
}
function chart(values: Point[], field: keyof Point) { return values.map(item => Number(item[field])).filter(Number.isFinite); }
export function RuntimeProfilePanel() {
  const { t } = useTranslation('common');
  const query = useQuery({ queryKey: ['runtime-profile'], queryFn: api.runtimeProfile, refetchInterval: 2000, refetchIntervalInBackground: false, staleTime: 0, retry: 1 });
  const [history, setHistory] = useState<Point[]>([]);
  useEffect(() => {
    const snapshot = query.data?.snapshot;
    if (!query.data?.enabled || !snapshot) return;
    setHistory(current => {
      if (current.length && current[current.length - 1].at === Date.parse(snapshot.timestamp)) return current;
      const previous = current[current.length - 1];
      const elapsed = previous ? (Date.parse(snapshot.timestamp) - previous.at) / 1000 : 0;
      const cpuSeconds = snapshot.process_cpu_seconds;
      const cpu = previous && elapsed > 0 ? Math.max(0, (cpuSeconds - previous.cpuSeconds) / elapsed / Math.max(1, snapshot.gomaxprocs) * 100) : 0;
      const allocRate = previous && elapsed > 0 ? Math.max(0, (snapshot.total_alloc_bytes - previous.totalAlloc) / elapsed) : 0;
      return [...current, { at: Date.parse(snapshot.timestamp), goroutines: snapshot.goroutines, heap: snapshot.heap_alloc_bytes, rss: snapshot.process_rss_bytes, cpu, cpuSeconds, totalAlloc: snapshot.total_alloc_bytes, allocRate }].slice(-60);
    });
  }, [query.data]);
  const snapshot = query.data?.snapshot;
  const latest = history[history.length - 1];
  const cpuPercent = useMemo(() => history.length < 2 ? undefined : Math.min(100, Math.max(0, history[history.length - 1].cpu)), [history]);
  if (query.data && !query.data.enabled) return <div className="rounded-xl border border-amber-500/30 bg-amber-500/5 p-5"><strong>{t('Runtime profiling is disabled')}</strong><p className="mt-1 text-sm text-muted-foreground">{t('Enable it with INSPECTOR_PROFILE_ENABLED=true or remove the production override, then restart Inspect.')}</p></div>;
  if (query.isError && !snapshot) return <div role="alert" className="rounded-xl border border-destructive/30 p-5"><strong>{t('Could not load runtime profile')}</strong><p className="mt-1 text-sm text-muted-foreground">{t('Check that the Inspect server is running and retry.')}</p><Button className="mt-3" variant="ghost" size="icon" aria-label={t('Retry')} title={t('Retry')} onClick={() => query.refetch()}><RefreshCw size={16}/></Button></div>;
  if (!snapshot) return <div className="rounded-xl border p-8 text-center text-sm text-muted-foreground">{t('Waiting for the first runtime sample…')}</div>;
  const goroutines = chart(history, 'goroutines'); const heap = chart(history, 'heap'); const rss = chart(history, 'rss');
  return <div className="space-y-4">
    <header className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4"><div><div className="flex items-center gap-2"><span className="h-2 w-2 animate-pulse rounded-full bg-emerald-500"/><strong>{t('Live process monitor')}</strong><span className="rounded-full bg-emerald-500/10 px-2 py-0.5 text-xs font-medium text-emerald-600">{t('Live')}</span></div><p className="mt-1 text-xs text-muted-foreground">{t('Inspect process · sample interval 2 seconds · last 60 samples')} · {snapshot.go_version}</p></div><Button variant="ghost" size="icon" aria-label={t('Refresh')} title={t('Refresh')} onClick={() => query.refetch()} disabled={query.isFetching}><RefreshCw size={16}/></Button></header>
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <Metric label={t('Process memory (RSS)')} value={snapshot.process_rss_bytes ? formatBytes(snapshot.process_rss_bytes) : '—'} detail={t('Resident memory reported by the operating system')} icon={MemoryStick}><Sparkline values={rss}/></Metric>
      <Metric label={t('Go heap in use')} value={formatBytes(snapshot.heap_alloc_bytes)} detail={`${t('Heap reserved')}: ${formatBytes(snapshot.heap_sys_bytes)}`} icon={HardDrive}><Sparkline values={heap}/></Metric>
      <Metric label={t('Goroutines')} value={formatNumber(snapshot.goroutines)} detail={`${t('GOMAXPROCS')}: ${snapshot.gomaxprocs}`} icon={Workflow}><Sparkline values={goroutines}/></Metric>
      <Metric label={t('Allocation rate')} value={latest && latest.allocRate > 0 ? `${formatBytes(latest.allocRate)}/s` : '—'} detail={t('Go heap allocation rate between samples')} icon={Activity}/>
      <Metric label={t('Process CPU')} value={cpuPercent === undefined ? '—' : `${cpuPercent.toFixed(1)}%`} detail={t('Normalized by GOMAXPROCS; calculated between samples')} icon={Cpu}><Sparkline values={chart(history, 'cpu')} color="#0ea5e9"/></Metric>
    </div>
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
      <section className="rounded-xl border bg-card p-4"><div className="flex items-center gap-2"><Activity size={16}/><strong>{t('Memory and garbage collection')}</strong></div><dl className="mt-4 grid grid-cols-2 gap-4 text-sm"><div><dt className="text-muted-foreground">{t('Heap in use')}</dt><dd className="mt-1 font-semibold tabular-nums">{formatBytes(snapshot.heap_inuse_bytes)}</dd></div><div><dt className="text-muted-foreground">{t('Stack in use')}</dt><dd className="mt-1 font-semibold tabular-nums">{formatBytes(snapshot.stack_inuse_bytes)}</dd></div><div><dt className="text-muted-foreground">{t('Total runtime memory')}</dt><dd className="mt-1 font-semibold tabular-nums">{formatBytes(snapshot.sys_bytes)}</dd></div><div><dt className="text-muted-foreground">{t('Total allocated')}</dt><dd className="mt-1 font-semibold tabular-nums">{formatBytes(snapshot.total_alloc_bytes)}</dd></div><div><dt className="text-muted-foreground">{t('GC cycles')}</dt><dd className="mt-1 font-semibold tabular-nums">{formatNumber(snapshot.num_gc)}</dd></div><div><dt className="text-muted-foreground">{t('GC CPU fraction')}</dt><dd className="mt-1 font-semibold tabular-nums">{(snapshot.gc_cpu_fraction * 100).toFixed(2)}%</dd></div></dl></section>
      <section className="rounded-xl border bg-card p-4"><div className="flex items-center gap-2"><Gauge size={16}/><strong>{t('Runtime counters')}</strong></div><dl className="mt-4 grid grid-cols-2 gap-4 text-sm"><div><dt className="text-muted-foreground">{t('Mallocs')}</dt><dd className="mt-1 font-semibold tabular-nums">{formatNumber(snapshot.mallocs)}</dd></div><div><dt className="text-muted-foreground">{t('Frees')}</dt><dd className="mt-1 font-semibold tabular-nums">{formatNumber(snapshot.frees)}</dd></div><div><dt className="text-muted-foreground">{t('Cgo calls')}</dt><dd className="mt-1 font-semibold tabular-nums">{formatNumber(snapshot.cgo_calls)}</dd></div><div><dt className="text-muted-foreground">{t('Process CPU time')}</dt><dd className="mt-1 font-semibold tabular-nums">{snapshot.process_cpu_seconds.toFixed(2)} s</dd></div></dl><p className="mt-4 text-xs text-muted-foreground">{t('Last sample')}: {new Date(snapshot.timestamp).toLocaleTimeString()}</p></section>
    </div>
    {query.isError && <p role="status" className="text-xs text-amber-600">{t('The latest sample failed; showing the last successful snapshot.')}</p>}
  </div>;
}

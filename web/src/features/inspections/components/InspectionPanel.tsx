import { useTranslation } from 'react-i18next';
import { useEffect, useState } from 'react';
import { formatDateTime } from '@/shared/lib/format';
import '@/shared/i18n/features';
import { diagnosticMessage } from '@/shared/i18n/diagnostics';
import { useQueryClient } from '@tanstack/react-query';
import { toast } from '@/components/ui/toast';
import { Play, RefreshCw } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { DataGrid } from '@/components/ui/data-grid';
import { DEFAULT_DATA_GRID_STATE, type DataGridState } from '@/components/ui/data-grid-state';
import { DataGridRequestStatus } from '@/components/ui/data-grid-controls';
import { SelectField } from '@/components/ui/select';
import { useInspectionHistory } from '../hooks/useInspectionHistory';
import type { InspectionPanelProps } from '../types';
import { LoadingState } from '@/components/ui/loading-state';

const severityClass: Record<string, string> = { critical: 'border-red-500/40 bg-red-500/5', warning: 'border-amber-500/40 bg-amber-500/5', info: 'border-blue-500/40 bg-blue-500/5' };
export function InspectionPanel({ clusterId, onRun, running = false }: InspectionPanelProps) {
  const { t } = useTranslation('features');
  const queryClient = useQueryClient();
  const [gridState, setGridState] = useState<DataGridState>(()=>({...DEFAULT_DATA_GRID_STATE,pageSize:10}));
  const queryFingerprint = JSON.stringify({pageSize:gridState.pageSize,sorting:gridState.sorting,globalFilter:gridState.globalFilter,filters:gridState.filters});
  const [snapshotState,setSnapshotState] = useState<{fingerprint:string;snapshot:number}|null>(null);
  const snapshot = snapshotState?.fingerprint===queryFingerprint ? snapshotState.snapshot : undefined;
  const serverParams = {pageIndex:gridState.pageIndex,pageSize:gridState.pageSize,snapshot,sorting:gridState.sorting?{...gridState.sorting,id:gridState.sorting.id==='started'?'created_at':gridState.sorting.id}:null,globalFilter:gridState.globalFilter,filters:{...(gridState.filters.started?{'created_at.contains':gridState.filters.started}:{}),...(gridState.filters.status?{'status.eq':gridState.filters.status}:{})}};
  const historyQuery = useInspectionHistory(clusterId, serverParams);
  const rows = historyQuery.data?.items ?? [];
  const totalRows = historyQuery.data?.total ?? 0;
  useEffect(()=>{if(snapshot===undefined&&historyQuery.data?.snapshot!==undefined)setSnapshotState({fingerprint:queryFingerprint,snapshot:historyQuery.data.snapshot});},[historyQuery.data?.snapshot,queryFingerprint,snapshot]);
  const [severity, setSeverity] = useState('all');
  const [localRunning, setLocalRunning] = useState(false);
  const isRunning = running || localRunning;

  const [expanded, setExpanded] = useState<number | null>(null);
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['cluster', clusterId, 'inspection-history'] });
  useEffect(() => { if (historyQuery.error) toast.error(historyQuery.error.message); }, [historyQuery.error]);
  const run = async () => { if (isRunning) return; setLocalRunning(true); try { await onRun(); await refresh(); } catch (error) { toast.error(error instanceof Error ? error.message : t("Inspection failed")); } finally { setLocalRunning(false); } };
  const parsePayload = (record: { findings?: unknown }): { findings: any[]; checks: any[]; duration_ms?: number } => {
    try {
      const raw = typeof record.findings === 'string' ? JSON.parse(record.findings || '[]') : record.findings;
      if (Array.isArray(raw)) return { findings: raw, checks: [] as any[] };
      if (raw && typeof raw === 'object') return { findings: Array.isArray((raw as any).findings) ? (raw as any).findings : [], checks: Array.isArray((raw as any).checks) ? (raw as any).checks : [], duration_ms: typeof (raw as any).duration_ms === 'number' ? (raw as any).duration_ms : undefined };
      return { findings: [], checks: [] as any[] };
    } catch { return { findings: [], checks: [] as any[] }; }
  };
  const parseFindings = (record: { findings?: unknown }) => parsePayload(record).findings;
  const checkStatusClass: Record<string, string> = { passed: 'border-emerald-500/25 bg-emerald-500/5 text-emerald-700 dark:text-emerald-300', warning: 'border-amber-500/30 bg-amber-500/5 text-amber-700 dark:text-amber-300', info: 'border-blue-500/25 bg-blue-500/5 text-blue-700 dark:text-blue-300', critical: 'border-red-500/30 bg-red-500/5 text-red-700 dark:text-red-300', skipped: 'border-muted bg-muted/40 text-muted-foreground' };
  return <section className="rounded-xl border bg-card p-4 shadow-sm">
    <header className="mb-4 flex flex-wrap items-center justify-between gap-3"><h2 className="font-semibold">{t("Inspection runs")}</h2><div className="flex flex-wrap gap-2"><label className="sr-only" htmlFor="inspection-severity">{t("Filter severity")}</label><SelectField id="inspection-severity" className="min-w-36" value={severity} onValueChange={setSeverity} options={[{value:"all",label:t("All severities")},{value:"critical",label:t("Critical")},{value:"warning",label:t("Warning")},{value:"info",label:t("Info")}]} /><Button type="button" size="sm" onClick={run} disabled={isRunning} loading={isRunning}><Play size={14}/>{t("Run full inspection")}</Button></div></header>
    <div className="mb-4 rounded-lg border border-blue-500/30 bg-blue-500/5 p-3 text-sm"><strong>{t("Baseline inspection")}</strong><p className="mt-1 text-muted-foreground">{t("Runs seven baseline rules using live cluster health, cluster statistics, node JVM statistics and index inventory. It does not replace deep shard-allocation or disk-watermark diagnostics. Expand a run to review every check, including normal results.")}</p></div>
    <DataGridRequestStatus loading={historyQuery.isLoading} refreshing={historyQuery.isFetching} error={historyQuery.error?.message} partial={Boolean(historyQuery.data)} empty={!historyQuery.isLoading&&!historyQuery.isError&&rows.length===0} onRetry={()=>historyQuery.refetch()}/>{historyQuery.isLoading ? <LoadingState label={t("Loading inspection history…")} rows={4}/> : <DataGrid rows={rows} getRowId={record=>record.id} pageSize={10} pageSizeOptions={[10,20,50,100,200]} state={gridState} onStateChange={setGridState} manualPagination manualSorting manualFiltering totalRows={totalRows} serverSearch selection empty={t("No inspections yet. Run a full inspection to establish a baseline.")} labels={{columns:t("Visible columns"),search:t("Search"),selected:t("Selected"),rowsPerPage:t("Rows per page"),previous:t("Previous"),next:t("Next"),page:t("Page"),of:t("of"),selectAll:t("Select all"),actions:t("Actions")}} toolbarActions={<Button variant="ghost" size="icon" aria-label={t("Refresh")} title={t("Refresh")} onClick={refresh}><RefreshCw size={16}/></Button>} searchable={(record,query)=>`${record.status} ${record.created_at} ${record.finding_count}`.toLowerCase().includes(query)} bulkActions={[{label:t("Export selected"),onSelect:selected=>{const blob=new Blob([JSON.stringify(selected.map(record=>({...record,findings:parseFindings(record)})),null,2)],{type:'application/json;charset=utf-8'});const url=URL.createObjectURL(blob);const anchor=document.createElement('a');anchor.href=url;anchor.download='inspection-history-selected.json';anchor.click();URL.revokeObjectURL(url);toast.success(t("Selected inspection records exported"));}}]} rowActions={record=>[{label:expanded===record.id?t("Hide"):t("Expand"),onSelect:()=>setExpanded(expanded===record.id?null:record.id)}]} expandedRowId={expanded} onExpandedRowChange={id=>setExpanded(typeof id==='number'?id:null)} renderExpanded={record=><div className="space-y-3">
      {parsePayload(record).checks.length>0&&<section className="rounded-lg border p-3"><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><strong className="text-sm">{t('Inspection coverage')}</strong><span className="text-xs text-muted-foreground">{t('Executed checks')}: {parsePayload(record).checks.length} · {t('Duration')}: {typeof parsePayload(record).duration_ms === 'number' ? `${parsePayload(record).duration_ms} ms` : '—'}</span></div><div className="inspection-coverage-list">{parsePayload(record).checks.map((check:any)=><article key={check.code} className={`rounded-md border px-3 py-2 text-sm ${checkStatusClass[check.status]||''}`}><div className="flex items-center justify-between gap-2"><strong>{t(check.title)}</strong><span className="text-xs font-semibold">{t(check.status)}</span></div><p className="mt-1 text-xs opacity-80">{t(check.description)}</p><div className="mt-1 flex flex-wrap gap-x-3 text-xs opacity-80"><span>{t('Checked')}: {check.checked}</span><span>{t('Findings')}: {check.findings}</span><code>{check.source}</code></div></article>)}</div></section>}
      {(record.finding_count===0||parseFindings(record).some(finding=>finding.code==='NO_FINDINGS'))&&<div role="status" className="rounded-lg border border-emerald-500/25 bg-emerald-500/5 p-3 text-sm"><strong>{t('No threshold findings')}</strong><p className="mt-1 text-muted-foreground">{t('The enabled baseline checks found no issues above their configured thresholds.')}</p></div>}
      {parseFindings(record).filter(finding=>finding.code!=='NO_FINDINGS'&&(severity==='all'||finding.severity===severity)).map((finding:any,index:number)=><article key={`${finding.code}-${index}`} className={`rounded-lg border p-3 ${severityClass[finding.severity]||''}`}><div className="flex flex-wrap items-center gap-2"><span className="text-xs font-semibold uppercase">{t(finding.severity)}</span><strong>{diagnosticMessage(finding.message_code||finding.code,'title',finding.message_params,finding.title,'inspection')}</strong><code className="text-xs text-muted-foreground">{finding.code}</code></div><p className="mt-2 text-sm">{diagnosticMessage(finding.message_code||finding.code,'summary',finding.message_params,finding.detail,'inspection')}</p><p className="mt-1 text-sm"><strong>{t("建议：")}</strong>{diagnosticMessage(finding.message_code||finding.code,'recommendation',finding.message_params,finding.recommendation,'inspection')}</p>{finding.evidence!==undefined&&<pre className="finding-evidence mt-2 overflow-auto rounded bg-muted p-2 text-xs">{JSON.stringify(finding.evidence,null,2)}</pre>}</article>)}
      {!parseFindings(record).filter(finding=>finding.code!=='NO_FINDINGS'&&(severity==='all'||finding.severity===severity)).length&&record.finding_count!==0&&!parseFindings(record).some(finding=>finding.code==='NO_FINDINGS')&&<p className="text-sm text-muted-foreground">{t("No findings in this filter")}</p>}
    </div>} columns={[{id:'started',header:t("Started"),sortValue:record=>Date.parse(record.created_at),filterType:'text',filterValue:record=>record.created_at,cell:record=>formatDateTime(new Date(record.created_at))},{id:'findings',header:t("Findings"),sortValue:record=>record.finding_count,cell:record=>record.finding_count>0?<button type="button" aria-label={t("Open findings for inspection")} onClick={()=>setExpanded(expanded===record.id?null:record.id)} className="rounded-full bg-amber-500/10 px-2 py-1 text-xs font-semibold tabular-nums text-amber-600 hover:bg-amber-500/20 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">{record.finding_count}</button>:<span className="rounded-full bg-emerald-500/10 px-2 py-1 text-xs tabular-nums text-emerald-600">0</span>},{id:'status',header:t("Status"),sortValue:record=>record.status,filterValue:record=>record.status,filterOptions:[{value:'completed',label:t('completed')}],cell:record=>t(record.status)}]}/>}
  </section>;
}

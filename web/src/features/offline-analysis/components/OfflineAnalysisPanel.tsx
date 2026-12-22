import { useTranslation } from 'react-i18next';
import React, { useMemo, useState } from 'react';
import '@/shared/i18n/features';
import i18n from '@/shared/i18n';
import { toast } from '@/components/ui/toast';
import { Button } from '@/components/ui/button';
import { DataGrid } from '@/components/ui/data-grid';
import { CloudDownload, FileSearch, Trash2, UploadCloud } from 'lucide-react';
import { useQuery } from '@tanstack/react-query';
import { DataGridRequestStatus } from '@/components/ui/data-grid-controls';
import { api } from '@/services/api';
import type { Cluster } from '@/services/api';
import { formatBytes, formatNumber } from '@/shared/lib/format';
import { analyzeGCLog, type GCAnalysis } from '../lib/gc-parser';
import './offline-analysis.less';
import { useGCAnalysisStore } from '@/shared/store/gc-analysis';
import { useSlowLogAnalysisStore } from '@/shared/store/slow-log-analysis';
import { SlowLogAnalysisSection } from './SlowLogAnalysisSection';
const t = (key: string, options?: Record<string, unknown>) => i18n.t(key, { ns: 'features', ...(options ?? {}) });

const MAX_GC_LOG_BYTES = 50 * 1024 * 1024;
const MAX_DECOMPRESSED_GC_LOG_BYTES = 64 * 1024 * 1024;

async function readGCLogFile(file: File): Promise<string> {
  if (!file.name.toLowerCase().endsWith('.gz')) return file.text();
  if (typeof DecompressionStream === 'undefined') throw new Error(t('This browser does not support gzip decompression; decompress the file before importing.'));
  const reader = file.stream().pipeThrough(new DecompressionStream('gzip')).getReader();
  const chunks: Uint8Array[] = [];
  let size = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > MAX_DECOMPRESSED_GC_LOG_BYTES) { await reader.cancel(); throw new Error(t('Decompressed log exceeds the 64 MiB safety limit.')); }
      chunks.push(value);
    }
  } finally { reader.releaseLock(); }
  const merged = new Uint8Array(size);
  let offset = 0;
  for (const chunk of chunks) { merged.set(chunk, offset); offset += chunk.byteLength; }
  return new TextDecoder().decode(merged);
}

export function OfflineAnalysisPanel({ cluster }: { cluster: Cluster }) {
  const { t } = useTranslation('features');
  const storedGCCluster = useGCAnalysisStore(state => state.clusterId);
  const storedGCAnalyses = useGCAnalysisStore(state => state.analyses);
  const setGCAnalyses = useGCAnalysisStore(state => state.setAnalyses);
  const gcAnalyses = storedGCCluster === cluster.id ? storedGCAnalyses : [];
  const storedSlowLogCluster = useSlowLogAnalysisStore(state => state.clusterId);
  const storedSlowLogAnalyses = useSlowLogAnalysisStore(state => state.analyses);
  const setSlowLogAnalyses = useSlowLogAnalysisStore(state => state.setAnalyses);
  const slowLogAnalyses = storedSlowLogCluster === cluster.id ? storedSlowLogAnalyses : [];
  const [exporting, setExporting] = useState(false);
  const [activeOfflineTab, setActiveOfflineTab] = useState<'evidence' | 'gc' | 'slow'>('evidence');
  const overviewQuery = useQuery({ queryKey: ['cluster', cluster.id, 'overview'], queryFn: ({signal}) => api.overview(cluster.id, signal) });
  const indicesQuery = useQuery({ queryKey: ['cluster', cluster.id, 'indices'], queryFn: ({signal}) => api.indices(cluster.id, signal) });
  const explorerQuery = useQuery({ queryKey: ['cluster', cluster.id, 'explorer'], queryFn: ({signal}) => api.explorer(cluster.id, signal) });
  const nodesQuery = useQuery({ queryKey: ['cluster', cluster.id, 'nodes'], queryFn: ({signal}) => api.nodes(cluster.id, signal) });
  const performanceQuery = useQuery({ queryKey: ['cluster', cluster.id, 'performance', '6h'], queryFn: ({signal}) => api.performance(cluster.id, '6h', signal) });
  const diagnosticHistoryQuery = useQuery({ queryKey: ['cluster', cluster.id, 'diagnostics-history'], queryFn: ({signal}) => api.diagnosticHistory(cluster.id, {pageSize:50}, signal) });
  const interventionsQuery = useQuery({ queryKey: ['cluster', cluster.id, 'diagnostics', 'interventions'], queryFn: ({signal}) => api.diagnosticInterventions(cluster.id, {pageSize:50}, signal) });
  const reviewsQuery = useQuery({ queryKey: ['cluster', cluster.id, 'diagnostics', 'root-cause-reviews'], queryFn: ({signal}) => api.diagnosticRootCauseReviews(cluster.id, {pageSize:50}, signal) });
  const historyQuery = useQuery({ queryKey: ['cluster', cluster.id, 'inspections'], queryFn: ({signal}) => api.history(cluster.id, signal, {pageSize:100}) });
  const readyCount = [overviewQuery, indicesQuery, explorerQuery, nodesQuery, performanceQuery, diagnosticHistoryQuery, interventionsQuery, reviewsQuery, historyQuery].filter(query => query.isSuccess).length;
  const failedSources = [overviewQuery, indicesQuery, explorerQuery, nodesQuery, performanceQuery, diagnosticHistoryQuery, interventionsQuery, reviewsQuery, historyQuery].filter(query => query.isError).length;
  const totalGCEvents = gcAnalyses.reduce((sum, item) => sum + item.parsed_events, 0);
  const gcSummary = useMemo(() => gcAnalyses.reduce((summary, item) => ({
    full: summary.full + item.summary.full_count,
    pauses: summary.pauses + item.summary.total_pause_ms,
    max: Math.max(summary.max, item.summary.max_pause_ms),
  }), { full: 0, pauses: 0, max: 0 }), [gcAnalyses]);

  const importLog = async (file: File) => {
    if (file.size > MAX_GC_LOG_BYTES) {
      toast.error(t('{{file}} exceeds the 50 MiB per-file limit', { file: file.name }));
      return;
    }
    try {
      const content = await readGCLogFile(file);
      const result = analyzeGCLog(content, file.name);
      setGCAnalyses(cluster.id, current => {
        const duplicateCount = current.filter(item => item.file_name === file.name || item.file_name.startsWith(`${file.name} (`)).length;
        const displayName = duplicateCount ? `${file.name} (${duplicateCount + 1})` : file.name;
        return [...current, { ...result, file_name: displayName }];
      });
      toast.success(t('{{file}}: parsed {{count}} GC events', { file: file.name, count: formatNumber(result.parsed_events) }));
    } catch (error) {
      toast.error(t('Could not parse {{file}}: {{error}}', { file: file.name, error: error instanceof Error ? error.message : t('unknown error') }));
    }
    return;
  };

  const exportBundle = async () => {
    setExporting(true);
    try {
      const bundle = {
        format: 'inspect-ai-analysis',
        schema_version: '1.2.0',
        exported_at: new Date().toISOString(),
        cluster: { name: cluster.name, version: cluster.version, distribution: cluster.distribution },
        collection: {
          sources: {
            overview: overviewQuery.data ?? null,
            indices: indicesQuery.data ?? null,
            cluster_topology: explorerQuery.data ?? null,
            nodes: nodesQuery.data ?? null,
            performance: performanceQuery.data ?? null,
            latest_diagnostics: diagnosticHistoryQuery.data?.items?.[0]?.report ?? null,
            diagnostic_history: diagnosticHistoryQuery.data?.items ?? [],
            diagnostic_interventions: interventionsQuery.data ?? null,
            root_cause_reviews: reviewsQuery.data?.items ?? [],
            inspection_history: historyQuery.data?.items ?? [],
          },
          source_errors: {
            overview: overviewQuery.error instanceof Error ? overviewQuery.error.message : null,
            indices: indicesQuery.error instanceof Error ? indicesQuery.error.message : null,
            cluster_topology: explorerQuery.error instanceof Error ? explorerQuery.error.message : null,
            nodes: nodesQuery.error instanceof Error ? nodesQuery.error.message : null,
            performance: performanceQuery.error instanceof Error ? performanceQuery.error.message : null,
            latest_diagnostics: diagnosticHistoryQuery.error instanceof Error ? diagnosticHistoryQuery.error.message : null,
            diagnostic_interventions: interventionsQuery.error instanceof Error ? interventionsQuery.error.message : null,
            root_cause_reviews: reviewsQuery.error instanceof Error ? reviewsQuery.error.message : null,
            inspection_history: historyQuery.error instanceof Error ? historyQuery.error.message : null,
          },
          source_status: {
            overview: overviewQuery.isSuccess ? 'available' : overviewQuery.isError ? 'failed' : 'unavailable',
            indices: indicesQuery.isSuccess ? 'available' : indicesQuery.isError ? 'failed' : 'unavailable',
            cluster_topology: explorerQuery.isSuccess ? 'available' : explorerQuery.isError ? 'failed' : 'unavailable',
            nodes: nodesQuery.isSuccess ? 'available' : nodesQuery.isError ? 'failed' : 'unavailable',
            performance: performanceQuery.isSuccess ? 'available' : performanceQuery.isError ? 'failed' : 'unavailable',
            latest_diagnostics: diagnosticHistoryQuery.isSuccess ? 'available' : diagnosticHistoryQuery.isError ? 'failed' : 'unavailable',
            diagnostic_interventions: interventionsQuery.isSuccess ? 'available' : interventionsQuery.isError ? 'failed' : 'unavailable',
            root_cause_reviews: reviewsQuery.isSuccess ? 'available' : reviewsQuery.isError ? 'failed' : 'unavailable',
            inspection_history: historyQuery.isSuccess ? 'available' : historyQuery.isError ? 'failed' : 'unavailable',
          },
        },
        imported_gc_logs: gcAnalyses,
        imported_slow_logs: slowLogAnalyses,
        ai_analysis_guide: {
          role: 'You are an Elasticsearch/OpenSearch/Easysearch SRE. Analyze this offline evidence package and distinguish observations, hypotheses, and confirmed causes.',
          instructions: [
            'Start with cluster distribution/version, health, node/index/shard topology and collection time windows.',
            'Use node and shard placement data to identify hot nodes, uneven shard distribution and unassigned copies.',
            'Correlate timestamped slow-log events with node-level CPU, sampled JVM heap occupancy, thread-pool queues/rejections and GC pauses. The 6-hour performance export is downsampled; slow-log alignment uses a nearest sample within a bounded 90-second tolerance. Verify node identity and time zone before interpreting alignment.',
            'Use redacted slow-log query fingerprints to group repeated query shapes. Query literal values and credential-like fields have been removed; do not attempt to reconstruct them.',
            'Compare timestamps and node identities before correlating events. Do not infer causality from temporal coincidence alone.',
            'Call out missing, failed, stale, truncated or incomparable data. Do not treat missing data as zero.',
            'For every suspected root cause, provide supporting evidence, contradictory evidence, confidence and validation steps.',
            'Prioritize low-risk actions and state operational risks. Never recommend changing heap sizing without workload and allocation evidence.',
          ],
          data_dictionary: {
            cluster: 'Non-secret cluster identity and software metadata.',
            'collection.sources.overview': 'Cluster health, node/shard counts, document totals and aggregate storage.',
            'collection.sources.nodes': 'Node inventory and roles.',
            'collection.sources.cluster_topology': 'Shard placement, node topology and cluster settings.',
            'collection.sources.indices': 'Per-index health, document counts, shard counts and store byte sizes.',
            'collection.sources.performance': 'Time-series node CPU, heap, GC counters, thread-pool and filesystem metrics, plus search/indexing operation counters and interval-average service time derived from adjacent counter samples.',
            'collection.sources.latest_diagnostics': 'Most recent persisted diagnostic report; reading it does not trigger a new cluster inspection.',
            'collection.sources.diagnostic_history': 'Persisted diagnostic report history, newest first.',
            'collection.sources.diagnostic_interventions': 'Recorded remediation actions and control/confounder metadata.',
            'collection.sources.root_cause_reviews': 'Human confirmed, rejected or inconclusive root-cause reviews.',
            'collection.sources.inspection_history': 'Historical inspection reports, if retained.',
            imported_gc_logs: 'Per-file parsed GC events, line numbers, timestamps or JVM uptime, heap before/after/capacity, pause duration, event classification and summary statistics.',
            imported_slow_logs: 'Locally parsed and redacted Elasticsearch/OpenSearch/Easysearch slow-log events with node/index/shard/operation/took metadata, query-shape fingerprints, top-query aggregates and bounded node telemetry/GC timestamp correlations. Raw query literals are not retained.',
          },
          data_notes: [
            'Cluster credentials and connection endpoint are intentionally excluded.',
            'The package still contains internal node/index names, node addresses, shard topology, operational metrics and human review notes. Review it before sharing with an external AI service.',
            'Performance samples are bounded by the exported 6-hour query window and local retention settings.',
            'GC pause summaries are derived from imported text logs; parser coverage depends on JVM log format.',
            'Slow-log imports are parsed in the browser and are not uploaded. Credential-like fields and query literal values are redacted before retaining/exporting the normalized events; filenames, node/index names and source event IDs may still be sensitive.',
            'Slow-log correlation is approximate and requires matching node identity and wall-clock timestamps. The 6-hour performance export is downsampled and uses a 90-second nearest-sample tolerance; unmatched events remain unmatched.',
            'This package is a point-in-time export and does not update automatically.',
            'Export reads persisted diagnostic history and does not trigger a new diagnostics run.',
            'Root-cause reviews and interventions are included as separate records for auditability.',
          ],
        },
      };
      const blob = new Blob([JSON.stringify(bundle, null, 2)], { type: 'application/json;charset=utf-8' });
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.download = `inspect-${cluster.name.replace(/[^a-zA-Z0-9._-]+/g, '-')}-analysis-${new Date().toISOString().replace(/[:.]/g, '-')}.json`;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast.success(t("AI analysis package exported"));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("Export failed"));
    } finally {
      setExporting(false);
    }
  };

  const eventRows = gcAnalyses.flatMap(analysis => analysis.events.filter(event => event.pause_ms !== undefined).map((event, index) => ({
    key: `${analysis.file_name}-${event.line}-${index}`, file: analysis.file_name, ...event,
  }))).sort((a, b) => (b.pause_ms || 0) - (a.pause_ms || 0)).slice(0, 100);

  const sources = [overviewQuery, indicesQuery, explorerQuery, nodesQuery, performanceQuery, diagnosticHistoryQuery, interventionsQuery, reviewsQuery, historyQuery];
  const handleFiles = (files: FileList | File[]) => { for (const file of Array.from(files)) void importLog(file); };
  return <div className="offline-analysis-page space-y-4">
    <DataGridRequestStatus loading={sources.some(query=>query.isLoading)} refreshing={sources.some(query=>query.isFetching)} error={failedSources ? `${failedSources} ${t('data sources failed to load')}` : null} partial={failedSources>0&&sources.some(query=>query.isSuccess)} onRetry={()=>sources.forEach(query=>{if(query.isError)void query.refetch();})} onRefresh={()=>sources.forEach(query=>void query.refetch())}/><header className="page-heading flex flex-wrap items-center justify-between gap-3"><div><h2 className="text-xl font-semibold">{t("Offline Analysis")}</h2><p className="text-sm text-muted-foreground">{t("Export cluster evidence for AI-assisted investigation, or import JVM GC and search slow logs for local analysis.")}</p></div><Button onClick={exportBundle} disabled={exporting || sources.some(query => query.isLoading)}><CloudDownload size={16}/>{exporting ? t("Exporting…") : t("Export AI analysis package")}</Button></header>
    <nav className="offline-analysis-tabs" role="tablist" aria-label={t("Offline analysis sections")}><button type="button" role="tab" aria-selected={activeOfflineTab==='evidence'} className="offline-analysis-tab" onClick={()=>setActiveOfflineTab('evidence')}>{t("Cluster evidence")}</button><button type="button" role="tab" aria-selected={activeOfflineTab==='gc'} className="offline-analysis-tab" onClick={()=>setActiveOfflineTab('gc')}>{t("GC logs")} <span>{formatNumber(totalGCEvents)}</span></button><button type="button" role="tab" aria-selected={activeOfflineTab==='slow'} className="offline-analysis-tab" onClick={()=>setActiveOfflineTab('slow')}>{t("Slow logs")} <span>{formatNumber(slowLogAnalyses.reduce((sum,item)=>sum+item.parsed_events,0))}</span></button></nav>
    {activeOfflineTab==='evidence'&&<><div role="note" className="rounded-lg border border-blue-500/30 bg-blue-500/5 p-3 text-sm"><strong>{t("Designed for disconnected environments")}</strong><p className="mt-1 text-muted-foreground">{t("The export is a self-contained JSON evidence package with an AI analysis guide. Credentials and connection endpoints are excluded, but internal node/index names, addresses, topology and review notes remain; review the package before sharing it externally.")}</p></div>
    <section className="rounded-xl border bg-card p-4"><header className="mb-3 flex items-center justify-between"><h3 className="font-semibold">{t("Cluster evidence")}</h3><span className={`rounded-full px-2 py-1 text-xs ${failedSources ? 'bg-amber-500/10 text-amber-600' : readyCount === 9 ? 'bg-emerald-500/10 text-emerald-600' : 'bg-blue-500/10 text-blue-600'}`}>{readyCount}{t("/9 sources ready")}</span></header>
      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">{[[t("Indices"),indicesQuery.data?.length ?? '—'],[t("Cluster nodes"),nodesQuery.data?.length ?? '—'],[t("Performance nodes"),performanceQuery.data?.trends.length ?? '—'],[t("Diagnostic findings"),diagnosticHistoryQuery.data?.items?.[0]?.finding_count ?? '—'],[t("Inspection history"),historyQuery.data?.items.length ?? '—']].map(([label,value])=><div key={String(label)} className="rounded-lg border p-3"><div className="text-xs text-muted-foreground">{label}</div><div className="mt-1 text-xl font-semibold">{value}</div></div>)}</div>
      <p className="mt-3 text-sm text-muted-foreground">{t("Included sources: cluster overview, node inventory, cluster topology and shard placement, index inventory and sizes, up to 6 hours of retained performance samples, latest diagnostic report, inspection history and imported GC/slow-log analyses. Failed sources are explicitly marked in the export instead of being silently treated as empty data.")}</p>
      {failedSources > 0 && <p role="alert" className="mt-3 rounded-lg border border-amber-500/30 bg-amber-500/5 p-3 text-sm">{failedSources} {t("evidence source(s) could not be loaded. You can still export available data; each source's status is recorded.")}</p>}
    </section></>}
    {activeOfflineTab==='gc'&&<section className="rounded-xl border bg-card p-4"><h3 className="mb-3 flex items-center gap-2 font-semibold"><FileSearch size={17}/>{t("Import and analyze JVM GC logs")}</h3>
      <label className="flex min-h-36 cursor-pointer flex-col items-center justify-center rounded-lg border-2 border-dashed p-5 text-center transition-colors hover:border-primary hover:bg-muted/30" onDragOver={event=>event.preventDefault()} onDrop={event=>{event.preventDefault();handleFiles(event.dataTransfer.files);}}><UploadCloud size={28} className="mb-2 text-muted-foreground"/><span className="font-medium">{t("Click or drag GC log files here")}</span><span className="mt-1 max-w-2xl text-xs text-muted-foreground">{t("Supports HotSpot unified logging (JDK 9+), legacy GC pause formats and gzip-compressed logs. Multiple files supported; maximum 50 MiB compressed / 64 MiB expanded per file. Files are parsed locally and are not uploaded.")}</span><input className="sr-only" type="file" accept=".log,.txt,.gc,.gz" multiple onChange={event=>{if(event.target.files)handleFiles(event.target.files);event.currentTarget.value='';}}/></label>
      {gcAnalyses.length > 0 ? <>
        <div className="mt-4 grid grid-cols-2 gap-3 lg:grid-cols-4">{[[t("GC events"),formatNumber(totalGCEvents)],[t("Full GC"),gcSummary.full],[t("Total pause time"),`${(gcSummary.pauses/1000).toFixed(2)} s`],[t("Longest pause"),`${gcSummary.max.toFixed(1)} ms`]].map(([label,value])=><div key={String(label)} className="rounded-lg border p-3"><div className="text-xs text-muted-foreground">{label}</div><div className="mt-1 text-xl font-semibold">{value}</div></div>)}</div>
        <div className="mt-4 space-y-2">{gcAnalyses.map(analysis=><article key={analysis.file_name} className="rounded-lg border p-3"><header className="flex flex-wrap items-center justify-between gap-2"><div className="flex flex-wrap items-center gap-2"><strong className="text-sm">{analysis.file_name}</strong><span className="rounded bg-muted px-2 py-0.5 text-xs">{formatBytes(analysis.file_size_bytes)}</span><span className="rounded bg-blue-500/10 px-2 py-0.5 text-xs text-blue-600">{formatNumber(analysis.parsed_events)} {t("events")}</span></div><Button variant="ghost" size="sm" onClick={()=>setGCAnalyses(cluster.id,current=>current.filter(item=>item.file_name!==analysis.file_name))}><Trash2 size={14}/>{t("Remove")}</Button></header>
          <div className="mt-3 grid grid-cols-2 gap-2 text-xs sm:grid-cols-3 xl:grid-cols-5">{[[t("Young GC"),analysis.summary.young_count],[t("Mixed GC"),analysis.summary.mixed_count],[t("Full GC"),analysis.summary.full_count],[t("Concurrent"),analysis.summary.concurrent_count],[t("Average pause"),`${analysis.summary.average_pause_ms.toFixed(2)} ms`],['P95 / P99',`${analysis.summary.p95_pause_ms.toFixed(1)} / ${analysis.summary.p99_pause_ms.toFixed(1)} ms`],[t("Over 200 ms"),analysis.summary.pauses_over_200ms],[t("Over 1 s"),analysis.summary.pauses_over_1s],[t("Reclaimed"),formatBytes(analysis.summary.total_reclaimed_bytes)],[t("Est. allocation"),analysis.summary.estimated_allocation_rate_bytes_per_sec>0?`${formatBytes(analysis.summary.estimated_allocation_rate_bytes_per_sec)}/s`:'—'],[t("Peak allocation"),analysis.summary.peak_allocation_rate_bytes_per_sec>0?`${formatBytes(analysis.summary.peak_allocation_rate_bytes_per_sec)}/s`:'—']].map(([label,value])=><div key={String(label)}><span className="text-muted-foreground">{label}: </span><strong>{value}</strong></div>)}</div>
          {analysis.warnings.map(warning=><p key={warning} role="alert" className="mt-2 rounded border border-amber-500/30 bg-amber-500/5 p-2 text-xs">{t(warning)}</p>)}
        </article>)}</div>
        <section className="mt-4 rounded-lg border p-3"><h4 className="mb-2 font-medium">{t("Longest GC pauses · top 100 of retained events")}</h4><DataGrid rows={eventRows} getRowId={row=>row.key} pageSize={10} selection empty={t("No matching rows")} labels={{columns:t("Visible columns"),search:t("Search"),selected:t("Selected"),rowsPerPage:t("Rows per page"),previous:t("Previous"),next:t("Next"),page:t("Page"),of:t("of"),selectAll:t("Select all"),actions:t("Actions")}} searchable={(row,query)=>[row.file,String(row.line),row.kind,row.cause||'',row.timestamp||''].some(value=>value.toLowerCase().includes(query))} bulkActions={[{label:t("Export selected"),onSelect:selected=>{const fields=[t("File"),t("Line"),t("Type"),t("Pause"),t("Heap before → after"),t("Timestamp / uptime"),t("Cause")];const quote=(value:unknown)=>`"${String(value??'').replace(/"/g,'""')}"`;const csv=[fields,...selected.map(row=>[row.file,row.line,row.kind,row.pause_ms,`${row.heap_before_bytes??''} -> ${row.heap_after_bytes??''}`,row.timestamp??row.uptime_seconds??'',row.cause??''])].map(line=>line.map(quote).join(',')).join('\r\n');const blob=new Blob(['\ufeff',csv],{type:'text/csv;charset=utf-8'});const url=URL.createObjectURL(blob);const anchor=document.createElement('a');anchor.href=url;anchor.download='gc-selected-events.csv';anchor.click();URL.revokeObjectURL(url);toast.success(t("Selected GC events exported"));}}]} rowActions={row=>[{label:t("Copy event"),onSelect:async selected=>{try{await navigator.clipboard.writeText(JSON.stringify(selected,null,2));toast.success(t("Event copied"));}catch{toast.error(t("Clipboard access unavailable"));}}}]} columns={[{id:'file',header:t("File"),sortValue:row=>row.file,filterType:'text',filterValue:row=>row.file,cell:row=><span className="max-w-40 truncate" title={row.file}>{row.file}</span>},{id:'line',header:t("Line"),sortValue:row=>row.line,cell:row=>row.line},{id:'type',header:t("Type"),sortValue:row=>row.kind,filterValue:row=>row.kind,filterOptions:[...new Set(eventRows.map(row=>row.kind))].sort().map(value=>({value,label:t(value)})),cell:row=>row.kind},{id:'pause',header:t("Pause"),sortValue:row=>row.pause_ms,cell:row=>`${row.pause_ms?.toFixed(2)} ms`},{id:'heap',header:t("Heap before → after"),sortValue:row=>row.heap_before_bytes,cell:row=>row.heap_before_bytes!==undefined?`${formatBytes(row.heap_before_bytes)} → ${formatBytes(row.heap_after_bytes||0)}`:'—'},{id:'time',header:'Timestamp / uptime',sortValue:row=>row.timestamp||row.uptime_seconds,cell:row=>row.timestamp||(row.uptime_seconds!==undefined?`${row.uptime_seconds}s`:'—')},{id:'cause',header:t("Cause"),sortValue:row=>row.cause,filterType:'text',filterValue:row=>row.cause??'',cell:row=>row.cause||'—'}]}/></section>
      </> : <p className="p-6 text-center text-sm text-muted-foreground">{t("No GC logs imported yet")}</p>}
    </section>}
    {activeOfflineTab==='slow'&&<SlowLogAnalysisSection analyses={slowLogAnalyses} onChange={value => setSlowLogAnalyses(cluster.id, value)} performanceTrends={performanceQuery.data?.trends ?? []} gcAnalyses={gcAnalyses} clusterId={cluster.id}/>}
    {activeOfflineTab==='evidence'&&<section className="rounded-xl border bg-card p-4"><h3 className="mb-2 font-semibold">{t("Offline workflow")}</h3><ol className="list-decimal space-y-1 pl-5 text-sm text-muted-foreground"><li>{t("Load cluster evidence while connected, then export the AI analysis package.")}</li><li>{t("Import JVM GC and Elasticsearch/OpenSearch/Easysearch slow-log files from affected data nodes; filenames should identify their source node where possible.")}</li><li>{t("Export again to include parsed GC events, redacted slow-log events, query fingerprints, summaries and correlation evidence.")}</li><li>{t("Move the JSON package to the offline AI environment and ask it to follow the embedded analysis guide.")}</li></ol></section>}
  </div>;
}

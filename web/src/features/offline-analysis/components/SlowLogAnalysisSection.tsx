import { useTranslation } from 'react-i18next';
import React, { useEffect, useMemo, useState } from 'react';
import { FileSearch, Trash2, UploadCloud } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { DataGrid } from '@/components/ui/data-grid';
import { toast } from '@/components/ui/toast';
import i18n from '@/shared/i18n';
import '@/shared/i18n/features';
import { formatBytes, formatNumber, formatDateTime } from '@/shared/lib/format';
import type { GCAnalysis } from '../lib/gc-parser';
import { analyzeSlowLog, type SlowLogAnalysis, type SlowLogEvent } from '../lib/slow-log-parser';
import type { PerformanceTrend, PerformanceSample } from '@/features/performance/types';
import { useIncidentCursor, type IncidentMarker } from '@/shared/store/incident-cursor';

const t = (key: string, options?: Record<string, unknown>) => i18n.t(key, { ns: 'features', ...(options ?? {}) });
const MAX_FILE_BYTES = 50 * 1024 * 1024;
const MAX_EXPANDED_BYTES = 64 * 1024 * 1024;
const MAX_DECOMPRESSION_RATIO = 100;
const MAX_FILES = 10;
const MAX_TOTAL_EVENTS = 100_000;

async function readSlowLogFile(file: File): Promise<string> {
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
      if (size > MAX_EXPANDED_BYTES || size > Math.max(1, file.size) * MAX_DECOMPRESSION_RATIO) {
        await reader.cancel();
        throw new Error(t('Decompressed log exceeds the size or compression-ratio safety limit.'));
      }
      chunks.push(value);
    }
  } finally { reader.releaseLock(); }
  const merged = new Uint8Array(size);
  let offset = 0;
  for (const chunk of chunks) { merged.set(chunk, offset); offset += chunk.byteLength; }
  return new TextDecoder().decode(merged);
}
function nearestSample(samples: PerformanceSample[], timestamp: number): PerformanceSample | undefined {
  let best: PerformanceSample | undefined;
  let distance = Number.POSITIVE_INFINITY;
  for (const sample of samples) {
    const candidate = Math.abs(Date.parse(sample.observed_at) - timestamp);
    if (Number.isFinite(candidate) && candidate < distance) { best = sample; distance = candidate; }
  }
  return distance <= 90_000 ? best : undefined;
}
function nodeMatches(event: SlowLogEvent, trend: PerformanceTrend, fileName: string): boolean {
  if (event.node_id) return event.node_id === trend.node_id;
  if (event.node_name) return event.node_name.toLowerCase() === trend.node_name.toLowerCase();
  const file = fileName.toLowerCase();
  return Boolean((trend.node_name && file.includes(trend.node_name.toLowerCase())) || (trend.node_id && file.includes(trend.node_id.toLowerCase())));
}
function queueDepth(sample: PerformanceSample): number | undefined {
  const values = Object.values(sample.thread_pool_queue ?? {}).filter(value => Number.isFinite(value) && value >= 0);
  return values.length ? values.reduce((sum, value) => sum + value, 0) : undefined;
}

export function SlowLogAnalysisSection({ analyses, onChange, performanceTrends, gcAnalyses, clusterId }: {
  analyses: SlowLogAnalysis[];
  onChange: (value: SlowLogAnalysis[] | ((current: SlowLogAnalysis[]) => SlowLogAnalysis[])) => void;
  performanceTrends: PerformanceTrend[];
  gcAnalyses: GCAnalysis[];
  clusterId: number;
}) {
  const { t } = useTranslation('features');
  const setIncidentCursor = useIncidentCursor(state => state.setCursor);
  const setIncidentMarkers = useIncidentCursor(state => state.setMarkers);
  const totalEvents = analyses.reduce((sum, item) => sum + item.parsed_events, 0);
  const eventRows = useMemo(() => {
    const topEvents = analyses.flatMap(analysis => analysis.events.map((event, index) => ({ analysis, event, index })))
      .sort((a, b) => (b.event.took_ms ?? -1) - (a.event.took_ms ?? -1)).slice(0, 100);
    return topEvents.map(({ analysis, event, index }) => {
      const at = event.timestamp ? Date.parse(event.timestamp) : Number.NaN;
      const trend = performanceTrends.find(item => nodeMatches(event, item, analysis.file_name));
      const sample = Number.isFinite(at) && event.timestamp_timezone_known && trend ? nearestSample(trend.samples, at) : undefined;
      const gcFile = gcAnalyses.find(item => {
        const file = item.file_name.toLowerCase();
        return Boolean((event.node_name && file.includes(event.node_name.toLowerCase())) || (event.node_id && file.includes(event.node_id.toLowerCase())));
      });
      const gcEvent = Number.isFinite(at) && event.timestamp_timezone_known && gcFile ? gcFile.events.reduce<{ event: GCAnalysis['events'][number]; distance: number } | undefined>((best, candidate) => {
        if (!candidate.timestamp || !candidate.timestamp_timezone_known) return best;
        const distance = Math.abs(Date.parse(candidate.timestamp) - at);
        return Number.isFinite(distance) && (!best || distance < best.distance) ? { event: candidate, distance } : best;
      }, undefined) : undefined;
      const alignedGC = gcEvent && gcEvent.distance <= 90_000 ? gcEvent.event : undefined;
      return { key: analysis.file_name + '-' + event.line + '-' + index, file: analysis.file_name, ...event, aligned_performance: sample, aligned_gc: alignedGC, queue_depth: sample ? queueDepth(sample) : undefined };
    });
  }, [analyses, performanceTrends, gcAnalyses]);
  const performanceAligned = eventRows.filter(row => row.aligned_performance).length;
  const gcAligned = eventRows.filter(row => row.aligned_gc).length;

  const [selectedTimelineKey, setSelectedTimelineKey] = useState('');
  const timelineEvents = useMemo(() => {
    const items: { key:string; at:number; lane:'telemetry'|'gc'|'slow'; node:string; label:string; detail:string; value?:number }[] = [];
    const telemetry=performanceTrends.flatMap(trend=>trend.samples.map(sample=>({trend,sample,at:Date.parse(sample.observed_at)}))).filter(item=>Number.isFinite(item.at));
    const telemetryStride=Math.max(1,Math.ceil(telemetry.length/250));
    telemetry.filter((_,index)=>index%telemetryStride===0||index===telemetry.length-1).forEach(({trend,sample,at})=>items.push({key:`sample-${trend.node_id}-${sample.observed_at}`,at,lane:'telemetry',node:trend.node_name||trend.node_id,label:t('Performance sample'),detail:`CPU ${sample.cpu_percent>=0?sample.cpu_percent.toFixed(1)+'%':'—'} · Heap ${sample.heap_used_percent>=0?sample.heap_used_percent.toFixed(1)+'%':'—'} · Queue ${queueDepth(sample)??'—'}`}));
    const gcCandidates=gcAnalyses.flatMap(analysis=>{const file=analysis.file_name.toLowerCase();const trend=performanceTrends.find(item=>(item.node_name&&file.includes(item.node_name.toLowerCase()))||(item.node_id&&file.includes(item.node_id.toLowerCase())));return analysis.events.map((event,index)=>({analysis,trend,event,index,at:event.timestamp&&event.timestamp_timezone_known?Date.parse(event.timestamp):Number.NaN})).filter(item=>Number.isFinite(item.at)&&item.event.pause_ms!==undefined);}).sort((a,b)=>(b.event.pause_ms??0)-(a.event.pause_ms??0)).slice(0,120);
    for(const {analysis,trend,event,index,at} of gcCandidates)items.push({key:`gc-${analysis.file_name}-${event.line}-${index}`,at,lane:'gc',node:trend?.node_name||trend?.node_id||analysis.file_name,label:`${event.kind} ${t('GC pause')}`,detail:`${event.pause_ms!.toFixed(1)} ms · ${event.cause||t('Cause unavailable')}`,value:event.pause_ms});
    for (const row of eventRows) if(row.timestamp&&row.timestamp_timezone_known){const at=Date.parse(row.timestamp);if(Number.isFinite(at))items.push({key:`slow-${row.key}`,at,lane:'slow',node:row.node_name||row.node_id||row.file,label:t('Slow query'),detail:`${row.operation} · ${row.took_ms?.toFixed(1)??'—'} ms · ${row.query_summary}`,value:row.took_ms});}
    return items.sort((a,b)=>a.at-b.at);
  },[performanceTrends,gcAnalyses,eventRows]);
  const selectedTimelineEvent=timelineEvents.find(item=>item.key===selectedTimelineKey);
  const incidentMarkers = useMemo<IncidentMarker[]>(() => timelineEvents
    .filter(item => item.lane !== 'telemetry')
    .map(item => ({ timestamp: item.at, kind: item.lane === 'slow' ? 'slow-query' : 'gc-pause', nodeId: performanceTrends.find(trend => trend.node_id === item.node || trend.node_name === item.node)?.node_id, nodeName: item.node, label: item.label, detail: item.detail, value: item.value })), [timelineEvents, performanceTrends]);
  useEffect(() => { setIncidentMarkers(clusterId, incidentMarkers); }, [clusterId, incidentMarkers, setIncidentMarkers]);
  useEffect(() => { if (selectedTimelineEvent) setIncidentCursor(clusterId, selectedTimelineEvent.at, selectedTimelineEvent.lane === 'slow' ? 'slow-log' : selectedTimelineEvent.lane === 'gc' ? 'gc-log' : 'performance', incidentMarkers); }, [clusterId, selectedTimelineEvent, incidentMarkers, setIncidentCursor]);
  const timelineStart=timelineEvents.length?timelineEvents[0].at:0;
  const timelineEnd=timelineEvents.length?timelineEvents[timelineEvents.length-1].at:0;
  const timelineSpan=Math.max(1,timelineEnd-timelineStart);
  const topQueries = useMemo(() => {
    const groups = new Map<string, SlowLogEvent[]>();
    for (const analysis of analyses) for (const event of analysis.events) {
      const group = groups.get(event.query_fingerprint) ?? [];
      group.push(event);
      groups.set(event.query_fingerprint, group);
    }
    return [...groups.entries()].map(([fingerprint, group]) => {
      const values = group.map(event => event.took_ms).filter((value): value is number => value !== undefined);
      const sorted = [...values].sort((a, b) => a - b);
      const indices = [...new Set(group.map(event => event.index).filter((value): value is string => Boolean(value)))].slice(0, 20);
      const nodes = [...new Set(group.map(event => event.node_name).filter((value): value is string => Boolean(value)))].slice(0, 20);
      const timestamps = group.map(event => event.timestamp).filter((value): value is string => Boolean(value)).sort();
      return {
        fingerprint, query_summary: group[0].query_summary, count: group.length, took_count: values.length,
        average_took_ms: values.length ? values.reduce((sum, value) => sum + value, 0) / values.length : 0,
        max_took_ms: values.reduce((max, value) => Math.max(max, value), 0),
        p95_took_ms: sorted.length ? sorted[Math.max(0, Math.ceil(sorted.length * 0.95) - 1)] : 0,
        last_seen: timestamps.at(-1), indices, nodes,
      };
    }).sort((a, b) => b.count - a.count || b.max_took_ms - a.max_took_ms).slice(0, 10);
  }, [analyses]);

  const importFiles = async (files: FileList | File[]) => {
    let currentAnalyses = analyses;
    for (const file of Array.from(files)) {
      if (file.size > MAX_FILE_BYTES) { toast.error(t('{{file}} exceeds the 50 MiB per-file limit', { file: file.name })); continue; }
      if (currentAnalyses.length >= MAX_FILES) { toast.error(t('At most 10 slow-log files can be kept in one analysis session.')); break; }
      try {
        const result = analyzeSlowLog(await readSlowLogFile(file), file.name);
        const currentCount = currentAnalyses.reduce((sum, item) => sum + item.parsed_events, 0);
        if (currentCount + result.parsed_events > MAX_TOTAL_EVENTS) throw new Error(t('Slow-log event limit of 100,000 per analysis session reached.'));
        const duplicates = currentAnalyses.filter(item => item.file_name === file.name || item.file_name.startsWith(file.name + ' (')).length;
        const added = { ...result, file_name: duplicates ? file.name + ' (' + (duplicates + 1) + ')' : file.name };
        currentAnalyses = [...currentAnalyses, added];
        onChange(current => [...current, added]);
        toast.success(t('{{file}}: parsed {{count}} slow-log events', { file: file.name, count: formatNumber(result.parsed_events) }));
      } catch (error) {
        toast.error(t('Could not parse {{file}}: {{error}}', { file: file.name, error: error instanceof Error ? error.message : t('unknown error') }));
      }
    }
  };
  const gridLabels = { columns: t('Visible columns'), search: t('Search'), selected: t('Selected'), rowsPerPage: t('Rows per page'), previous: t('Previous'), next: t('Next'), page: t('Page'), of: t('of'), selectAll: t('Select all'), actions: t('Actions') };
  return <section className="rounded-xl border bg-card p-4">
    <h3 className="mb-3 flex items-center gap-2 font-semibold"><FileSearch size={17}/>{t('Import and analyze search slow logs')}</h3>
    <label className="flex min-h-32 cursor-pointer flex-col items-center justify-center rounded-lg border-2 border-dashed p-5 text-center transition-colors hover:border-primary hover:bg-muted/30" onDragOver={event => event.preventDefault()} onDrop={event => { event.preventDefault(); void importFiles(event.dataTransfer.files); }}>
      <UploadCloud size={28} className="mb-2 text-muted-foreground"/><span className="font-medium">{t('Click or drag slow-log files here')}</span>
      <span className="mt-1 max-w-3xl text-xs text-muted-foreground">{t('Supports Elasticsearch, OpenSearch and Easysearch JSON/NDJSON and common Java slow-log text formats, including gzip. Files are parsed locally; query literals and credential-like fields are redacted before retaining or exporting. Maximum 50 MiB compressed / 64 MiB expanded, 100:1 decompression ratio, 25,000 events per file, 1 MiB per line, 10 files and 100,000 events per session.')}</span>
      <input className="sr-only" type="file" accept=".log,.txt,.json,.ndjson,.gz" multiple onChange={event => { if (event.target.files) void importFiles(event.target.files); event.currentTarget.value = ''; }}/>
    </label>
    {analyses.length ? <>
      <div className="mt-4 grid grid-cols-2 gap-3 lg:grid-cols-5">{[
        [t('Slow-log events'), formatNumber(totalEvents)],
        [t('Search events'), formatNumber(analyses.reduce((sum, item) => sum + item.summary.search_count, 0))],
        [t('Indexing events'), formatNumber(analyses.reduce((sum, item) => sum + item.summary.indexing_count, 0))],
        [t('Average took'), (analyses.reduce((sum, item) => sum + item.summary.average_took_ms * item.summary.took_count, 0) / Math.max(1, analyses.reduce((count, item) => count + item.summary.took_count, 0))).toFixed(1) + ' ms'],
        [t('Longest took'), Math.max(0, ...analyses.map(item => item.summary.max_took_ms)).toFixed(1) + ' ms'],
      ].map(([label, value]) => <div key={String(label)} className="rounded-lg border p-3"><div className="text-xs text-muted-foreground">{label}</div><div className="mt-1 text-xl font-semibold tabular-nums">{value}</div></div>)}</div>
      <div className="mt-3 rounded-lg border border-blue-500/30 bg-blue-500/5 p-3 text-sm"><strong>{t('Event correlation · nearest sample within ±90 seconds')}</strong><p className="mt-1 text-muted-foreground">{t('{{performance}} of the top 100 slow events align with node CPU/heap/thread-pool telemetry; {{gc}} align with imported GC pauses. Correlation requires matching node identity and wall-clock timestamps. Temporal alignment is not proof of causality.', { performance: performanceAligned, gc: gcAligned })}</p></div>
      {timelineEvents.length>0&&<section className="mt-4 rounded-lg border p-3"><header className="mb-2 flex flex-wrap items-center justify-between gap-2"><div><h4 className="font-medium">{t('Unified incident timeline')}</h4><p className="text-xs text-muted-foreground">{t('Performance samples, GC pauses and slow queries on one wall-clock axis')}</p></div><span className="text-xs text-muted-foreground">{formatDateTime(new Date(timelineStart))} – {formatDateTime(new Date(timelineEnd))}</span></header><div className="mb-3 flex flex-wrap gap-3 text-xs"><span>● {t('Telemetry')}</span><span className="text-amber-600">● {t('GC pause')}</span><span className="text-red-600">● {t('Slow query')}</span></div><div className="overflow-x-auto"><svg viewBox="0 0 900 150" role="img" aria-label={t('Unified incident timeline')} className="h-auto min-w-[620px] w-full">{(['telemetry','gc','slow'] as const).map((lane,index)=><g key={lane}><text x="4" y={30+index*42} fontSize="11" fill="currentColor">{t(lane==='telemetry'?'Telemetry':lane==='gc'?'GC pause':'Slow query')}</text><line x1="120" x2="888" y1={26+index*42} y2={26+index*42} stroke="currentColor" opacity=".15"/></g>)}{timelineEvents.map(item=>{const x=120+(item.at-timelineStart)/timelineSpan*768;const y=26+(['telemetry','gc','slow'] as const).indexOf(item.lane)*42;const color=item.lane==='telemetry'?'#64748b':item.lane==='gc'?'#d97706':'#dc2626';return <circle key={item.key} cx={x} cy={y} r={item.lane==='telemetry'?2.2:Math.max(3,Math.min(7,3+Math.log10(Math.max(1,item.value??1))))} fill={color} opacity={item.lane==='telemetry'?.45:.9}><title>{`${new Date(item.at).toLocaleString()} · ${item.node} · ${item.detail}`}</title></circle>;})}<text x="120" y="145" fontSize="10" fill="currentColor" opacity=".65">{new Date(timelineStart).toLocaleTimeString()}</text><text x="888" y="145" textAnchor="end" fontSize="10" fill="currentColor" opacity=".65">{new Date(timelineEnd).toLocaleTimeString()}</text></svg></div><div className="mt-3 flex flex-wrap gap-2">{timelineEvents.filter(item=>item.lane!=='telemetry').slice(-12).map(item=><button key={item.key} type="button" onClick={()=>{setSelectedTimelineKey(item.key);setIncidentMarkers(clusterId,incidentMarkers);setIncidentCursor(clusterId,item.at,item.lane==='slow'?'slow-log':item.lane==='gc'?'gc-log':'performance',incidentMarkers);}} className={`max-w-full rounded-md border px-2 py-1 text-left text-xs ${selectedTimelineKey===item.key?'border-primary bg-primary/10':'hover:bg-muted/50'}`}><span className="font-medium">{item.label}</span><span className="ml-2 text-muted-foreground">{new Date(item.at).toLocaleTimeString()} · {item.node}</span></button>)}</div>{selectedTimelineEvent&&<div className="mt-3 rounded-md bg-muted/50 p-3 text-sm"><div className="font-medium">{selectedTimelineEvent.label} · {selectedTimelineEvent.node}</div><p className="mt-1 text-muted-foreground">{formatDateTime(new Date(selectedTimelineEvent.at))} · {selectedTimelineEvent.detail}</p></div>}<p className="mt-2 text-xs text-muted-foreground">{t('Only wall-clock timestamps with known time zones are plotted for imported logs. Visual proximity is temporal context, not proof of causality.')}</p></section>}
      <div className="mt-4 space-y-2">{analyses.map(analysis => <article key={analysis.file_name} className="rounded-lg border p-3"><header className="flex flex-wrap items-center justify-between gap-2"><div className="flex flex-wrap items-center gap-2"><strong className="text-sm">{analysis.file_name}</strong><span className="rounded bg-muted px-2 py-0.5 text-xs">{formatBytes(analysis.file_size_bytes)}</span><span className="rounded bg-blue-500/10 px-2 py-0.5 text-xs text-blue-600">{formatNumber(analysis.parsed_events)} {t('events')}</span></div><Button variant="ghost" size="sm" onClick={() => onChange(current => current.filter(item => item.file_name !== analysis.file_name))}><Trash2 size={14}/>{t('Remove')}</Button></header>
        <div className="mt-3 grid grid-cols-2 gap-2 text-xs sm:grid-cols-4"><span>{t('Search')}: <strong>{analysis.summary.search_count}</strong></span><span>{t('Indexing')}: <strong>{analysis.summary.indexing_count}</strong></span><span>{t('Average took')}: <strong>{analysis.summary.average_took_ms.toFixed(1)} ms</strong></span><span>{t('P95 took')}: <strong>{analysis.summary.p95_took_ms.toFixed(1)} ms</strong></span></div>
        {analysis.warnings.map(warning => <p key={warning} role="alert" className="mt-2 rounded border border-amber-500/30 bg-amber-500/5 p-2 text-xs">{t(warning)}</p>)}
      </article>)}</div>
      {topQueries.length > 0 && <div className="mt-4 rounded-lg border p-3"><h4 className="mb-2 font-medium">{t('Top query fingerprints')}</h4><div className="space-y-2">{topQueries.map(group => <article key={group.fingerprint} className="rounded-lg bg-muted/40 p-3"><div className="flex flex-wrap items-center justify-between gap-2"><strong className="text-sm">{group.query_summary}</strong><span className="text-xs text-muted-foreground">{formatNumber(group.count)} {t('events')}</span></div><p className="mt-1 text-xs text-muted-foreground">{t('Average / P95 / max')}: {group.average_took_ms.toFixed(1)} / {group.p95_took_ms.toFixed(1)} / {group.max_took_ms.toFixed(1)} {t('ms ·')} {t('Indices')}: {group.indices.join(', ') || '—'} · {t('Nodes')}: {group.nodes.join(', ') || '—'}</p><code className="mt-1 block text-[11px] text-muted-foreground">{group.fingerprint}</code></article>)}</div></div>}
      <div className="mt-4 rounded-lg border p-3"><h4 className="mb-2 font-medium">{t('Slow events · top 100 by took time')}</h4><DataGrid rows={eventRows} getRowId={row => row.key} pageSize={10} selection empty={t('No matching rows')} labels={gridLabels} searchable={(row, query) => [row.file, row.node_name ?? '', row.index ?? '', row.operation, row.query_summary, row.search_type ?? '', row.source_event_id ?? ''].some(value => value.toLowerCase().includes(query))} bulkActions={[{ label: t('Export selected'), onSelect: selected => {
        const headers = [t('Time'), t('Node'), t('Index'), t('Shard'), t('Operation'), t('Search type'), t('Took'), t('Source event ID'), t('Query summary'), t('CPU'), t('Heap'), t('Queue'), t('GC pause')];
        const quote = (value: unknown) => '"' + String(value ?? '').replace(/"/g, '""') + '"';
        const csv = [headers, ...selected.map(row => [row.timestamp, row.node_name, row.index, row.shard, row.operation, row.search_type, row.took_ms, row.source_event_id, row.query_summary, row.aligned_performance?.cpu_percent, row.aligned_performance?.heap_used_percent, row.queue_depth, row.aligned_gc?.pause_ms])].map(line => line.map(quote).join(',')).join('\r\n');
        const blob = new Blob(['\ufeff', csv], { type: 'text/csv;charset=utf-8' }); const url = URL.createObjectURL(blob); const anchor = document.createElement('a'); anchor.href = url; anchor.download = 'slow-log-correlated-events.csv'; anchor.click(); URL.revokeObjectURL(url); toast.success(t('Selected slow-log events exported'));
      } }]} rowActions={row => [{ label: t('Copy event'), onSelect: async selected => { try { await navigator.clipboard.writeText(JSON.stringify(selected, null, 2)); toast.success(t('Event copied')); } catch { toast.error(t('Clipboard access unavailable')); } } }]} columns={[
        { id: 'time', header: t('Time'), sortValue: row => row.timestamp ? Date.parse(row.timestamp) : 0, cell: row => row.timestamp ? formatDateTime(new Date(row.timestamp)) : '—' },
        { id: 'node', header: t('Node'), sortValue: row => row.node_name ?? row.node_id ?? '', filterType:'text', filterValue:row=>row.node_name ?? row.node_id ?? '', cell: row => row.node_name ?? row.node_id ?? '—' },
        { id: 'index', header: t('Index'), sortValue: row => row.index ?? '', filterType:'text', filterValue:row=>row.index ?? '', cell: row => row.index ?? '—' },
        { id: 'shard', header: t('Shard'), sortValue: row => row.shard ?? -1, cell: row => row.shard ?? '—' },
        { id: 'operation', header: t('Operation'), sortValue: row => row.operation, filterValue:row=>row.operation, filterOptions:[{value:'search',label:t('Search')},{value:'indexing',label:t('Indexing')},{value:'unknown',label:t('Unknown')}], cell: row => row.operation === 'search' ? t('Search') : row.operation === 'indexing' ? t('Indexing') : t('Unknown') },
        { id: 'search_type', header: t('Search type'), sortValue: row => row.search_type ?? '', filterType:'text', filterValue:row=>row.search_type ?? '', cell: row => row.search_type ?? '—' },
        { id: 'took', header: t('Took'), sortValue: row => row.took_ms ?? -1, cell: row => row.took_ms === undefined ? '—' : row.took_ms.toFixed(2) + ' ms' },
        { id: 'event_id', header: t('Source event ID'), sortValue: row => row.source_event_id ?? '', filterType:'text', filterValue:row=>row.source_event_id ?? '', cell: row => row.source_event_id ?? '—' },
        { id: 'query', header: t('Query summary'), sortValue: row => row.query_summary, filterType:'text', filterValue:row=>row.query_summary, cell: row => <span className="max-w-56 truncate" title={row.query_summary}>{row.query_summary}</span> },
        { id: 'cpu', header: t('CPU'), sortValue: row => row.aligned_performance?.cpu_percent ?? -1, cell: row => row.aligned_performance ? row.aligned_performance.cpu_percent.toFixed(1) + '%' : '—' },
        { id: 'heap', header: t('Heap'), sortValue: row => row.aligned_performance?.heap_used_percent ?? -1, cell: row => row.aligned_performance ? row.aligned_performance.heap_used_percent.toFixed(1) + '%' : '—' },
        { id: 'queue', header: t('Queue'), sortValue: row => row.queue_depth ?? -1, cell: row => row.queue_depth ?? '—' },
        { id: 'gc', header: t('GC pause'), sortValue: row => row.aligned_gc?.pause_ms ?? -1, cell: row => row.aligned_gc?.pause_ms === undefined ? '—' : row.aligned_gc.pause_ms.toFixed(1) + ' ms' },
      ]}/></div>
    </> : <p className="p-6 text-center text-sm text-muted-foreground">{t('No slow logs imported yet')}</p>}
  </section>;
}

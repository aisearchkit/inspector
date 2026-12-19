export type GCEvent = {
  line: number;
  timestamp?: string;
  timestamp_timezone_known?: boolean;
  uptime_seconds?: number;
  kind: 'young' | 'mixed' | 'full' | 'concurrent' | 'other';
  cause?: string;
  heap_before_bytes?: number;
  heap_after_bytes?: number;
  heap_capacity_bytes?: number;
  pause_ms?: number;
  estimated_allocation_rate_bytes_per_sec?: number;
  raw: string;
};
export type GCAnalysis = {
  file_name: string;
  file_size_bytes: number;
  total_lines: number;
  parsed_events: number;
  events: GCEvent[];
  summary: {
    young_count: number; mixed_count: number; full_count: number; concurrent_count: number;
    total_pause_ms: number; average_pause_ms: number; max_pause_ms: number; p95_pause_ms: number; p99_pause_ms: number;
    pauses_over_200ms: number; pauses_over_1s: number;
    total_reclaimed_bytes: number; estimated_allocation_rate_bytes_per_sec: number; peak_allocation_rate_bytes_per_sec: number; heap_before_last_bytes?: number; heap_after_last_bytes?: number;
    first_timestamp?: string; last_timestamp?: string;
  };
  warnings: string[];
  sample_unparsed_lines: string[];
};

function parseBytes(value: string | undefined): number | undefined {
  if (!value) return undefined;
  const match = value.trim().match(/^([\d.]+)\s*(B|K|KB|KIB|M|MB|MIB|G|GB|GIB)?$/i);
  if (!match) return undefined;
  const amount = Number(match[1]);
  const unit = (match[2] || 'B').toUpperCase();
  const power = unit.startsWith('G') ? 3 : unit.startsWith('M') ? 2 : unit.startsWith('K') ? 1 : 0;
  return Number.isFinite(amount) ? Math.round(amount * 1024 ** power) : undefined;
}
function parseTimestamp(line: string): { timestamp?: string; timestamp_timezone_known?: boolean; uptime_seconds?: number } {
  const iso = line.match(/^\[?(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)/);
  if (iso) return { timestamp: iso[1], timestamp_timezone_known: /(?:Z|[+-]\d{2}:?\d{2})/i.test(iso[0]) };
  const uptime = line.match(/^\s*(\d+(?:\.\d+)?)s:/);
  if (uptime) return { uptime_seconds: Number(uptime[1]) };
  const legacy = line.match(/^\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?)\]/);
  return legacy ? { timestamp: legacy[1], timestamp_timezone_known: false } : {};
}

export function analyzeGCLog(text: string, fileName = 'gc.log'): GCAnalysis {
  const lines = text.split(/\r?\n/);
  const events: GCEvent[] = [];
  const unparsed: string[] = [];
  let truncated = false;
  for (let index = 0; index < lines.length; index++) {
    const line = lines[index].trim();
    if (!line) continue;
    const pause = line.match(/(?:GC\(\d+\).*?)?Pause\s+[A-Za-z]+|Full GC|\[GC\s*\(|GC\s+pause/i);
    const legacyPause = line.match(/\[(?:Full\s+)?GC(?:\s*\([^]]*\))?[\s\S]*?,?\s*([\d.]+)\s*secs?\]/i);
    const heap = line.match(/([\d.]+\s*(?:[BKMG]i?B?|B))\s*->\s*([\d.]+\s*(?:[BKMG]i?B?|B))(?:\s*\(\s*([\d.]+\s*(?:[BKMG]i?B?|B))\s*\))?/i);
    const duration = line.match(/([\d.]+)\s*(ms|secs?|s)\s*$/i) || line.match(/,\s*([\d.]+)\s*(ms|secs?|s)(?:\s|$)/i);
    if (!pause && !legacyPause && !heap) continue;
    let pauseMs = duration ? Number(duration[1]) * (/^s|sec/i.test(duration[2]) ? 1000 : 1) : undefined;
    if (legacyPause) pauseMs = Number(legacyPause[1]) * 1000;
    const kind: GCEvent['kind'] = /full\s*gc|pause full/i.test(line) ? 'full' : /pause mixed/i.test(line) ? 'mixed' : /pause young|\[gc\s*\(/i.test(line) ? 'young' : /concurrent/i.test(line) ? 'concurrent' : 'other';
    const event: GCEvent = {
      line: index + 1, ...parseTimestamp(line), kind,
      cause: line.match(/\(([^()]*(?:Allocation Failure|G1 Evacuation Pause|Metadata GC Threshold|System\.gc)[^()]*)\)/i)?.[1],
      heap_before_bytes: parseBytes(heap?.[1]), heap_after_bytes: parseBytes(heap?.[2]), heap_capacity_bytes: parseBytes(heap?.[3]),
      pause_ms: Number.isFinite(pauseMs) ? pauseMs : undefined, raw: line.slice(0, 1200),
    };
    if (events.length < 25000) events.push(event); else truncated = true;
    if (!pauseMs && !heap && unparsed.length < 20) unparsed.push(line.slice(0, 500));
  }
  const allocationRates: number[] = [];
  for (let index = 1; index < events.length; index++) {
    const previous = events[index - 1]; const current = events[index];
    if (previous.heap_after_bytes === undefined || current.heap_before_bytes === undefined) continue;
    const previousTime = previous.timestamp ? Date.parse(previous.timestamp) / 1000 : previous.uptime_seconds;
    const currentTime = current.timestamp ? Date.parse(current.timestamp) / 1000 : current.uptime_seconds;
    if (previousTime === undefined || currentTime === undefined || !Number.isFinite(previousTime) || !Number.isFinite(currentTime)) continue;
    const elapsed = currentTime - previousTime;
    if (elapsed <= 0) continue;
    const allocated = Math.max(0, current.heap_before_bytes - previous.heap_after_bytes);
    const rate = allocated / elapsed;
    current.estimated_allocation_rate_bytes_per_sec = rate;
    allocationRates.push(rate);
  }
  const pauses = events.map(event => event.pause_ms).filter((value): value is number => value !== undefined && Number.isFinite(value));
  const lastHeap = [...events].reverse().find(event => event.heap_after_bytes !== undefined);
  const sortedPauses = [...pauses].sort((a, b) => a - b);
  const percentile = (ratio: number) => sortedPauses.length ? sortedPauses[Math.max(0, Math.ceil(sortedPauses.length * ratio) - 1)] : 0;
  const summary: GCAnalysis['summary'] = {
    young_count: events.filter(event => event.kind === 'young').length,
    mixed_count: events.filter(event => event.kind === 'mixed').length,
    full_count: events.filter(event => event.kind === 'full').length,
    concurrent_count: events.filter(event => event.kind === 'concurrent').length,
    total_pause_ms: pauses.reduce((sum, value) => sum + value, 0),
    average_pause_ms: pauses.length ? pauses.reduce((sum, value) => sum + value, 0) / pauses.length : 0,
    max_pause_ms: pauses.reduce((maximum, value) => Math.max(maximum, value), 0),
    p95_pause_ms: percentile(0.95),
    p99_pause_ms: percentile(0.99),
    pauses_over_200ms: pauses.filter(value => value > 200).length,
    pauses_over_1s: pauses.filter(value => value > 1000).length,
    total_reclaimed_bytes: events.reduce((sum, event) => sum + Math.max(0, (event.heap_before_bytes || 0) - (event.heap_after_bytes || 0)), 0),
    estimated_allocation_rate_bytes_per_sec: allocationRates.length ? allocationRates.reduce((sum, value) => sum + value, 0) / allocationRates.length : 0,
    peak_allocation_rate_bytes_per_sec: allocationRates.reduce((peak, value) => Math.max(peak, value), 0),
    heap_before_last_bytes: lastHeap?.heap_before_bytes,
    heap_after_last_bytes: lastHeap?.heap_after_bytes,
    first_timestamp: events.find(event => event.timestamp)?.timestamp,
    last_timestamp: [...events].reverse().find(event => event.timestamp)?.timestamp,
  };
  const warnings: string[] = [];
  if (!events.length) warnings.push('No recognizable GC pause events found. Check the JVM GC log format and ensure the file contains pause events.');
  if (events.some(event => event.timestamp && !event.timestamp_timezone_known)) warnings.push('Some GC timestamps have no explicit timezone; they are not aligned with cluster telemetry to avoid false time correlation.');
  if (events.length && pauses.length < events.length) warnings.push('Some parsed GC events have no recognized pause duration.');
  if (!allocationRates.length && events.length > 1) warnings.push('Allocation rate could not be estimated: consecutive GC events need heap before/after values and comparable wall-clock timestamps or JVM uptime.');
  if (summary.full_count > 0) warnings.push('Full GC events were found; correlate their frequency and pause duration with allocation pressure and heap occupancy.');
  if (summary.pauses_over_1s > 0) warnings.push('One or more GC pauses exceeded 1 second; inspect request latency and affected node timelines.');
  if (truncated) warnings.push('Only the first 25,000 recognized GC events are retained; later events are omitted to protect browser memory.');
  return { file_name: fileName, file_size_bytes: new Blob([text]).size, total_lines: lines.length, parsed_events: events.length, events, summary, warnings, sample_unparsed_lines: unparsed };
}

export type SlowLogOperation = 'search' | 'indexing' | 'unknown';
export type SlowLogEvent = {
  line: number;
  timestamp?: string;
  timestamp_timezone_known: boolean;
  node_name?: string;
  node_id?: string;
  index?: string;
  shard?: number;
  operation: SlowLogOperation;
  took_ms?: number;
  level?: string;
  search_type?: string;
  source_event_id?: string;
  query_summary: string;
  query_fingerprint: string;
};
export type SlowLogQueryGroup = {
  fingerprint: string;
  query_summary: string;
  count: number;
  took_count: number;
  average_took_ms: number;
  max_took_ms: number;
  p95_took_ms: number;
  last_seen?: string;
  indices: string[];
  nodes: string[];
};
export type SlowLogAnalysis = {
  file_name: string;
  file_size_bytes: number;
  total_lines: number;
  parsed_events: number;
  events: SlowLogEvent[];
  query_groups: SlowLogQueryGroup[];
  summary: {
    search_count: number;
    indexing_count: number;
    unknown_count: number;
    took_count: number;
    average_took_ms: number;
    max_took_ms: number;
    p95_took_ms: number;
    first_timestamp?: string;
    last_timestamp?: string;
  };
  warnings: string[];
  unparsed_lines: number;
};

const MAX_EVENTS = 25_000;
const MAX_LINES = 1_000_000;
const MAX_LINE_CHARS = 1_048_576;
const MAX_SUMMARY_FIELDS = 8;
const MAX_QUERY_DEPTH = 20;
const MAX_QUERY_KEYS = 256;
const QUERY_OPERATORS = new Set(['bool', 'match', 'match_phrase', 'match_phrase_prefix', 'term', 'terms', 'range', 'query_string', 'simple_query_string', 'wildcard', 'prefix', 'regexp', 'fuzzy', 'exists', 'match_all', 'knn', 'nested', 'script_score', 'function_score', 'multi_match', 'ids', 'geo_distance', 'geo_bounding_box']);
const SENSITIVE_KEYS = /^(?:password|passwd|token|access_token|refresh_token|api[_-]?key|authorization|auth|secret|credential|client_secret|session|cookie)$/i;

function getPath(value: unknown, path: string): unknown {
  if (value && typeof value === 'object' && Object.prototype.hasOwnProperty.call(value, path)) return (value as Record<string, unknown>)[path];
  return path.split('.').reduce<unknown>((current, key) => current && typeof current === 'object' ? (current as Record<string, unknown>)[key] : undefined, value);
}
function firstValue(value: unknown, paths: string[]): unknown {
  for (const path of paths) {
    const result = getPath(value, path);
    if (result !== undefined && result !== null && result !== '') return result;
  }
  return undefined;
}
function asString(value: unknown): string | undefined {
  if (typeof value === 'string' && value.trim()) return value.trim();
  if (typeof value === 'number' || typeof value === 'boolean') return String(value);
  return undefined;
}
function parseDuration(value: unknown, fallbackMillis?: unknown): number | undefined {
  if (typeof value === 'number' && Number.isFinite(value) && value >= 0) return value;
  if (typeof value !== 'string') return typeof fallbackMillis === 'number' && Number.isFinite(fallbackMillis) && fallbackMillis >= 0 ? fallbackMillis : undefined;
  const match = value.trim().match(/^([\d.]+)\s*(ns|nanos?|us|µs|micros?|ms|millis?|s|secs?|seconds?)?$/i);
  if (!match) return undefined;
  const amount = Number(match[1]);
  if (!Number.isFinite(amount) || amount < 0) return typeof fallbackMillis === 'number' && Number.isFinite(fallbackMillis) && fallbackMillis >= 0 ? fallbackMillis : undefined;
  const unit = (match[2] || 'ms').toLowerCase();
  if (unit.startsWith('n')) return amount / 1_000_000;
  if (unit.startsWith('u') || unit.startsWith('µ')) return amount / 1_000;
  if (unit.startsWith('s')) return amount * 1000;
  return amount;
}
function normalizeTimestamp(value: unknown): string | undefined {
  const text = asString(value);
  if (!text) return undefined;
  const parsed = Date.parse(text);
  return Number.isFinite(parsed) ? new Date(parsed).toISOString() : undefined;
}
function timestampHasExplicitTimezone(value: unknown): boolean {
  const text = asString(value);
  return Boolean(text && /(?:Z|[+-]\d{2}:?\d{2})$/i.test(text));
}
function operationFrom(...values: unknown[]): SlowLogOperation {
  const text = values.map(asString).filter(Boolean).join(' ').toLowerCase();
  if (/indexing|index[_ .-]?slow|bulk|write/.test(text)) return 'indexing';
  if (/search[_ .-]?slow|query[_ .-]?slow|search|query/.test(text)) return 'search';
  if (/\bindex\b/.test(text)) return 'indexing';
  return 'unknown';
}
function parseShard(value: unknown): number | undefined {
  if (typeof value === 'number' && Number.isInteger(value) && value >= 0) return value;
  if (typeof value === 'string' && /^\d+$/.test(value)) return Number(value);
  return undefined;
}
function parsePlainFields(line: string): Record<string, string> {
  const fields: Record<string, string> = {};
  const regex = /([a-zA-Z_][\w.-]*)\[([\s\S]*?)\](?=,\s*[a-zA-Z_][\w.-]*\[|,?$)/g;
  for (const match of line.matchAll(regex)) fields[match[1].toLowerCase()] = match[2];
  return fields;
}
function parsePlainLine(line: string): { event?: Omit<SlowLogEvent, 'line' | 'query_summary' | 'query_fingerprint'>; source?: unknown } {
  const timestampMatch = line.match(/^\[?(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:[.,]\d+)?(?:Z|[+-]\d{2}:?\d{2})?)/);
  const timestamp = timestampMatch?.[1]?.replace(',', '.');
  const nodeMatch = line.match(/\[(?:WARN|INFO|DEBUG|TRACE|ERROR)\s*\]\s*\[[^\]]+\]\s*\[([^\]]+)\]/i) || line.match(/\[([^\]]+)\]\s*\[[^\]]+\]\s*\[[^\]]+\]/);
  const indexShard = line.match(/\[([^\]]+)\]\[(\d+)\]\s+took\[/i);
  const fields = parsePlainFields(line);
  const component = line.match(/\[[^\]]*slowlog[^\]]*\]/i)?.[0] || line.match(/\[i\.[^\]]+\]/i)?.[0];
  const operation = operationFrom(component, line.slice(0, 240));
  const took = parseDuration(fields.took, fields.took_millis !== undefined ? Number(fields.took_millis) : undefined);
  const source = fields.source ?? fields.query;
  if (!timestamp && !took && !indexShard && !source) return {};
  return {
    event: {
      timestamp: normalizeTimestamp(timestamp), timestamp_timezone_known: timestampHasExplicitTimezone(timestamp), node_name: nodeMatch?.[1], index: indexShard?.[1] || fields.index,
      shard: parseShard(indexShard?.[2] ?? fields.shard), operation, took_ms: took,
      level: line.match(/\[(WARN|INFO|DEBUG|TRACE|ERROR)\s*\]/i)?.[1]?.toUpperCase(),
      search_type: fields.search_type, source_event_id: fields.id,
    },
    source,
  };
}
function sanitizeQuery(value: unknown, depth = 0): unknown {
  if (depth >= MAX_QUERY_DEPTH) return '[DEPTH_LIMIT]';
  if (Array.isArray(value)) return value.slice(0, 100).map(child => sanitizeQuery(child, depth + 1));
  if (value && typeof value === 'object') {
    const output: Record<string, unknown> = {};
    for (const key of Object.keys(value as Record<string, unknown>).sort().slice(0, MAX_QUERY_KEYS)) {
      const child = (value as Record<string, unknown>)[key];
      if (SENSITIVE_KEYS.test(key)) continue;
      output[key] = sanitizeQuery(child, depth + 1);
    }
    return output;
  }
  return '[REDACTED]';
}
function extractQueryShape(source: unknown, operation: SlowLogOperation, searchType?: string): { summary: string; fingerprint: string } {
  let parsed = source;
  if (typeof source === 'string') {
    try { parsed = JSON.parse(source); } catch { parsed = undefined; }
  }
  if (!parsed || typeof parsed !== 'object') { const context = `${operation}:${searchType || 'unknown'}`; let hash = 2166136261; for (let i = 0; i < context.length; i++) { hash ^= context.charCodeAt(i); hash = Math.imul(hash, 16777619); } return { summary: `${operation} slow log · ${searchType || 'query details unavailable'}`, fingerprint: `no-source-${(hash >>> 0).toString(16)}` }; }
  const operators = new Set<string>();
  const fields = new Set<string>();
  let visitedKeys = 0;
  const walk = (value: unknown, depth = 0) => {
    if (depth >= MAX_QUERY_DEPTH || visitedKeys >= MAX_QUERY_KEYS * MAX_QUERY_DEPTH) return;
    if (Array.isArray(value)) { value.slice(0, 100).forEach(item => walk(item, depth + 1)); return; }
    if (!value || typeof value !== 'object') return;
    for (const [key, child] of Object.entries(value as Record<string, unknown>).slice(0, MAX_QUERY_KEYS)) {
      if (++visitedKeys >= MAX_QUERY_KEYS * MAX_QUERY_DEPTH) break;
      if (QUERY_OPERATORS.has(key)) {
        operators.add(key);
        if (child && typeof child === 'object' && !Array.isArray(child)) {
          const clauses = child as Record<string, unknown>;
          if (key === 'query_string' || key === 'simple_query_string' || key === 'multi_match') {
            const namedFields = clauses.fields;
            if (Array.isArray(namedFields)) namedFields.forEach(field => { if (typeof field === 'string') fields.add(field.replace(/\^[-+]?\d+(?:\.\d+)?$/, '')); });
            if (typeof clauses.default_field === 'string') fields.add(clauses.default_field);
          } else if (key === 'nested') {
            if (typeof clauses.path === 'string') fields.add(clauses.path);
          } else if (key !== 'bool' && key !== 'function_score' && key !== 'script_score') {
            for (const field of Object.keys(clauses)) if (!QUERY_OPERATORS.has(field) && !['query', 'operator', 'type', 'boost', 'minimum_should_match'].includes(field)) fields.add(field);
          }
        }
      }
      walk(child, depth + 1);
    }
  };
  walk(parsed);
  const operatorList = [...operators].sort();
  const fieldList = [...fields].sort();
  const sanitized = JSON.stringify(sanitizeQuery(parsed));
  let hash = 2166136261;
  for (let i = 0; i < sanitized.length; i++) { hash ^= sanitized.charCodeAt(i); hash = Math.imul(hash, 16777619); }
  const summary = [operatorList.slice(0, MAX_SUMMARY_FIELDS).join(' · ') || 'Query DSL', fieldList.length ? `fields: ${fieldList.slice(0, MAX_SUMMARY_FIELDS).join(', ')}` : 'fields unavailable'].join(' · ');
  return { summary, fingerprint: (hash >>> 0).toString(16).padStart(8, '0') };
}
function normalizeJSON(value: Record<string, unknown>): { event?: Omit<SlowLogEvent, 'line' | 'query_summary' | 'query_fingerprint'>; source?: unknown } {
  const message = asString(firstValue(value, ['message', 'event.original']));
  const messageEvent = message ? parsePlainLine(message) : {};
  const nodeName = asString(firstValue(value, ['node.name', 'node_name', 'node', 'host.name', 'host'])) || messageEvent.event?.node_name;
  const nodeID = asString(firstValue(value, ['node.id', 'node_id', 'nodeId']));
  const index = asString(firstValue(value, ['index.name', 'index', 'indices'])) || messageEvent.event?.index;
  const shard = parseShard(firstValue(value, ['shard.id', 'shard', 'shard_id'])) ?? messageEvent.event?.shard;
  const component = firstValue(value, ['log.logger', 'logger', 'component', 'type', 'event.dataset']);
  const searchType = asString(firstValue(value, ['search_type', 'searchType'])) || messageEvent.event?.search_type;
  const operation = operationFrom(component, searchType, message);
  const tookValue = firstValue(value, ['took', 'duration']);
  const took = parseDuration(tookValue, firstValue(value, ['took_millis', 'tookMillis'])) ?? messageEvent.event?.took_ms;
  const eventDuration = firstValue(value, ['event.duration']);
  const tookNanos = firstValue(value, ['took_nanos', 'tookNanos']) ?? eventDuration;
  const tookMS = took ?? (typeof tookNanos === 'number' && Number.isFinite(tookNanos) && tookNanos >= 0 ? tookNanos / 1_000_000 : undefined);
  const source = firstValue(value, ['source', 'query', 'search_source', 'request.source']) ?? messageEvent.source;
  const timestampRaw = firstValue(value, ['@timestamp', 'timestamp', 'time', 'event.created']);
  const timestamp = normalizeTimestamp(timestampRaw) || messageEvent.event?.timestamp;
  const timezoneKnown = timestampRaw !== undefined ? timestampHasExplicitTimezone(timestampRaw) : (messageEvent.event?.timestamp_timezone_known ?? false);
  const looksLikeSlowLog = tookMS !== undefined || source !== undefined || /slowlog|slow_log|slowlog/i.test([component, message].map(asString).join(' '));
  if (!looksLikeSlowLog) return message ? parsePlainLine(message) : {};
  return {
    event: {
      timestamp, timestamp_timezone_known: timezoneKnown, node_name: nodeName, node_id: nodeID, index, shard, operation, took_ms: tookMS,
      level: asString(firstValue(value, ['log.level', 'level']))?.toUpperCase(),
      search_type: searchType,
      source_event_id: asString(firstValue(value, ['event.id', 'source_event_id', 'id', '_id'])) || messageEvent.event?.source_event_id,
    },
    source,
  };
}

export function analyzeSlowLog(text: string, fileName = 'slowlog.log'): SlowLogAnalysis {
  const lines = text.split(/\r?\n/);
  const events: SlowLogEvent[] = [];
  const warnings: string[] = [];
  let unparsedLines = 0;
  let oversizedLines = 0;
  let truncated = false;
  const inputLines = lines.length > MAX_LINES ? lines.slice(0, MAX_LINES) : lines;
  for (let index = 0; index < inputLines.length; index++) {
    const line = inputLines[index].trim();
    if (!line) continue;
    if (line.length > MAX_LINE_CHARS) { unparsedLines++; oversizedLines++; continue; }
    let normalized: ReturnType<typeof normalizeJSON> | ReturnType<typeof parsePlainLine> = {};
    if (line.startsWith('{')) {
      try {
        const value = JSON.parse(line) as Record<string, unknown>;
        if (value && typeof value === 'object' && !Array.isArray(value)) normalized = normalizeJSON(value);
      } catch { normalized = parsePlainLine(line); }
    } else {
      normalized = parsePlainLine(line);
    }
    if (!normalized.event) { unparsedLines++; continue; }
    if (events.length >= MAX_EVENTS) { truncated = true; continue; }
    const query = extractQueryShape(normalized.source, normalized.event.operation, normalized.event.search_type);
    events.push({ line: index + 1, ...normalized.event, query_summary: query.summary, query_fingerprint: query.fingerprint });
  }
  const took = events.map(event => event.took_ms).filter((value): value is number => value !== undefined && Number.isFinite(value));
  const sortedTook = [...took].sort((a, b) => a - b);
  const percentile = (ratio: number) => sortedTook.length ? sortedTook[Math.max(0, Math.ceil(sortedTook.length * ratio) - 1)] : 0;
  const queryMap = new Map<string, SlowLogEvent[]>();
  for (const event of events) {
    const group = queryMap.get(event.query_fingerprint) ?? [];
    group.push(event);
    queryMap.set(event.query_fingerprint, group);
  }
  const queryGroups: SlowLogQueryGroup[] = [...queryMap.entries()].map(([fingerprint, group]) => {
    const values = group.map(event => event.took_ms).filter((value): value is number => value !== undefined);
    const indices = [...new Set(group.map(event => event.index).filter((value): value is string => Boolean(value)))].slice(0, 20);
    const nodes = [...new Set(group.map(event => event.node_name).filter((value): value is string => Boolean(value)))].slice(0, 20);
    const sorted = [...values].sort((a, b) => a - b);
    return {
      fingerprint, query_summary: group[0].query_summary, count: group.length, took_count: values.length,
      average_took_ms: values.length ? values.reduce((sum, value) => sum + value, 0) / values.length : 0,
      max_took_ms: values.reduce((max, value) => Math.max(max, value), 0),
      p95_took_ms: sorted.length ? sorted[Math.max(0, Math.ceil(sorted.length * 0.95) - 1)] : 0,
      last_seen: group.map(event => event.timestamp).filter((value): value is string => Boolean(value)).sort().at(-1),
      indices, nodes,
    };
  }).sort((a, b) => b.count - a.count || b.max_took_ms - a.max_took_ms);
  const timestamps = events.map(event => event.timestamp).filter((value): value is string => Boolean(value)).sort();
  if (!events.length) warnings.push('No recognizable slow-log events found. Check the product log format and confirm slow-log thresholds were enabled.');
  if (events.some(event => !event.timestamp)) warnings.push('Some events have no parseable wall-clock timestamp and cannot be correlated with node telemetry or GC events.');
  if (events.some(event => event.timestamp && !event.timestamp_timezone_known)) warnings.push('Some timestamps have no explicit timezone. They are displayed using the browser local timezone but are not correlated with cluster telemetry or GC events to avoid false time alignment.');
  if (events.some(event => event.took_ms === undefined)) warnings.push('Some events have no parseable took duration; they are retained but excluded from latency statistics.');
  if (unparsedLines > 0) warnings.push('Some non-empty lines were not recognized as slow-log events; see the unparsed line count in the analysis data.');
  if (oversizedLines > 0) warnings.push('Some lines exceeded the 1 MiB per-line limit and were skipped to protect browser memory.');
  if (truncated) warnings.push('Only the first 25,000 slow-log events are retained; later events are omitted to protect browser memory.');
  if (lines.length > MAX_LINES) warnings.push('Input exceeded the 1,000,000-line limit; trailing lines were not parsed.');
  return {
    file_name: fileName, file_size_bytes: new Blob([text]).size, total_lines: lines.length,
    parsed_events: events.length, events, query_groups: queryGroups,
    summary: {
      search_count: events.filter(event => event.operation === 'search').length,
      indexing_count: events.filter(event => event.operation === 'indexing').length,
      unknown_count: events.filter(event => event.operation === 'unknown').length,
      took_count: took.length,
      average_took_ms: took.length ? took.reduce((sum, value) => sum + value, 0) / took.length : 0,
      max_took_ms: took.reduce((max, value) => Math.max(max, value), 0), p95_took_ms: percentile(0.95),
      first_timestamp: timestamps[0], last_timestamp: timestamps.at(-1),
    },
    warnings, unparsed_lines: unparsedLines,
  };
}

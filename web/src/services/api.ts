import i18n from '@/shared/i18n';
import type { PerformanceResponse } from '@/features/performance/types';
import type { DiagnosticReport, DiagnosticRun, DiagnosticRuleConfig, DiagnosticRuleDefinition, DiagnosticIntervention, DiagnosticRootCauseReview, DiagnosticKnowledgeEntry } from '@/features/diagnostics/types';
export type RuntimeProfileSnapshot = { timestamp:string; go_version:string; goroutines:number; gomaxprocs:number; cgo_calls:number; heap_alloc_bytes:number; heap_inuse_bytes:number; heap_sys_bytes:number; stack_inuse_bytes:number; stack_sys_bytes:number; sys_bytes:number; total_alloc_bytes:number; mallocs:number; frees:number; num_gc:number; last_gc_at?:string; gc_cpu_fraction:number; process_cpu_seconds:number; process_rss_bytes:number };
export type RuntimeProfileResponse = { enabled:boolean; snapshot?:RuntimeProfileSnapshot };
export type ServiceHealth = { status:string; version:string };
export type Cluster = { id: number; name: string; endpoint: string; auth_type: string; engine?: string; version?: string; distribution?: string; status?: string };
export type Overview = { name: string; version: string; distribution: string; engine: string; status: string; nodes: number; data_nodes: number; indices: number; shards: number; active_shards: number; relocating_shards: number; initializing_shards: number; unassigned_shards: number; heap_percent: number; disk_percent: number; docs: number; store_bytes: number };
export type DevtoolsEntry = { id:number; cluster_id:number; method:string; path:string; body:string; status_code:number; duration_ms:number; created_at:string };
export type OperationAudit = {id:number;cluster_id:number;method:string;path:string;body:string;response_body?:string;status_code:number;duration_ms:number;outcome:string;error?:string;confirmed:boolean;created_at:string};
export type DiagnosticAlert = {id:number;cluster_id:number;dedupe_key:string;rule_code:string;entity_id?:string;severity:string;title:string;summary:string;state:'pending'|'firing'|'resolved';pending_count:number;first_seen_at:string;last_seen_at:string;fired_at?:string;resolved_at?:string;updated_at:string};
export type DiagnosticAlertEvent = {id:number;alert_id:number;cluster_id:number;dedupe_key:string;transition:string;occurred_at:string;summary:string;severity:string;title:string;entity_id?:string;recommendation?:string;data_quality_status:string;window_start:string;window_end:string};
export type NotificationDelivery = {id:number;event_id:number;cluster_id:number;dedupe_key:string;transition:string;summary:string;severity:string;title:string;entity_id?:string;recommendation?:string;data_quality_status:string;window_start:string;window_end:string;status:string;attempts:number;next_attempt_at:string;last_error?:string;created_at:string;updated_at:string};
export type DiagnosticScheduleConfig = {cluster_id:number;enabled:boolean;interval_seconds:number;updated_at?:string};
export type DevtoolsResult = { status:number; duration_ms:number; body:string };
export type ClusterNode = { id:string; name:string; roles:string[]; heap_percent:number; cpu_percent:number; disk_percent:number; thread_pool_queue:number; thread_pool_active:number; thread_pool_rejected:number; uptime_millis:number };
export type IndexInfo = { name: string; health: string; status: string; primaries: number; replicas: number; docs: number; deleted_docs: number; store_bytes: number; primary_store_bytes: number; field_count: number };
export type ExplorerSummary = { nodes: any[]; recoveries: any[]; cluster_settings: Record<string, unknown>; shard_count: number; unassigned_shards: number; relocating_shards: number; initializing_shards: number; shard_distribution: { node: string; count: number }[] };
export type ExplorerShard = { index: string; shard: string; primary: string; state: string; docs: string; store: string; ip: string; node: string; unassigned_reason: string };
export type DataGridPage<T> = { items:T[]; total:number; page:number; page_size:number; snapshot?:number };
export type ServerGridParams = {pageIndex?:number;pageSize?:number;sorting?:{id:string;direction:'asc'|'desc'}|null;globalFilter?:string;filters?:Record<string,string>;snapshot?:number};
function serverGridSearch(params:ServerGridParams={}):string { const query=new URLSearchParams();query.set('page',String((params.pageIndex??0)+1));query.set('page_size',String(params.pageSize??20));if(params.sorting){query.set('sort',params.sorting.id);query.set('order',params.sorting.direction);}if(params.globalFilter?.trim())query.set('q',params.globalFilter.trim());if(params.snapshot!==undefined)query.set('snapshot',String(params.snapshot));for(const [expression,value] of Object.entries(params.filters??{})){if(!value.trim())continue;const [field,operator]=expression.split('.');if(field&&operator)query.set(`filter.${field}.${operator}`,value.trim());}return query.toString();}
export type ExplorerShardPage = DataGridPage<ExplorerShard>;
export type ExplorerShardParams = { page: number; page_size: number; state?: string; q?: string; sort?: string; order?: 'asc' | 'desc'; filters?: Record<string,string> };
export class ApiError extends Error {
  readonly detail: string;
  constructor(message: string, readonly status?: number) {
    const containsChinese = /[\u4e00-\u9fff]/.test(message);
    const containsLatinWords = /[A-Za-z]{2,}/.test(message);
    const localeMismatch = i18n.language.toLowerCase().startsWith('zh') ? !containsChinese && containsLatinWords : containsChinese;
    super(localeMismatch ? i18n.t('Request failed', { ns: 'common' }) : message);
    this.detail = message;
    this.name = 'ApiError';
  }
}
async function call<T>(url: string, init?: RequestInit): Promise<T> {
  let response: Response;
  try {
    response = await fetch(url, { ...init, headers: { 'Content-Type': 'application/json', ...init?.headers } });
  } catch (error) {
    const message = (error instanceof Error && error.name === 'TimeoutError') ? i18n.t('Inspection timed out. Check cluster availability and retry.', { ns: 'common' }) : (init?.signal?.aborted || (error instanceof Error && error.name === 'AbortError')) ? i18n.t('Request was cancelled', { ns: 'common' }) : i18n.t('Unable to reach the Inspect service. Check that it is running and try again.', { ns: 'common' });
    throw new ApiError(message);
  }
  const body = await response.json().catch(() => ({}));
  if (!response.ok) throw new ApiError(body.error || `HTTP ${response.status}`, response.status);
  return body as T;
}
export const api = {
  runtimeProfile: () => call<RuntimeProfileResponse>('/api/runtime/profile'),
  health: () => call<ServiceHealth>('/api/health'),
  settings: () => call<{proxy_configured:boolean;proxy_display_url:string}>('/api/settings'),
  saveSettings: (proxy_url:string) => call<{proxy_configured:boolean;proxy_display_url:string}>('/api/settings',{method:'PUT',body:JSON.stringify({proxy_url})}),
  webhookSettings: () => call<{configured:boolean}>('/api/notifications/webhook'),
  saveWebhook: (url:string) => call<{configured:boolean}>('/api/notifications/webhook',{method:'PUT',body:JSON.stringify({url})}),
  testWebhook: () => call<{sent:boolean}>('/api/notifications/webhook/test',{method:'POST'}),
  clusters: () => call<Cluster[]>('/api/clusters'),
  createCluster: (data: Record<string, unknown>) => call<Cluster>('/api/clusters', { method: 'POST', body: JSON.stringify(data) }),
  deleteCluster: (id: number) => call(`/api/clusters/${id}`, { method: 'DELETE' }),
  testCluster: (data: Record<string, unknown>) => call<{ version: string; distribution: string; engine: string; cluster_name: string; status: string }>('/api/clusters/test', { method: 'POST', body: JSON.stringify(data) }),
  overview: (id: number, signal?: AbortSignal) => call<Overview>(`/api/clusters/${id}/overview`, {signal}),
  indices: (id: number, signal?: AbortSignal) => call<IndexInfo[]>(`/api/clusters/${id}/indices`, {signal}),
  nodes: (id: number, signal?: AbortSignal) => call<ClusterNode[]>(`/api/clusters/${id}/nodes`, {signal}),
  explorer: (id: number, signal?: AbortSignal) => call<any>(`/api/clusters/${id}/explorer`, {signal}),
  explorerSummary: (id: number, refresh = false) => call<ExplorerSummary>(`/api/clusters/${id}/explorer/summary${refresh ? '?refresh=true' : ''}`),
  explorerShards: (id: number, params: ExplorerShardParams, signal?: AbortSignal) => { const query = new URLSearchParams(); for (const [key, value] of Object.entries(params)) if (key !== 'filters' && value !== undefined && value !== '') query.set(key, String(value)); for (const [expression,value] of Object.entries(params.filters ?? {})) { const [field,operator]=expression.split('.'); if (field&&operator&&value) query.set(`filter.${field}.${operator}`,value); } return call<ExplorerShardPage>(`/api/clusters/${id}/explorer/shards?${query.toString()}`, { signal }); },
  indexDetail: (id: number, name: string) => call<any>(`/api/clusters/${id}/index-detail?name=${encodeURIComponent(name)}`),
  performance: (id: number, range: string, signal?: AbortSignal) => call<PerformanceResponse>(`/api/clusters/${id}/performance?range=${encodeURIComponent(range)}`, {signal}),
  collectPerformance: (id: number) => call<PerformanceResponse>(`/api/clusters/${id}/performance/collect`, { method: 'POST' }),
  diagnostics: (id: number) => call<DiagnosticReport>(`/api/clusters/${id}/diagnostics`),
  diagnosticSchedule: (id:number) => call<DiagnosticScheduleConfig>(`/api/clusters/${id}/diagnostics/schedule`),
  saveDiagnosticSchedule: (id:number,config:DiagnosticScheduleConfig) => call<DiagnosticScheduleConfig>(`/api/clusters/${id}/diagnostics/schedule`,{method:'PUT',body:JSON.stringify(config)}),
  diagnosticAlerts: (id:number, params:ServerGridParams={}, signal?:AbortSignal) => call<DataGridPage<DiagnosticAlert>>(`/api/clusters/${id}/alerts?${serverGridSearch({pageSize:50,...params})}`, {signal}),
  diagnosticAlertEvents: (id:number, params:ServerGridParams={}, signal?:AbortSignal) => call<DataGridPage<DiagnosticAlertEvent>>(`/api/clusters/${id}/alerts/events?${serverGridSearch({pageSize:50,...params})}`, {signal}),
  notificationHistory: (id:number, params:ServerGridParams={}, signal?:AbortSignal) => call<DataGridPage<NotificationDelivery>>(`/api/clusters/${id}/alerts/notifications?${serverGridSearch({pageSize:50,...params})}`, {signal}),
  diagnosticHistory: (id: number, params:ServerGridParams={}, signal?: AbortSignal) => call<DataGridPage<DiagnosticRun>>(`/api/clusters/${id}/diagnostics/history?${serverGridSearch({pageSize:50,...params})}`, {signal}),
  clearDiagnosticHistory: (id: number) => call<{cleared:boolean}>(`/api/clusters/${id}/diagnostics/history`, {method:'DELETE'}),
  diagnosticRun: (id: number, runId: number) => call<DiagnosticRun>(`/api/clusters/${id}/diagnostics/history/${runId}`),
  diagnosticInterventions: (id: number, params:ServerGridParams={}, signal?: AbortSignal) => call<DataGridPage<DiagnosticIntervention>>(`/api/clusters/${id}/diagnostics/interventions?${serverGridSearch({pageSize:50,...params})}`, {signal}),
  recordDiagnosticIntervention: (id: number, event: DiagnosticIntervention) => call<DiagnosticIntervention>(`/api/clusters/${id}/diagnostics/interventions`, { method: 'POST', body: JSON.stringify(event) }),
  diagnosticRootCauseReviews: (id: number, params:ServerGridParams={}, signal?:AbortSignal) => call<DataGridPage<DiagnosticRootCauseReview>>(`/api/clusters/${id}/diagnostics/root-causes/reviews?${serverGridSearch({pageSize:50,...params})}`, {signal}),
  reviewDiagnosticRootCause: (id: number, review: Pick<DiagnosticRootCauseReview, 'root_cause_id' | 'outcome' | 'notes'>) => call<DiagnosticRootCauseReview>(`/api/clusters/${id}/diagnostics/root-causes/reviews`, { method: 'POST', body: JSON.stringify(review) }),
  diagnosticKnowledgeBase: () => call<DiagnosticKnowledgeEntry[]>(`/api/diagnostics/knowledge-base`),
  diagnosticRuleCatalog: (id: number) => call<DiagnosticRuleDefinition[]>(`/api/clusters/${id}/diagnostics/rules/catalog`),
  diagnosticRules: (id: number) => call<DiagnosticRuleConfig>(`/api/clusters/${id}/diagnostics/rules`),
  saveDiagnosticRules: (id: number, config: DiagnosticRuleConfig) => call<DiagnosticRuleConfig>(`/api/clusters/${id}/diagnostics/rules`, { method: 'PUT', body: JSON.stringify(config) }),
  inspect: (id: number) => call<any>(`/api/clusters/${id}/inspections`, { method: 'POST', signal: AbortSignal.timeout(35_000) }),
  history: (id: number, signal?: AbortSignal, params:ServerGridParams={}) => call<DataGridPage<any>>(`/api/clusters/${id}/inspections?${serverGridSearch(params)}`, {signal}),
  devtools: (id:number, data:{method:string;path:string;body:string;confirmed?:boolean}) => call<DevtoolsResult>(`/api/clusters/${id}/devtools`,{method:'POST',body:JSON.stringify(data)}),
  devtoolsHistory: (id:number, params:ServerGridParams={}, signal?:AbortSignal) => call<DataGridPage<DevtoolsEntry>>(`/api/clusters/${id}/devtools/history?${serverGridSearch(params)}`, {signal}),
  operationMode: (id:number, signal?:AbortSignal) => call<{enabled:boolean;expires_at:string}>(`/api/clusters/${id}/devtools/mode`, {signal}),
  enableOperationMode: (id:number) => call<{enabled:boolean;expires_at:string}>(`/api/clusters/${id}/devtools/mode`,{method:'POST',body:JSON.stringify({confirm:true})}),
  disableOperationMode: (id:number) => call(`/api/clusters/${id}/devtools/mode`,{method:'DELETE'}),
  operationAudit: (id:number, params:ServerGridParams={}, signal?:AbortSignal) => call<DataGridPage<OperationAudit>>(`/api/clusters/${id}/devtools/audit?${serverGridSearch(params)}`, {signal}),
};

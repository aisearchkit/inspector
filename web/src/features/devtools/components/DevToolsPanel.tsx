import { useTranslation } from 'react-i18next';
import React, { useEffect, useState } from 'react';
import { formatTime, formatDateTime } from '@/shared/lib/format';
import '@/shared/i18n/features';
import i18n from '@/shared/i18n';
import { ConfirmDialog } from '@/components/ui/confirm-dialog';
import { toast } from '@/components/ui/toast';
import { ShieldCheck, Copy, Play, RotateCcw, Braces, ClipboardCopy, Maximize2, Minimize2, History, ScrollText } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { devtoolsService } from '../services/devtools';
import { DataTable } from '@/components/ui/data-table';
import { ConsoleEditor } from './ConsoleEditor';
import { api } from '@/services/api';
const t = (key: string, options?: Record<string, unknown>) => i18n.t(key, { ns: 'features', ...(options ?? {}) });

const DEVTOOLS_SNIPPETS = [
 {label:"Cluster health",method:'GET',path:'/_cluster/health',body:'',hint:"查看集群健康状态、节点数和分片分配情况。"},
 {label:"Node stats",method:'GET',path:'/_nodes/stats/jvm,os,process,fs',body:'',hint:"查看 JVM、CPU、进程和磁盘指标。"},
 {label:"Hot threads",method:'GET',path:'/_nodes/hot_threads?threads=10&interval=500ms',body:'',hint:"采集热点线程，定位 CPU 或线程执行热点。"},
 {label:"Shard allocation",method:'GET',path:'/_cat/shards?v=true&bytes=gb',body:'',hint:"查看分片分布、状态和所在节点。"},
 {label:"Largest indices",method:'GET',path:'/_cat/indices?v=true&bytes=gb&s=store.size:desc',body:'',hint:"按存储空间查看最大的索引。"},
 {label:"Search",method:'POST',path:'/logs-*/_search',body:JSON.stringify({size:10,query:{match_all:{}}},null,2),hint:"只读搜索示例。将 logs-* 替换成实际索引或别名。"},
 {label:"Slow queries",method:'POST',path:'/logs-*/_search',body:JSON.stringify({size:0,aggs:{slow_terms:{terms:{field:'service.name.keyword',size:10}}}},null,2),hint:"聚合分析示例，请按实际 mapping 调整字段。"},
 {label:"Field capabilities",method:'GET',path:'/logs-*/_field_caps?fields=*&include_unmapped=true',body:'',hint:"查看跨索引字段类型兼容情况。"},
 {label:"Index segments",method:'GET',path:'/_cat/segments?v=true&bytes=gb',body:'',hint:"观察 segment 数量和大小，辅助分析小 segment 问题。"},
];
function describeDevtoolsPath(path:string,method:string) {
 const p=path.toLowerCase();
 if(p.includes('_cluster/health')) return t("集群健康检查：查看 green / yellow / red 状态、节点数量及未分配分片。");
 if(p.includes('_cluster/allocation/explain')) return t("分片分配诊断：解释指定分片为何无法分配，可配合 POST 请求提交 shard、index 和 primary 参数。");
 if(p.includes('_nodes/hot_threads')) return t("热点线程采样：定位 CPU 密集型线程、长时间运行的线程和线程栈热点。");
 if(p.includes('_nodes/stats')) return t("节点运行指标：查看 JVM、GC、CPU、文件系统、线程池等资源指标。");
 if(p.includes('_cat/shards')) return t("分片清单：重点观察 UNASSIGNED、INITIALIZING、RELOCATING 状态，以及分片在节点间的分布。");
 if(p.includes('_cat/indices')) return t("索引清单：结合 docs.deleted、store.size、pri.store.size 识别索引膨胀和碎片整理候选。");
 if(p.endsWith('_search')) return t("只读搜索：支持 query、aggs、sort、track_total_hits、profile 等 Search API 参数。");
 if(p.endsWith('_count')) return t("文档计数：只返回匹配文档数量，适合验证过滤条件和查询范围。");
 if(p.includes('_field_caps')) return t("字段能力检查：排查跨索引同名字段类型冲突，特别适用于 data stream 和索引别名。");
 if(p.includes('_analyze')) return t("分词分析：使用指定 analyzer / tokenizer 检查文本分词结果。");
 if(p.includes('_segments')) return t("Segment 检查：观察 segment 数量、大小和内存占用，辅助判断小 segment 与 merge 压力。");
 return method==='POST'?t("POST 仅开放白名单中的只读查询与分析 API。请求 Body 必须是合法 JSON。"):t("GET 请求用于读取集群状态、节点、索引和分片信息。可输入 API 路径或选择下方示例。");
}
export type ConsoleRequest = { method: string; path: string; body: string };
export function parseConsoleRequest(value: string): ConsoleRequest | null {
 const lines = value.split(/\r?\n/);
 const start = lines.findIndex(line => /^\s*(GET|POST|PUT|PATCH|DELETE|HEAD)\s+/i.test(line));
 if (start < 0) return null;
 const match = lines[start].match(/^\s*(GET|POST|PUT|PATCH|DELETE|HEAD)\s+(.+?)\s*$/i);
 if (!match) return null;
 return { method: match[1].toUpperCase(), path: match[2], body: lines.slice(start + 1).join('\n').trim() };
}

export function buildConsoleCurl(request: ConsoleRequest, endpoint = 'https://<elasticsearch-host>:9200', authType = ''): string {
 const base = (() => { try { const url = new URL(endpoint); url.username = ''; url.password = ''; url.search = ''; url.hash = ''; return url.toString().replace(/\/+$/, ''); } catch { return 'https://<elasticsearch-host>:9200'; } })();
 const target = `${base}${request.path.startsWith('/') ? request.path : `/${request.path}`}`;
 const quote = (value: string) => "'" + value.replace(/'/g, "'\\''") + "'";
 const auth = authType === 'basic' ? ["  -u '<username>:<password>'"] : authType === 'api_key' ? ["  -H 'Authorization: ApiKey <base64-api-key>'"] : authType === 'bearer' ? ["  -H 'Authorization: Bearer <token>'"] : [];
 return [`curl -X ${request.method.toUpperCase()} ${quote(target)}`, ...auth, `  -H 'Content-Type: application/json'`, ...(request.body.trim() ? [`  --data-raw ${quote(request.body.trim())}`] : [])].join(' ' + String.fromCharCode(92) + '\n');
}

export function isMutatingDevtoolsRequest(method: string, path: string): boolean {
 const normalizedMethod = method.toUpperCase();
 const normalizedPath = path.toLowerCase();
 return normalizedMethod !== 'GET' && !(normalizedMethod === 'POST' && ['/_search','/_count','/_msearch','/_field_caps','/_validate/query','/_analyze','/_terms_enum','/_rank_eval','/_search_shards','/_cluster/allocation/explain'].some(suffix => normalizedPath.endsWith(suffix)));
}
const Panel = ({ title, children, extra, className = '' }: { title: string; children: React.ReactNode; extra?: React.ReactNode; className?: string }) => <section className={`rounded-xl border bg-card p-4 shadow-sm ${className}`}><header className="mb-3 flex flex-wrap items-center justify-between gap-2"><h2 className="font-semibold">{title}</h2>{extra}</header>{children}</section>;


export function DevToolsPanel({clusterId}:{clusterId:number}) {
  const { t } = useTranslation('features');
 const [method,setMethod]=useState('GET'); const [path,setPath]=useState('/_cluster/health'); const [body,setBody]=useState(''); const [clusterEndpoint,setClusterEndpoint]=useState(''); const [clusterAuthType,setClusterAuthType]=useState('');
 const [requestText,setRequestText]=useState('GET /_cluster/health'); const [indexNames,setIndexNames]=useState<string[]>([]);
 const [result,setResult]=useState<any>(); const [busy,setBusy]=useState(false); const [history,setHistory]=useState<any[]>([]); const [audit,setAudit]=useState<any[]>([]); const [isFullscreen,setIsFullscreen]=useState(false); const [historyOpen,setHistoryOpen]=useState(false); const [auditOpen,setAuditOpen]=useState(false); const [operationMode,setOperationMode]=useState(false); const [modeExpiry,setModeExpiry]=useState(''); const [hint,setHint]=useState(t("选择一个 API 示例，或输入 API 路径。"));
 const [editorActions,setEditorActions]=useState<{format:()=>void}>();
 const [confirmKind,setConfirmKind]=useState<'mutation'|'enable'|null>(null); const [pendingRequest,setPendingRequest]=useState<ConsoleRequest>({method:'GET',path:'/_cluster/health',body:''});
 const loadHistory=()=>devtoolsService.history(clusterId).then(setHistory).catch((e:any)=>toast.error(e.message)); const loadAudit=()=>devtoolsService.audit(clusterId).then(setAudit).catch((e:any)=>toast.error(e.message)); const loadMode=()=>devtoolsService.mode(clusterId).then(v=>{setOperationMode(v.enabled);setModeExpiry(v.expires_at)}).catch(()=>{});
 useEffect(()=>{setResult(undefined);loadHistory();loadAudit();loadMode();api.indices(clusterId).then(items=>setIndexNames(items.map(item=>item.name))).catch(()=>setIndexNames([]));api.clusters().then(items=>{const cluster=items.find(item=>item.id===clusterId);setClusterEndpoint(cluster?.endpoint||'');setClusterAuthType(cluster?.auth_type||'');}).catch(()=>{setClusterEndpoint('');setClusterAuthType('');});},[clusterId]);
 useEffect(()=>{if(!isFullscreen)return;const onKeyDown=(event:KeyboardEvent)=>{if(event.key==='Escape'){setIsFullscreen(false);setHistoryOpen(false);setAuditOpen(false);}};window.addEventListener('keydown',onKeyDown);return()=>window.removeEventListener('keydown',onKeyDown);},[isFullscreen]);

 const choose=(v:string)=>{const s=DEVTOOLS_SNIPPETS.find(x=>x.path===v);if(s){const next=`${s.method} ${s.path}${s.body?`\n${s.body}`:''}`;setRequestText(next);setMethod(s.method);setPath(s.path);setBody(s.body);setHint(t(s.hint));}};
 const changeRequest=(value:string)=>{setRequestText(value);const lines=value.split(/\r?\n/);const first=lines.find(line=>/^\s*(GET|POST|PUT|PATCH|DELETE|HEAD)\s+/i.test(line))??'';const match=first.match(/^\s*(GET|POST|PUT|PATCH|DELETE|HEAD)\s+(.+?)\s*$/i);if(match){setMethod(match[1].toUpperCase());setPath(match[2]);const start=lines.indexOf(first);setBody(lines.slice(start+1).join('\n').trim());setHint(describeDevtoolsPath(match[2],match[1].toUpperCase()));}};
 const execute=async(confirmed=false,request:ConsoleRequest={method,path,body})=>{if(!request.path.trim())return;setPendingRequest(request);setBusy(true);setResult(undefined);const mutating=isMutatingDevtoolsRequest(request.method,request.path);try{const r=await devtoolsService.execute(clusterId,{...request,confirmed});let parsed:any;try{parsed=JSON.parse(r.body)}catch{parsed=r.body};setResult({...r,parsed});loadHistory();if(mutating)loadAudit();}catch(e:any){setResult({error:e.message});loadHistory();if(mutating)loadAudit();}finally{setBusy(false);}};
 const run=(source=requestText)=>{const request=parseConsoleRequest(source);if(!request){toast.error(t("Enter a valid Console request line"));return;}if(isMutatingDevtoolsRequest(request.method,request.path)){setPendingRequest(request);if(!operationMode){toast.error(t("Operation mode is disabled. Enable it before running a mutating request."));return;}setConfirmKind('mutation');return;}execute(false,request);};
 const confirm=async()=>{const kind=confirmKind;setConfirmKind(null);if(kind==='mutation')await execute(true,pendingRequest);if(kind==='enable'){try{await devtoolsService.enableMode(clusterId);loadMode();toast.warning(t("Operation mode enabled for 15 minutes"));}catch(error){toast.error(error instanceof Error?error.message:t("Could not enable operation mode"));}}};
 const enableMode=()=>setConfirmKind('enable');
 const disableMode=async()=>{try{await devtoolsService.disableMode(clusterId);setOperationMode(false);toast.success(t("Operation mode disabled"));}catch(error){toast.error(error instanceof Error?error.message:t("Could not disable operation mode"));}};
 const restore=(r:any)=>{const next=`${r.method} ${r.path}${r.body?`\n${r.body}`:''}`;setRequestText(next);setMethod(r.method);setPath(r.path);setBody(r.body);setHint(t("已从历史记录恢复请求。"));setHistoryOpen(false);};
 const copyCurl=async()=>{const request=parseConsoleRequest(requestText);if(!request){toast.error(t("Enter a valid Console request line"));return;}try{await navigator.clipboard.writeText(buildConsoleCurl(request,clusterEndpoint||undefined,clusterAuthType));toast.success(t("cURL copied"));}catch{toast.error(t("Clipboard access is unavailable"));}};
 const copyResponse=async()=>{const value=typeof result?.parsed==='string'?result.parsed:JSON.stringify(result?.parsed,null,2);try{await navigator.clipboard.writeText(value);toast.success(t("Response copied"));}catch{toast.error(t("Clipboard access is unavailable"));}};
 return <div className={`devtools-layout${isFullscreen?' is-fullscreen':''}`}>
  <Panel className="devtools-console-panel" title={t("Console")} extra={<div className="devtools-panel-tools"><details className="devtools-floating-menu" open={historyOpen} onToggle={event=>setHistoryOpen((event.currentTarget as HTMLDetailsElement).open)}><summary aria-label={t("Recent requests")} title={t("Recent requests")}><History size={15}/><span>{t("Recent requests")}</span><small>{history.length}</small></summary><div className="devtools-floating-popover devtools-history-popover"><header><strong>{t("Recent requests")}</strong><span>{t("Saved in SQLite · last 100")}</span></header><DataTable columns={[t("Method"),t("API path"),t("Status"),t("Time"),'']} empty={t("No request history yet")} rows={history.map(item=>[<span className="font-mono">{item.method}</span>,<code>{item.path}</code>,item.status_code||'—',`${item.duration_ms} ms`,<Button size="sm" variant="ghost" onClick={()=>restore(item)}><RotateCcw size={13}/>{t("Load")}</Button>])}/></div></details><details className="devtools-floating-menu" open={auditOpen} onToggle={event=>setAuditOpen((event.currentTarget as HTMLDetailsElement).open)}><summary aria-label={t("Operation audit log")} title={t("Operation audit log")}><ScrollText size={15}/><span>{t("Audit log")}</span><small>{audit.length}</small></summary><div className="devtools-floating-popover devtools-audit-popover"><header><strong>{t("Operation audit log")}</strong><span>{t("SQLite · last 200 operations")}</span></header><DataTable columns={[t("Time"),t("Request"),t("Status"),t("Outcome"),t("Confirmed"),t("Details")]} empty={t("No operation attempts recorded")} rows={audit.map(item=>[formatDateTime(new Date(item.created_at)),<code>{item.method} {item.path}</code>,item.status_code||'—',<span className="text-xs">{item.outcome}</span>,item.confirmed?t("Yes"):t("No"),item.error||'—'])}/></div></details><Button size="icon" variant="ghost" onClick={()=>setIsFullscreen(value=>!value)} aria-label={isFullscreen?t("Exit fullscreen"):t("Fullscreen")} title={isFullscreen?t("Exit fullscreen"):t("Fullscreen")}><>{isFullscreen?<Minimize2 size={16}/>:<Maximize2 size={16}/>}</></Button><span className={`rounded-full px-2 py-1 text-xs ${operationMode?'bg-red-500/10 text-red-600':'bg-blue-500/10 text-blue-600'}`}>{operationMode?t("Operation mode"):t("Guided mode")}</span>{operationMode?<><span className="text-xs text-muted-foreground">{t("Expires")} {modeExpiry?formatTime(new Date(modeExpiry)):t("soon")}</span><Button variant="destructive" size="sm" onClick={disableMode}>{t("Disable operations")}</Button></>:<Button variant="destructive" size="sm" onClick={enableMode}>{t("Enable operation mode")}</Button>}</div>}>
   <div className="devtools-hint my-2 flex items-start gap-2 text-xs text-muted-foreground"><ShieldCheck size={14}/><span>{hint}</span></div>
   <div className="devtools-request-editor"><ConsoleEditor value={requestText} onChange={changeRequest} onRun={run} indices={indexNames} height={isFullscreen?'calc(100vh - 330px)':'420px'} onReady={setEditorActions}/><div className="devtools-request-actions" role="toolbar" aria-label={t("Request actions")}><Button className="devtools-run-button" onClick={()=>run()} disabled={busy} aria-label={busy?t("Running…"):t("Run request")} title={t("Run request")}><Play size={13} fill="currentColor"/><span>{busy?t("Running…"):t("Run")}</span></Button><details className="devtools-request-menu"><summary aria-label={t("Request tools")} title={t("Request tools")}><Braces size={14}/></summary><div className="devtools-request-menu-popover"><button type="button" onClick={()=>editorActions?.format()}><Braces size={14}/>{t("Format JSON")}</button><button type="button" onClick={copyCurl}><ClipboardCopy size={14}/>{t("Copy as cURL")}</button></div></details></div></div>
   <div className="devtools-examples my-2 flex flex-wrap items-center gap-1"><span className="mr-1 text-xs text-muted-foreground">{t("Examples")}</span>{DEVTOOLS_SNIPPETS.map(item=><Button key={item.label} variant="ghost" size="sm" onClick={()=>choose(item.path)}>{t(item.label)}</Button>)}</div>
   <details className="devtools-safety-note"><summary>{t("Guided safety policy")}</summary><p>{t("GET and allowlisted read-only POST requests run directly. Other methods and mutating POST APIs require operation mode plus a separate confirmation for every request. Every operation attempt is recorded in the audit log.")}</p></details>
  </Panel>
  <Panel className="devtools-response-panel" title={t("Response")} extra={result?.status&&<div className="flex items-center gap-2"><span className={`rounded-full px-2 py-1 text-xs ${result.status>=200&&result.status<300?'bg-emerald-500/10 text-emerald-600':'bg-red-500/10 text-red-600'}`}>{result.status}</span><span className="text-xs text-muted-foreground">{result.duration_ms} ms</span></div>}>
   {busy?<p className="devtools-empty p-8 text-center text-sm text-muted-foreground">{t("Running request…")}</p>:result?<div className="devtools-response-content"><div className="devtools-response-meta"><div className="min-w-0"><div className="font-mono text-xs font-semibold">{pendingRequest.method} {pendingRequest.path}</div><div className="text-[11px] text-muted-foreground">{t("Response body")} · {result.duration_ms} ms</div></div></div><Button className="devtools-copy-response" variant="ghost" size="icon" onClick={copyResponse} aria-label={t("Copy response")} title={t("Copy response")}><Copy size={15}/></Button><pre className="devtools-response rounded-md bg-muted/50 p-3 text-xs">{result.error||(typeof result.parsed==='string'?result.parsed:JSON.stringify(result.parsed,null,2))}</pre></div>:<p className="p-8 text-center text-sm text-muted-foreground">{t("Run a request to inspect the response")}</p>}
  </Panel>
  <ConfirmDialog open={!!confirmKind} onOpenChange={open=>{if(!open)setConfirmKind(null);}} title={confirmKind==='enable'?t("Enable operation mode?"):t("Confirm cluster operation")} description={confirmKind==='enable'?t("You are enabling write access in DevTools. Mutating requests require a separate confirmation each time. All attempts and results are recorded in the audit log. The mode expires automatically after 15 minutes and can be disabled at any time."):t("This request may modify or delete cluster data. The request, body, result, timestamp and confirmation will be written to the SQLite audit log.")} confirmLabel={confirmKind==='enable'?t("Enable for 15 minutes"):t("I understand, execute")} cancelLabel={t("Cancel")} onConfirm={confirm} destructive={confirmKind==='mutation'}>{confirmKind==='mutation'&&<div className="space-y-2"><p className="font-mono text-sm font-semibold">{pendingRequest.method} {pendingRequest.path}</p><pre className="operation-preview max-h-48 overflow-auto rounded-lg border bg-muted/60 p-3 text-xs">{pendingRequest.body||'(empty request body)'}</pre><p className="text-sm text-muted-foreground">{t("Only proceed if you have reviewed the target cluster and request.")}</p></div>}</ConfirmDialog>
 </div>;
}

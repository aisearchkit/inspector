import { useTranslation } from 'react-i18next';
import React, { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { formatTime, formatDateTime } from '@/shared/lib/format';
import '@/shared/i18n/features';
import i18n from '@/shared/i18n';
import { ConfirmDialog } from '@/components/ui/confirm-dialog';
import { toast } from '@/components/ui/toast';
import { ShieldCheck, Copy, Download, Play, RotateCcw, Braces, ClipboardCopy, Maximize2, Minimize2, History, ScrollText, X, ChevronDown, Globe, Power, PowerOff } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { devtoolsService, devToolsQueryKeys } from '../services/devtools';
import { useDevToolsAudit, useDevToolsHistory, useDevToolsMode } from '../hooks/useDevToolsData';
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
function JsonHighlighted({ value }: { value: string }) {
 const tokens = value.split(/("(?:\\.|[^"\\])*"(?=\s*:)|"(?:\\.|[^"\\])*"|-?\b\d+(?:\.\d+)?(?:[eE][+-]?\d+)?\b|\b(?:true|false|null)\b)/g);
 return <code>{tokens.map((token,index)=>{
  let kind='';
  if (/^"/.test(token)) kind=/^"(?:\\.|[^"\\])*"$/.test(token)&&tokens[index+1]?.trimStart().startsWith(':')?'key':'string';
  else if (/^-?\d/.test(token)) kind='number';
  else if (/^(true|false)$/.test(token)) kind='boolean';
  else if (token==='null') kind='null';
  return <span key={index} className={kind?`json-${kind}`:undefined}>{token}</span>;
 })}</code>;
}
function requestMethodClass(method:string) { return `devtools-method method-${method.toLowerCase()}`; }
export type ConsoleRequest = { method: string; path: string; body: string };
export function parseConsoleRequest(value: string): ConsoleRequest | null {
 const lines = value.split(/\r?\n/);
 const start = lines.findIndex(line => /^\s*(GET|POST|PUT|PATCH|DELETE|HEAD)\s+/i.test(line));
 if (start < 0) return null;
 const match = lines[start].match(/^\s*(GET|POST|PUT|PATCH|DELETE|HEAD)\s+(.+?)\s*$/i);
 if (!match) return null;
 return { method: match[1].toUpperCase(), path: match[2], body: lines.slice(start + 1).join('\n').trim() };
}

export function buildConsoleCurl(request: ConsoleRequest, endpoint = 'https://<elasticsearch-host>:9200', authType = '', proxyEndpoint = ''): string {
 const base = (() => { try { const url = new URL(endpoint); url.username = ''; url.password = ''; url.search = ''; url.hash = ''; return url.toString().replace(/\/+$/, ''); } catch { return 'https://<elasticsearch-host>:9200'; } })();
 const target = `${base}${request.path.startsWith('/') ? request.path : `/${request.path}`}`;
 const quote = (value: string) => "'" + value.replace(/'/g, "'\\''") + "'";
 const proxy = (() => { if (!proxyEndpoint) return []; try { const url = new URL(proxyEndpoint); if (!['http:','https:','socks5:','socks5h:'].includes(url.protocol)) return []; url.username=''; url.password=''; url.search=''; url.hash=''; return [`  --proxy ${quote(url.toString().replace(/\/$/,''))}`]; } catch { return []; } })();
 const auth = authType === 'basic' ? ["  -u '<username>:<password>'"] : authType === 'api_key' ? ["  -H 'Authorization: ApiKey <base64-api-key>'"] : authType === 'bearer' ? ["  -H 'Authorization: Bearer <token>'"] : [];
 return [`curl -X ${request.method.toUpperCase()} ${quote(target)}`, ...proxy, ...auth, `  -H 'Content-Type: application/json'`, ...(request.body.trim() ? [`  --data-raw ${quote(request.body.trim())}`] : [])].join(' ' + String.fromCharCode(92) + '\n');
}

export function isMutatingDevtoolsRequest(method: string, path: string): boolean {
 const normalizedMethod = method.toUpperCase();
 const normalizedPath = path.toLowerCase();
 return normalizedMethod !== 'GET' && !(normalizedMethod === 'POST' && ['/_search','/_count','/_msearch','/_field_caps','/_validate/query','/_analyze','/_terms_enum','/_rank_eval','/_search_shards','/_cluster/allocation/explain'].some(suffix => normalizedPath.endsWith(suffix)));
}
const Panel = ({ title, children, extra, className = '' }: { title: string; children: React.ReactNode; extra?: React.ReactNode; className?: string }) => <section className={`rounded-xl border bg-card p-4 shadow-sm ${className}`}><header className="mb-3 flex flex-wrap items-center justify-between gap-2"><h2 className="font-semibold">{title}</h2>{extra}</header>{children}</section>;


export function DevToolsPanel({clusterId}:{clusterId:number}) {
  const { t } = useTranslation('features');
 const [requestText,setRequestText]=useState('GET /_cluster/health');
 const [result,setResult]=useState<any>(); const [busy,setBusy]=useState(false); const [isFullscreen,setIsFullscreen]=useState(false); const [inspectorTab,setInspectorTab]=useState<'history'|'audit'|null>(null); const [copyState,setCopyState]=useState(false); const [hint,setHint]=useState(t("选择一个 API 示例，或输入 API 路径。"));
 const [editorActions,setEditorActions]=useState<{format:()=>void}>(); const [selectedAuditId,setSelectedAuditId]=useState<number|null>(null); const [historyPage,setHistoryPage]=useState(0); const [auditPage,setAuditPage]=useState(0); const [historySearch,setHistorySearch]=useState(''); const [auditSearch,setAuditSearch]=useState(''); const [historySort,setHistorySort]=useState('created_at'); const [auditSort,setAuditSort]=useState('created_at'); const [historyOrder,setHistoryOrder]=useState<'asc'|'desc'>('desc'); const [auditOrder,setAuditOrder]=useState<'asc'|'desc'>('desc'); const [historySnapshotState,setHistorySnapshotState]=useState<{fingerprint:string;snapshot:number}|null>(null); const [auditSnapshotState,setAuditSnapshotState]=useState<{fingerprint:string;snapshot:number}|null>(null);
 const [confirmKind,setConfirmKind]=useState<'mutation'|'enable'|null>(null); const [pendingRequest,setPendingRequest]=useState<ConsoleRequest>({method:'GET',path:'/_cluster/health',body:''});
 const queryClient=useQueryClient();
 const historyFingerprint=JSON.stringify([historySearch,historySort,historyOrder]); const auditFingerprint=JSON.stringify([auditSearch,auditSort,auditOrder]); const historySnapshot=historySnapshotState?.fingerprint===historyFingerprint?historySnapshotState.snapshot:undefined; const auditSnapshot=auditSnapshotState?.fingerprint===auditFingerprint?auditSnapshotState.snapshot:undefined;
 const historyQuery=useDevToolsHistory(clusterId,{pageIndex:historyPage,pageSize:20,sorting:{id:historySort,direction:historyOrder},globalFilter:historySearch,snapshot:historySnapshot}); const auditQuery=useDevToolsAudit(clusterId,{pageIndex:auditPage,pageSize:20,sorting:{id:auditSort,direction:auditOrder},globalFilter:auditSearch,snapshot:auditSnapshot}); const modeQuery=useDevToolsMode(clusterId);
 const indicesQuery=useQuery({queryKey:['cluster',clusterId,'indices'],queryFn:({signal})=>api.indices(clusterId,signal),enabled:!!clusterId});
 const clustersQuery=useQuery({queryKey:['clusters'],queryFn:api.clusters});
 const proxySettingsQuery=useQuery({queryKey:['settings'],queryFn:api.settings});
 const proxyConfigured=proxySettingsQuery.data?.proxy_configured??false;
 const proxyDisplayURL=proxySettingsQuery.data?.proxy_display_url??'';
 const history=historyQuery.data?.items??[]; const audit=auditQuery.data?.items??[]; const operationMode=modeQuery.data?.enabled??false; const modeExpiry=modeQuery.data?.expires_at??'';
 const indexNames=(indicesQuery.data??[]).map(item=>item.name); const cluster=clustersQuery.data?.find(item=>item.id===clusterId); const clusterEndpoint=cluster?.endpoint??''; const clusterAuthType=cluster?.auth_type??'';
 useEffect(()=>{if(historySnapshot===undefined&&historyQuery.data?.snapshot!==undefined)setHistorySnapshotState({fingerprint:historyFingerprint,snapshot:historyQuery.data.snapshot});},[historyQuery.data?.snapshot,historyFingerprint,historySnapshot]);
 useEffect(()=>{if(auditSnapshot===undefined&&auditQuery.data?.snapshot!==undefined)setAuditSnapshotState({fingerprint:auditFingerprint,snapshot:auditQuery.data.snapshot});},[auditQuery.data?.snapshot,auditFingerprint,auditSnapshot]);
 useEffect(()=>{if(historyQuery.data && historyPage>0 && historyPage*20>=historyQuery.data.total)setHistoryPage(Math.max(0,Math.ceil(historyQuery.data.total/20)-1));},[historyQuery.data?.total,historyPage]);
 useEffect(()=>{if(auditQuery.data && auditPage>0 && auditPage*20>=auditQuery.data.total)setAuditPage(Math.max(0,Math.ceil(auditQuery.data.total/20)-1));},[auditQuery.data?.total,auditPage]);
 useEffect(()=>{setResult(undefined);setInspectorTab(null);},[clusterId]);
 useEffect(()=>{if(!isFullscreen)return;const onKeyDown=(event:KeyboardEvent)=>{if(event.key==='Escape'){setIsFullscreen(false);setInspectorTab(null);}};window.addEventListener('keydown',onKeyDown);return()=>window.removeEventListener('keydown',onKeyDown);},[isFullscreen]);

 const choose=(v:string)=>{const s=DEVTOOLS_SNIPPETS.find(x=>x.path===v);if(s){const next=`${s.method} ${s.path}${s.body?`\n${s.body}`:''}`;setRequestText(next);setHint(t(s.hint));}};
 const changeRequest=(value:string)=>{setRequestText(value);const request=parseConsoleRequest(value);if(request)setHint(describeDevtoolsPath(request.path,request.method));};
 const execute=async(confirmed=false,request:ConsoleRequest=parseConsoleRequest(requestText)??{method:'GET',path:'/_cluster/health',body:''})=>{if(!request.path.trim())return;setPendingRequest(request);setBusy(true);setResult(undefined);const mutating=isMutatingDevtoolsRequest(request.method,request.path);try{const r=await devtoolsService.execute(clusterId,{...request,confirmed});let parsed:any;try{parsed=JSON.parse(r.body)}catch{parsed=r.body};setResult({...r,parsed});void queryClient.invalidateQueries({queryKey:devToolsQueryKeys.history(clusterId)});if(mutating)void queryClient.invalidateQueries({queryKey:devToolsQueryKeys.audit(clusterId)});}catch(e:any){setResult({error:e.message});void queryClient.invalidateQueries({queryKey:devToolsQueryKeys.history(clusterId)});if(mutating)void queryClient.invalidateQueries({queryKey:devToolsQueryKeys.audit(clusterId)});}finally{setBusy(false);}};
 const run=(source=requestText)=>{const request=parseConsoleRequest(source);if(!request){toast.error(t("Enter a valid Console request line"));return;}if(isMutatingDevtoolsRequest(request.method,request.path)){setPendingRequest(request);if(!operationMode){toast.error(t("Operation mode is disabled. Enable it before running a mutating request."));return;}setConfirmKind('mutation');return;}execute(false,request);};
 const confirm=async()=>{const kind=confirmKind;setConfirmKind(null);if(kind==='mutation')await execute(true,pendingRequest);if(kind==='enable'){try{await devtoolsService.enableMode(clusterId);await queryClient.invalidateQueries({queryKey:devToolsQueryKeys.mode(clusterId)});toast.warning(t("Operation mode enabled for 15 minutes"));}catch(error){toast.error(error instanceof Error?error.message:t("Could not enable operation mode"));}}};
 const enableMode=()=>setConfirmKind('enable');
 const disableMode=async()=>{try{await devtoolsService.disableMode(clusterId);await queryClient.invalidateQueries({queryKey:devToolsQueryKeys.mode(clusterId)});toast.success(t("Operation mode disabled"));}catch(error){toast.error(error instanceof Error?error.message:t("Could not disable operation mode"));}};
 const restore=(r:any)=>{const next=`${r.method} ${r.path}${r.body?`\n${r.body}`:''}`;setRequestText(next);setHint(t("已从历史记录恢复请求。"));setInspectorTab(null);};
 const copyCurl=async()=>{const request=parseConsoleRequest(requestText);if(!request){toast.error(t("Enter a valid Console request line"));return;}try{await navigator.clipboard.writeText(buildConsoleCurl(request,clusterEndpoint||undefined,clusterAuthType,proxyDisplayURL));toast.success(t("cURL copied"));}catch{toast.error(t("Clipboard access is unavailable"));}};
 const copyResponse=async()=>{const value=typeof result?.parsed==='string'?result.parsed:JSON.stringify(result?.parsed,null,2);try{await navigator.clipboard.writeText(value);setCopyState(true);window.setTimeout(()=>setCopyState(false),1600);toast.success(t("Response copied"));}catch{toast.error(t("Clipboard access is unavailable"));}};
 const copyBuildInfo=async()=>{const info=[`Version: ${__APP_BUILD_INFO__.version}`,`Build time: ${__APP_BUILD_INFO__.builtAt}`,`Git commit: ${__APP_BUILD_INFO__.commit}`,`Git branch: ${__APP_BUILD_INFO__.branch}`,`Working tree dirty: ${__APP_BUILD_INFO__.gitDirty}`,`Go: ${__APP_BUILD_INFO__.goVersion}`,`Node: ${__APP_BUILD_INFO__.nodeVersion}`,`Build platform: ${__APP_BUILD_INFO__.platform}`,`Build mode: ${__APP_BUILD_INFO__.mode}`].join('\n');try{await navigator.clipboard.writeText(info);toast.success(t("Build information copied"));}catch{toast.error(t("Clipboard access is unavailable"));}};
 const buildDate=new Date(__APP_BUILD_INFO__.builtAt);
 const exportDiagnosticReport=async()=>{
  const collectedAt=new Date().toISOString();
  const [healthResult,profileResult,clustersResult,overviewResult]=await Promise.allSettled([
   api.health(),api.runtimeProfile(),api.clusters(),api.overview(clusterId),
  ]);
  const health=healthResult.status==='fulfilled'?healthResult.value:null;
  const profile=profileResult.status==='fulfilled'?profileResult.value:null;
  const clusters=clustersResult.status==='fulfilled'?clustersResult.value:[];
  const activeCluster=clusters.find(item=>item.id===clusterId);
  const overview=overviewResult.status==='fulfilled'?overviewResult.value:null;
  const safeEndpoint=(value?:string)=>{if(!value)return undefined;try{const parsed=new URL(value);return `${parsed.protocol}//${parsed.host}`;}catch{return '[unavailable]';}};
  const safeError=(reason:unknown)=>{const message=reason instanceof Error?reason.message:String(reason);return message.replace(/https?:\/\/[^\s\"'<>]+/gi,value=>safeEndpoint(value)??'[redacted URL]').replace(/(authorization|api[_-]?key|password|token)(\s*[:=]\s*)\S+/gi,'$1$2[redacted]').slice(0,500);};
  const report={
   report:{format:'esinspector-diagnostic-report',schema_version:1,collected_at:collectedAt},
   application:{build:{...__APP_BUILD_INFO__},browser:{user_agent:navigator.userAgent,language:navigator.language,languages:[...navigator.languages],timezone:Intl.DateTimeFormat().resolvedOptions().timeZone,platform:navigator.platform,online:navigator.onLine,hardware_concurrency:navigator.hardwareConcurrency??null,device_memory_gb:(navigator as Navigator&{deviceMemory?:number}).deviceMemory??null,viewport:{width:window.innerWidth,height:window.innerHeight,device_pixel_ratio:window.devicePixelRatio},screen:{width:screen.width,height:screen.height,color_depth:screen.colorDepth}}},
   service:{status:health?.status??'unavailable',version:health?.version??null,runtime_profile_enabled:profile?.enabled??null,runtime:profile?.snapshot??null},
   connected_cluster:{id:clusterId,name:activeCluster?.name??null,engine:overview?.engine??activeCluster?.engine??null,distribution:overview?.distribution??activeCluster?.distribution??null,version:overview?.version??activeCluster?.version??null,status:overview?.status??activeCluster?.status??null,endpoint:safeEndpoint(activeCluster?.endpoint),node_count:overview?.nodes??null,data_node_count:overview?.data_nodes??null,index_count:overview?.indices??null,shard_count:overview?.shards??null,active_shards:overview?.active_shards??null,unassigned_shards:overview?.unassigned_shards??null},
   collection_errors:{...(healthResult.status==='rejected'?{service:safeError(healthResult.reason)}:{}),...(profileResult.status==='rejected'?{runtime_profile:safeError(profileResult.reason)}:{}),...(clustersResult.status==='rejected'?{clusters:safeError(clustersResult.reason)}:{}),...(overviewResult.status==='rejected'?{cluster:safeError(overviewResult.reason)}:{})},
   privacy:{credentials_included:false,endpoint_credentials_query_and_path_redacted:true,notes:'The report excludes cluster credentials, API keys, passwords, request history, audit bodies, and index/document contents.'}
  };
  const blob=new Blob([JSON.stringify(report,null,2)+'\n'],{type:'application/json;charset=utf-8'});
  const url=URL.createObjectURL(blob);const anchor=document.createElement('a');anchor.href=url;anchor.download=`esinspector-diagnostic-${collectedAt.replace(/[:.]/g,'-')}.json`;document.body.appendChild(anchor);anchor.click();anchor.remove();URL.revokeObjectURL(url);
  toast.success(t("Diagnostic report exported"));
 };
 return <div className={`devtools-workspace${isFullscreen?' is-fullscreen':''}`}>
  <details className="devtools-build-info" open={false}>
   <summary><span className="devtools-build-info-title">{t("Build information")}</span><span className="devtools-build-version">{__APP_BUILD_INFO__.version}</span><span className="devtools-build-commit">{__APP_BUILD_INFO__.commit.slice(0,12)}</span><span className="devtools-build-summary-time">{Number.isNaN(buildDate.getTime())?__APP_BUILD_INFO__.builtAt:buildDate.toLocaleString()}</span><ChevronDown size={14}/></summary>
   <div className="devtools-build-grid">
    <div><span>{t("Version")}</span><code>{__APP_BUILD_INFO__.version}</code></div>
    <div><span>{t("Build time")}</span><code>{__APP_BUILD_INFO__.builtAt}</code></div>
    <div><span>{t("Git commit")}</span><code title={__APP_BUILD_INFO__.commit}>{__APP_BUILD_INFO__.commit}</code></div>
    <div><span>{t("Git branch")}</span><code>{__APP_BUILD_INFO__.branch}</code></div>
    <div><span>{t("Working tree")}</span><code>{__APP_BUILD_INFO__.gitDirty?t("Modified") : t("Clean")}</code></div>
    <div><span>{t("Go version")}</span><code>{__APP_BUILD_INFO__.goVersion}</code></div>
    <div><span>{t("Node version")}</span><code>{__APP_BUILD_INFO__.nodeVersion}</code></div>
    <div><span>{t("Build platform")}</span><code>{__APP_BUILD_INFO__.platform}</code></div>
    <div><span>{t("Build mode")}</span><code>{__APP_BUILD_INFO__.mode}</code></div>
   </div>
   <div className="devtools-build-actions"><Button size="sm" variant="outline" onClick={exportDiagnosticReport}><Download size={13}/>{t("Export diagnostic report")}</Button><Button size="sm" variant="outline" onClick={copyBuildInfo}><Copy size={13}/>{t("Copy build information")}</Button></div>
  </details>
  <div className={`devtools-layout${isFullscreen?' is-fullscreen':''}`}>
  <Panel className="devtools-console-panel" title={t("Console")} extra={<div className="devtools-panel-tools">
    <Button size="sm" variant={inspectorTab==='history'?'secondary':'outline'} className="devtools-inspector-trigger" onClick={()=>{setInspectorTab(current=>current==='history'?null:'history');setHistoryPage(0);}} aria-expanded={inspectorTab==='history'}><History size={14}/>{t("Recent requests")}<small>{historyQuery.data?.total??0}</small></Button>
    <Button size="sm" variant={inspectorTab==='audit'?'secondary':'outline'} className="devtools-inspector-trigger" onClick={()=>{setInspectorTab(current=>current==='audit'?null:'audit');setAuditPage(0);}} aria-expanded={inspectorTab==='audit'}><ScrollText size={14}/>{t("Audit log")}<small>{auditQuery.data?.total??0}</small></Button>
    <Button size="icon" variant="ghost" onClick={()=>setIsFullscreen(value=>!value)} aria-label={isFullscreen?t("Exit fullscreen"):t("Fullscreen")} title={isFullscreen?t("Exit fullscreen"):t("Fullscreen")}>{isFullscreen?<Minimize2 size={16}/>:<Maximize2 size={16}/>}</Button>
    {proxyConfigured&&<span className="devtools-proxy-pill" title={t('Global proxy used by outbound cluster connections')}><Globe size={12}/><span>{t('Proxy')}</span><code>{proxyDisplayURL}</code></span>}
    <span className={`devtools-mode-pill ${operationMode?'is-enabled':'is-guided'}`}>{operationMode?t("Operation mode"):t("Guided mode")}</span>
    {operationMode?<><span className="text-xs text-muted-foreground">{t("Expires")} {modeExpiry?formatTime(new Date(modeExpiry)):t("soon")}</span><Button variant="outline" size="sm" onClick={disableMode}><PowerOff size={14}/>{t("Disable operations")}</Button></>:<Button variant="outline" size="sm" className="devtools-enable-mode" onClick={enableMode}><Power size={14}/>{t("Enable operation mode")}</Button>}
   </div>}>
   {inspectorTab&&<section className="devtools-inspector-drawer" aria-label={inspectorTab==='history'?t("Recent requests"):t("Operation audit log")}>
    <header><div><strong>{inspectorTab==='history'?t("Recent requests"):t("Operation audit log")}</strong><p>{inspectorTab==='history'?t("Saved in SQLite · last 100"):<>{t("SQLite · last 200 operations")} · {t("The audit log records confirmed write attempts and their outcomes. Read-only requests are listed under Recent requests.")}</>}</p></div><Button size="icon" variant="ghost" aria-label={t("Close")} onClick={()=>setInspectorTab(null)}><X size={16}/></Button></header>
    {inspectorTab==='history'?(historyQuery.isLoading?<div className="devtools-inspector-empty" role="status">{t("Loading request history…")}</div>:historyQuery.isError?<div className="devtools-inspector-empty"><strong>{t("Could not load request history")}</strong><p>{t("Check connection and retry.")}</p><Button size="sm" variant="outline" onClick={()=>void historyQuery.refetch()}>{t("Retry")}</Button></div>:true?<div className="devtools-inspector-table"><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><div className="flex flex-wrap items-center gap-2"><input aria-label={t('Search')} placeholder={t('Search')} value={historySearch} onChange={event=>{setHistorySearch(event.target.value);setHistoryPage(0);}} className="h-8 min-w-40 rounded-md border bg-background px-2 text-sm"/><select aria-label={t('Sort by')} value={historySort} onChange={event=>{setHistorySort(event.target.value);setHistoryPage(0);}} className="h-8 rounded-md border bg-background px-2 text-xs"><option value="created_at">{t('Time')}</option><option value="method">{t('Method')}</option><option value="path">{t('API path')}</option><option value="status_code">{t('Status')}</option><option value="duration_ms">{t('Duration')}</option></select><Button size="sm" variant="outline" onClick={()=>{setHistoryOrder(order=>order==='desc'?'asc':'desc');setHistoryPage(0);}}>{historyOrder==='desc'?'↓':'↑'}</Button></div><div className="flex items-center gap-2 text-xs"><span>{historyQuery.data?.total??0} · {historyPage+1}</span><Button size="sm" variant="outline" disabled={historyPage===0} onClick={()=>setHistoryPage(page=>Math.max(0,page-1))}>{t('Previous')}</Button><Button size="sm" variant="outline" disabled={(historyPage+1)*20>=(historyQuery.data?.total??0)} onClick={()=>setHistoryPage(page=>page+1)}>{t('Next')}</Button></div></div><DataTable columns={[t("Method"),t("API path"),t("Status"),t("Duration"),t("Time"),t("Action")]} empty={t("No request history yet")} rows={history.map(item=>[<span className={requestMethodClass(item.method)}>{item.method}</span>,<code className="devtools-path-full" title={`${item.method} ${item.path}`}>{item.path}</code>,item.status_code||'—',`${item.duration_ms} ms`,formatDateTime(new Date(item.created_at)),<Button size="sm" variant="ghost" onClick={()=>restore(item)}><RotateCcw size={13}/>{t("Load")}</Button>])}/></div>:<div className="devtools-inspector-empty"><History size={23}/><strong>{t("No request history yet")}</strong><p>{t("Requests you execute will appear here. Select a row to restore its method, path and body into the editor.")}</p></div>):(auditQuery.isLoading?<div className="devtools-inspector-empty" role="status">{t("Loading audit log…")}</div>:auditQuery.isError?<div className="devtools-inspector-empty"><strong>{t("Could not load audit log")}</strong><p>{t("Check connection and retry.")}</p><Button size="sm" variant="outline" onClick={()=>void auditQuery.refetch()}>{t("Retry")}</Button></div>:true?<div className="devtools-inspector-table"><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><div className="flex flex-wrap items-center gap-2"><input aria-label={t('Search')} placeholder={t('Search')} value={auditSearch} onChange={event=>{setAuditSearch(event.target.value);setAuditPage(0);}} className="h-8 min-w-40 rounded-md border bg-background px-2 text-sm"/><select aria-label={t('Sort by')} value={auditSort} onChange={event=>{setAuditSort(event.target.value);setAuditPage(0);}} className="h-8 rounded-md border bg-background px-2 text-xs"><option value="created_at">{t('Time')}</option><option value="method">{t('Method')}</option><option value="path">{t('API path')}</option><option value="status_code">{t('Status')}</option><option value="duration_ms">{t('Duration')}</option><option value="outcome">{t('Outcome')}</option></select><Button size="sm" variant="outline" onClick={()=>{setAuditOrder(order=>order==='desc'?'asc':'desc');setAuditPage(0);}}>{auditOrder==='desc'?'↓':'↑'}</Button></div><div className="flex items-center gap-2 text-xs"><span>{auditQuery.data?.total??0} · {auditPage+1}</span><Button size="sm" variant="outline" disabled={auditPage===0} onClick={()=>setAuditPage(page=>Math.max(0,page-1))}>{t('Previous')}</Button><Button size="sm" variant="outline" disabled={(auditPage+1)*20>=(auditQuery.data?.total??0)} onClick={()=>setAuditPage(page=>page+1)}>{t('Next')}</Button></div></div><DataTable columns={[t("Time"),t("Request"),t("Status"),t("Outcome"),t("Confirmed"),t("Details")]} empty={t("No operation attempts recorded")} rows={audit.map(item=>[formatDateTime(new Date(item.created_at)),<code className="devtools-path-full" title={`${item.method} ${item.path}`}>{item.method} {item.path}</code>,item.status_code||'—',<span className="text-xs">{item.outcome}</span>,item.confirmed?t("Yes"):t("No"),<Button size="sm" variant="ghost" onClick={()=>setSelectedAuditId(selectedAuditId===item.id?null:item.id)}>{selectedAuditId===item.id?t("Hide"):t("View details")}</Button>])}/>{!audit.length&&<p className="mt-2 text-xs text-muted-foreground">{t("The audit log records confirmed write attempts and their outcomes. Read-only requests are listed under Recent requests.")}</p>}{audit.filter(item=>item.id===selectedAuditId).map(item=><section key={item.id} className="devtools-audit-detail" aria-label={t("Audit record details")}><header><strong>{item.method} {item.path}</strong><span>#{item.id} · {formatDateTime(new Date(item.created_at))}</span></header><div className="devtools-audit-detail-grid"><div><label>{t("Request body")}</label><pre>{item.body||t("Empty request body")}</pre></div><div><label>{t("Response body")}</label><pre>{item.response_body||item.error||t("No response body was recorded")}</pre></div></div><p>{t("Request and response are stored together in this audit record.")} · {item.duration_ms} ms</p></section>)}</div>:<div className="devtools-inspector-empty"><ShieldCheck size={23}/><strong>{t("No operation attempts recorded")}</strong><p>{t("The audit log records confirmed write attempts and their outcomes. Read-only requests are listed under Recent requests.")}</p></div>)}
   </section>}

   <div className="devtools-hint my-2 flex items-start gap-2 text-xs text-muted-foreground"><ShieldCheck size={14}/><span>{hint}</span></div>
   <div className="devtools-request-editor"><div className="devtools-request-actions" role="toolbar" aria-label={t("Request actions")}><Button className="devtools-run-button" onClick={()=>run()} disabled={busy} aria-label={busy?t("Running…"):t("Run request")} title={t("Run request")}><Play size={13} fill="currentColor"/><span>{busy?t("Running…"):t("Run")}</span></Button><details className="devtools-request-menu"><summary aria-label={t("Request tools")} title={t("Request tools")}><Braces size={14}/></summary><div className="devtools-request-menu-popover"><button type="button" onClick={()=>editorActions?.format()}><Braces size={14}/>{t("Format JSON")}</button><button type="button" onClick={copyCurl}><ClipboardCopy size={14}/>{t("Copy as cURL")}</button></div></details></div><ConsoleEditor value={requestText} onChange={changeRequest} onRun={run} indices={indexNames} height={isFullscreen?'calc(100vh - 330px)':'420px'} onReady={setEditorActions}/></div>
   <div className="devtools-examples" aria-label={t("Examples")}>
    <span className="devtools-examples-label">{t("Examples")}</span>
    <details className="devtools-example-group" open><summary>{t("Health & nodes")}<ChevronDown size={13}/></summary><div>{DEVTOOLS_SNIPPETS.filter(item=>['Cluster health','Node stats','Hot threads'].includes(item.label)).map(item=><Button key={item.label} variant="ghost" size="sm" onClick={()=>choose(item.path)}>{t(item.label)}</Button>)}</div></details>
    <details className="devtools-example-group"><summary>{t("Shards & indices")}<ChevronDown size={13}/></summary><div>{DEVTOOLS_SNIPPETS.filter(item=>['Shard allocation','Largest indices','Index segments'].includes(item.label)).map(item=><Button key={item.label} variant="ghost" size="sm" onClick={()=>choose(item.path)}>{t(item.label)}</Button>)}</div></details>
    <details className="devtools-example-group"><summary>{t("Query diagnostics")}<ChevronDown size={13}/></summary><div>{DEVTOOLS_SNIPPETS.filter(item=>['Search','Slow queries','Field capabilities'].includes(item.label)).map(item=><Button key={item.label} variant="ghost" size="sm" onClick={()=>choose(item.path)}>{t(item.label)}</Button>)}</div></details>
   </div>
   <details className="devtools-safety-note"><summary>{t("Guided safety policy")}</summary><p>{t("GET and allowlisted read-only POST requests run directly. Other methods and mutating POST APIs require operation mode plus a separate confirmation for every request. Every operation attempt is recorded in the audit log.")}</p></details>
  </Panel>
  <Panel className="devtools-response-panel" title={t("Response")} extra={result?.status&&<div className="devtools-response-status"><span className={`rounded-full px-2 py-1 text-xs ${result.status>=200&&result.status<300?'bg-emerald-500/10 text-emerald-600':'bg-red-500/10 text-red-600'}`}>{result.status}</span><span>{result.duration_ms} ms</span></div>}>
   {busy?<div className="devtools-response-loading" role="status" aria-live="polite"><span className="devtools-loading-spinner"/><strong>{t("Running request…")}</strong><p>{t("Waiting for the cluster response.")}</p></div>:result?<div className="devtools-response-content">
    <div className="devtools-response-toolbar"><div className="min-w-0"><strong>{t("Response body")}</strong><span className="font-mono" title={`${pendingRequest.method} ${pendingRequest.path}`}><b className={requestMethodClass(pendingRequest.method)}>{pendingRequest.method}</b> {pendingRequest.path}</span></div><Button className="devtools-copy-response" variant="ghost" size="sm" onClick={copyResponse} aria-label={copyState?t("Copied"):t("Copy response")} title={copyState?t("Copied"):t("Copy response")}>{copyState?<ShieldCheck size={14}/>:<Copy size={14}/>}<span>{copyState?t("Copied"):t("Copy")}</span></Button></div>
    <div className={`devtools-response-code${result.error?' is-error':''}`}><pre className={`devtools-response${result.error?' has-error':''}`} role={result.error?'alert':undefined}>{result.error?<span className="json-error">{result.error}</span>:<JsonHighlighted value={typeof result.parsed==='string'?result.parsed:JSON.stringify(result.parsed,null,2)}/>}</pre></div>
    <div className="devtools-response-footer"><span>{t("Request completed")}</span><span>{t("Response body")}</span></div>
   </div>:<div className="devtools-response-empty"><Braces size={28}/><strong>{t("Response will appear here")}</strong><p>{t("Run a request to inspect the response. JSON keys, values and types are highlighted for easier scanning.")}</p></div>}
  </Panel>
  </div>
  <ConfirmDialog open={!!confirmKind} onOpenChange={open=>{if(!open)setConfirmKind(null);}} title={confirmKind==='enable'?t("Enable operation mode?"):t("Confirm cluster operation")} description={confirmKind==='enable'?t("You are enabling write access in DevTools. Mutating requests require a separate confirmation each time. All attempts and results are recorded in the audit log. The mode expires automatically after 15 minutes and can be disabled at any time."):t("This request may modify or delete cluster data. The request, body, result, timestamp and confirmation will be written to the SQLite audit log.")} confirmLabel={confirmKind==='enable'?t("Enable for 15 minutes"):t("I understand, execute")} cancelLabel={t("Cancel")} onConfirm={confirm} destructive={confirmKind==='mutation'}>{confirmKind==='mutation'&&<div className="space-y-2"><p className="font-mono text-sm font-semibold">{pendingRequest.method} {pendingRequest.path}</p><pre className="operation-preview max-h-48 overflow-auto rounded-lg border bg-muted/60 p-3 text-xs">{pendingRequest.body||'(empty request body)'}</pre><p className="text-sm text-muted-foreground">{t("Only proceed if you have reviewed the target cluster and request.")}</p></div>}</ConfirmDialog>
 </div>;
}

import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { Cpu, HardDrive, MemoryStick, RefreshCw, Server, ArrowUpDown, ArrowUp, ArrowDown, Filter } from 'lucide-react';
import { api, type ClusterNode } from '@/services/api';
import { Button } from '@/components/ui/button';
import { SelectField } from '@/components/ui/select';
import { formatNumber } from '@/shared/lib/format';
import { toast } from '@/components/ui/toast';
import '@/shared/i18n/features';

type SortKey = 'name' | 'heap_percent' | 'cpu_percent' | 'disk_percent' | 'uptime_millis' | 'thread_pool_queue' | 'thread_pool_rejected';
const SORTS: SortKey[] = ['heap_percent','cpu_percent','disk_percent','uptime_millis','thread_pool_queue','thread_pool_rejected','name'];
function formatUptime(value: number, t: (key: string) => string) {
  if (!Number.isFinite(value) || value <= 0) return '—';
  const total = Math.floor(value / 1000);
  const days = Math.floor(total / 86400);
  const hours = Math.floor((total % 86400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  if (days) return `${days}${t('daysShort')} ${hours}${t('hoursShort')}`;
  if (hours) return `${hours}${t('hoursShort')} ${minutes}${t('minutesShort')}`;
  return `${minutes}${t('minutesShort')}`;
}
function Pressure({ value }: { value?:number }) {
  if (!Number.isFinite(value) || Number(value) < 0) return <span className="node-table-pressure is-unavailable"><i/><strong>—</strong></span>;
  const safe = Math.max(0, Math.min(100, Number(value)));
  const tone = safe >= 90 ? 'critical' : safe >= 75 ? 'warning' : 'normal';
  return <span className={`node-table-pressure is-${tone}`}><i><b style={{width:`${safe}%`}}/></i><strong>{safe.toFixed(1)}%</strong></span>;
}
export function NodesPanel({ clusterId }: { clusterId:number }) {
  const { t } = useTranslation('features');
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState<SortKey>('heap_percent');
  const [roleFilters, setRoleFilters] = useState<string[]>([]);
  const [descending, setDescending] = useState(true);
  const nodesQuery = useQuery({ queryKey:['cluster',clusterId,'nodes'], queryFn:({signal})=>api.nodes(clusterId,signal), enabled:!!clusterId });
  const nodes = nodesQuery.data ?? [];
  const filtered = useMemo(() => {
    const needle=query.trim().toLocaleLowerCase();
    const matches = nodes.filter(node => (!needle || [node.name,node.id,...node.roles].join(' ').toLocaleLowerCase().includes(needle)) && (roleFilters.length === 0 || (roleFilters.includes('unknown') && !node.roles?.length) || (node.roles ?? []).some(role => roleFilters.includes(role))));
    return [...matches].sort((a,b) => {
      const av=a[sort], bv=b[sort];
      const isMissing = (value: unknown) => value == null || (typeof value === 'number' && (!Number.isFinite(value) || (sort === 'uptime_millis' ? value <= 0 : ['heap_percent','cpu_percent','disk_percent'].includes(sort) && value < 0)));
      const aMissing = isMissing(av);
      const bMissing = isMissing(bv);
      if (aMissing !== bMissing) return aMissing ? 1 : -1;
      const result = typeof av === 'string' ? av.localeCompare(String(bv),undefined,{numeric:true,sensitivity:'base'}) : Number(av)-Number(bv);
      return (result === 0 ? a.name.localeCompare(b.name,undefined,{numeric:true,sensitivity:'base'}) : (descending ? -result : result));
    });
  },[nodes,query,sort,descending,roleFilters]);
  const refresh = async () => { try { await nodesQuery.refetch(); } catch (error) { toast.error(error instanceof Error ? error.message : t('Could not refresh node inventory')); } };
  const rejected = nodes.reduce((sum,node)=>sum+(node.thread_pool_rejected||0),0);
  const dataNodes = nodes.filter(node=>node.roles?.includes('data')).length;
  const roleOptions = [...new Set(nodes.flatMap(node=>node.roles||[]))].sort().map(role=>({value:role,label:role}));
  const sortLabel: Record<SortKey,string> = {name:t('Node name'),heap_percent:t('JVM heap'),cpu_percent:t('CPU'),disk_percent:t('Disk'),uptime_millis:t('Runtime'),thread_pool_queue:t('Thread pool queue'),thread_pool_rejected:t('Rejected tasks')};
  const changeSort = (key:SortKey) => { if(sort===key) setDescending(value=>!value); else {setSort(key);setDescending(key!=='name');} };
  return <section className="nodes-page">
    <div className="nodes-toolbar"><div className="nodes-summary"><span className="nodes-summary-icon"><Server size={17}/></span><div><strong>{formatNumber(nodes.length)} {t('nodes')}</strong><small>{t('Live cluster node inventory')}</small></div></div><div className="nodes-actions"><Button variant="ghost" size="icon" aria-label={t('Refresh nodes')} title={t('Refresh nodes')} onClick={refresh} disabled={nodesQuery.isFetching}><RefreshCw size={16}/></Button></div></div>
    {nodesQuery.isLoading ? <div className="nodes-empty">{t('Loading node inventory…')}</div> : nodesQuery.isError ? <div role="alert" className="nodes-empty">{t('Could not load node inventory.')} <Button size="sm" variant="outline" onClick={refresh}>{t('Retry')}</Button></div> : <>
      <div className="nodes-overview-grid"><article><span>{t('Total nodes')}</span><strong>{formatNumber(nodes.length)}</strong></article><article><span>{t('Data nodes')}</span><strong>{formatNumber(dataNodes)}</strong></article><article><span>{t('Thread pool queue')}</span><strong>{formatNumber(nodes.reduce((sum,node)=>sum+(node.thread_pool_queue||0),0))}</strong></article><article><span>{t('Rejected tasks')}</span><strong className={rejected?'text-amber-600':''}>{formatNumber(rejected)}</strong></article></div>
      <section className="nodes-table-panel"><div className="nodes-table-heading"><div><strong>{t('Node inventory')}</strong><span>{formatNumber(filtered.length)} / {formatNumber(nodes.length)} {t('nodes')}</span></div></div>
      {filtered.length ? <div className="nodes-table-scroll" role="region" aria-label={t('Scrollable node inventory')} tabIndex={0}><table className="nodes-table" aria-label={t('Node inventory')}><thead><tr>{(['name','heap_percent','cpu_percent','disk_percent','uptime_millis','thread_pool_queue','thread_pool_rejected'] as SortKey[]).map(key=><th key={key} aria-sort={sort===key?(descending?'descending':'ascending'):'none'}><span className="inline-flex items-center gap-1"><button type="button" onClick={()=>changeSort(key)}>{sortLabel[key]}{sort===key?(descending?<ArrowDown size={12}/>:<ArrowUp size={12}/>):<ArrowUpDown size={12} className="nodes-sort-idle"/>}</button>{key==='name'&&<details className="ui-data-grid-filter-menu"><summary aria-label={t('Filter nodes')} title={t('Filter nodes')} data-active={Boolean(query)}><Filter size={12}/></summary><div className="ui-data-grid-filter-popover"><div className="ui-data-grid-filter-heading">{t('Filter nodes')}</div><input aria-label={t('Filter nodes by name or ID')} className="ui-data-grid-filter-text" placeholder={t('Contains')} value={query} onChange={event=>setQuery(event.target.value)}/></div></details>}</span></th>)}<th><span className="inline-flex items-center gap-1">{t('Roles')}<details className="ui-data-grid-filter-menu"><summary aria-label={t('Filter by role')} title={t('Filter by role')} data-active={roleFilters.length>0}><Filter size={12}/></summary><div className="ui-data-grid-filter-popover"><div className="ui-data-grid-filter-heading">{t('Filter by role')}</div><button type="button" className="ui-data-grid-filter-reset" onClick={()=>setRoleFilters([])}>{t('All roles')}</button><div className="ui-data-grid-filter-options">{[{value:'unknown',label:t('legacy / unknown')},...roleOptions].map(option=><label key={option.value} className="ui-data-grid-filter-option"><input type="checkbox" checked={roleFilters.includes(option.value)} onChange={event=>setRoleFilters(current=>event.target.checked?[...current,option.value]:current.filter(value=>value!==option.value))}/><span>{option.label}</span></label>)}</div></div></details></span></th><th>{t('Node ID')}</th></tr></thead><tbody>{filtered.map((node:ClusterNode)=><tr key={node.id}><td><span className="nodes-table-name"><i/>{node.name}</span></td><td><Pressure value={node.heap_percent}/></td><td><Pressure value={node.cpu_percent}/></td><td><Pressure value={node.disk_percent}/></td><td className="nodes-table-number">{formatUptime(node.uptime_millis,t)}</td><td className="nodes-table-number">{formatNumber(node.thread_pool_queue||0)}</td><td className={`nodes-table-number ${node.thread_pool_rejected?'is-rejected':''}`}>{formatNumber(node.thread_pool_rejected||0)}</td><td><div className="nodes-table-roles">{(node.roles?.length?node.roles:[t('legacy / unknown')]).map(role=><span key={role}>{role}</span>)}</div></td><td className="nodes-table-id" title={node.id}>{node.id}</td></tr>)}</tbody></table></div> : <div className="nodes-empty">{nodes.length?t('No nodes match the current filter'):t('No nodes reported by this cluster')}</div>}
      </section>
    </>}
  </section>;
}

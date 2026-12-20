import { useTranslation } from 'react-i18next';
import React, { useDeferredValue, useEffect } from 'react';
import '@/shared/i18n/features';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { toast } from '@/components/ui/toast';
import { RefreshCw } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { SelectField } from '@/components/ui/select';
import { VirtualShardTable } from './VirtualShardTable';
import { api, type ExplorerShardParams } from '@/services/api';
import type { ExplorerPanelProps } from '../types';
import { formatNumber } from '@/shared/lib/format';
import { DataTable } from '@/components/ui/data-table';
import { useDataGridState } from '@/components/ui/use-data-grid-state';
import { dataGridQueryKey, dataGridQueryParams } from '@/components/ui/data-grid-state';
import { DataGridFilters, DataGridRequestStatus } from '@/components/ui/data-grid-controls';

const Tag = ({ children, tone = 'neutral' }: { children: React.ReactNode; tone?: string }) => <span className={`inline-flex rounded-full px-2 py-1 text-xs font-medium ${tone === 'red' ? 'bg-red-500/10 text-red-600' : tone === 'green' ? 'bg-emerald-500/10 text-emerald-600' : tone === 'blue' ? 'bg-blue-500/10 text-blue-600' : 'bg-muted text-muted-foreground'}`}>{children}</span>;
const Stat = ({ label, value }: { label: string; value: React.ReactNode }) => <div className="explorer-stat-card"><div className="explorer-stat-label">{label}</div><div className="explorer-stat-value">{value}</div></div>;


export function ExplorerPanel({ clusterId, mode }: ExplorerPanelProps) {
  const { t } = useTranslation('features');
  const queryClient = useQueryClient();
  const grid = useDataGridState({ urlSync: true, urlPrefix: 'shards_', storageKey: `cluster-${clusterId}-shards`, initialState: { pageIndex: 0, pageSize: 200, sorting: { id: 'index', direction: 'asc' }, filters: {} } });
  const { state: gridState, setState: setGridState } = grid;
  const query = gridState.globalFilter; const deferredQuery = useDeferredValue(query);
  const page = gridState.pageIndex + 1; const pageSize = gridState.pageSize; const sort = gridState.sorting?.id || 'index'; const order = gridState.sorting?.direction || 'asc';
  const summaryKey = ['cluster', clusterId, 'explorer', 'summary'];
  const summaryQuery = useQuery({ queryKey: summaryKey, queryFn: () => api.explorerSummary(clusterId), enabled: !!clusterId });
  const serverQuery = dataGridQueryParams({ pageIndex: gridState.pageIndex, pageSize, sorting: gridState.sorting, globalFilter: deferredQuery, filters: gridState.filters });
  const shardParams: ExplorerShardParams = { page: Number(serverQuery.get('page')), page_size: Number(serverQuery.get('page_size')), q: serverQuery.get('q') || '', sort: serverQuery.get('sort') || 'index', order: (serverQuery.get('order') || 'asc') as 'asc' | 'desc', filters: gridState.filters };
  const shardQuery = useQuery({ queryKey: ['cluster', clusterId, 'explorer', 'shards', dataGridQueryKey({ pageIndex: gridState.pageIndex, pageSize, sorting: gridState.sorting, globalFilter: deferredQuery, filters: gridState.filters })], queryFn: ({signal}) => api.explorerShards(clusterId, shardParams, signal), enabled: !!clusterId && mode === 'shards', placeholderData: previous => previous });
  const data = summaryQuery.data; const busy = summaryQuery.isFetching || (mode === 'shards' && shardQuery.isFetching);
  useEffect(() => { if (summaryQuery.error) toast.error(`Explorer query failed: ${summaryQuery.error.message}`); }, [summaryQuery.error]);
  useEffect(() => { if (shardQuery.error) toast.error(`Shard query failed: ${shardQuery.error.message}`); }, [shardQuery.error]);
  const nodes = data?.nodes || []; const recoveries = data?.recoveries || []; const distribution = data?.shard_distribution || [];
  const shardCount = data?.shard_count ?? 0; const unassigned = data?.unassigned_shards ?? 0; const relocating = data?.relocating_shards ?? 0; const initializing = data?.initializing_shards ?? 0;
  const shardRows = shardQuery.data?.items ?? []; const total = shardQuery.data?.total ?? 0; const pageCount = Math.max(1, Math.ceil(total / pageSize));
  const refresh = async () => {
    setGridState({ pageIndex: 0 });
    try {
      const fresh = await api.explorerSummary(clusterId, true);
      queryClient.setQueryData(summaryKey, fresh);
      await queryClient.invalidateQueries({ queryKey: ['cluster', clusterId, 'explorer', 'shards'] });
    } catch (error) { toast.error(error instanceof Error ? error.message : t("Could not refresh cluster topology")); }
  };
  const Progress = ({ value }: { value: number }) => <div className="min-w-20"><div className="h-2 overflow-hidden rounded-full bg-muted"><div className={`h-full rounded-full ${(value || 0) >= 90 ? 'bg-red-500' : 'bg-primary'}`} style={{ width: `${Math.max(0, Math.min(100, value || 0))}%` }}/></div><span className="text-xs text-muted-foreground">{Math.round(value || 0)}%</span></div>;
  const changeFilter = (value: string) => setGridState(current => ({ ...current, filters: { ...current.filters, state: value }, pageIndex: 0 }));
  const changeQuery = (value: string) => setGridState({ globalFilter: value, pageIndex: 0 });
  const changeSort = (value: string) => setGridState({ sorting: { id: value, direction: order }, pageIndex: 0 });
  return <div className="explorer-page space-y-4">
    <div className="explorer-toolbar"><div className="explorer-snapshot-label"><span className="explorer-snapshot-dot"/>{mode === 'cluster' ? t('Live topology snapshot') : t('Shard allocation snapshot')}</div><Button variant="ghost" size="icon" aria-label={t("Refresh topology")} title={t("Refresh topology")} onClick={refresh} disabled={busy}><RefreshCw size={16}/></Button></div>
    {summaryQuery.isLoading ? <p className="p-8 text-center text-sm text-muted-foreground">{t("Loading cluster topology…")}</p> : summaryQuery.error ? <div role="alert" className="rounded-lg border border-red-500/30 bg-red-500/5 p-4 text-sm">{t("Could not load cluster topology.")} <Button size="icon" variant="ghost" aria-label={t("Retry")} title={t("Retry")} onClick={refresh}><RefreshCw size={16}/></Button></div> : mode === 'cluster' ? <>
      <div className="explorer-stat-grid"><Stat label={t("Nodes")} value={nodes.length}/><Stat label={t("Shard copies")} value={formatNumber(shardCount)}/><Stat label={t("Unassigned")} value={formatNumber(unassigned)}/><Stat label={t("Recovering")} value={formatNumber(initializing + relocating)}/></div>
      <section className="rounded-xl border bg-card p-4"><h3 className="mb-3 font-semibold">{t("Node topology")} <span className="ml-2 text-xs font-normal text-muted-foreground">{t("Roles and resource pressure")}</span></h3><DataTable columns={[t("Node"), t("Roles"), t("Heap"), t("CPU"), t("Disk"), t("Shard copies")]} rows={nodes.map((node: any) => [<div><strong>{node.name}</strong><div className="text-xs text-muted-foreground">{node.id}</div></div>, node.roles?.length ? node.roles.join(', ') : t("legacy / unknown"), <Progress value={node.heap_percent}/>, `${node.cpu_percent || 0}%`, <Progress value={node.disk_percent}/>, distribution.find(item => item.node === node.name)?.count ?? 0])}/></section>
      <div className="grid gap-4 xl:grid-cols-2"><section className="rounded-xl border bg-card p-4"><h3 className="mb-3 font-semibold">{t("Shard placement by node")}</h3><DataTable columns={[t("Node"), 'Shard copies']} rows={distribution.map(item => [item.node, <strong>{formatNumber(item.count)}</strong>])}/></section><section className="rounded-xl border bg-card p-4"><h3 className="mb-3 font-semibold">{t("Cluster settings")}</h3><pre className="index-json max-h-96 overflow-auto rounded bg-muted/50 p-3 text-xs">{JSON.stringify(data?.cluster_settings || {}, null, 2)}</pre></section></div>
    </> : <>
      <div className="explorer-stat-grid"><Stat label={t("Total copies")} value={formatNumber(shardCount)}/><Stat label={t("Unassigned")} value={formatNumber(unassigned)}/><Stat label={t("Relocating")} value={formatNumber(relocating)}/><Stat label={t("Initializing")} value={formatNumber(initializing)}/></div>
      {!!unassigned && <div role="alert" className="rounded-lg border border-red-500/30 bg-red-500/5 p-3 text-sm"><strong>{formatNumber(unassigned)} {t("shard copies are unassigned")}</strong><p className="mt-1 text-muted-foreground">{t("Inspect the recorded unassigned reason. Allocation explanations can be requested for individual shards through DevTools using POST /_cluster/allocation/explain.")}</p></div>}
      <section className="rounded-xl border bg-card p-4"><header className="mb-3 flex flex-wrap items-center justify-between gap-3"><h3 className="font-semibold">{t("Shard analyzer")}</h3><div className="flex flex-wrap gap-2"><label className="sr-only" htmlFor="shard-filter">{t("Filter shards")}</label><input id="shard-filter" className="h-9 w-56 rounded-md border bg-background px-3 text-sm" placeholder={t("Filter index, node or reason")} value={query} onChange={event => changeQuery(event.target.value)}/><label className="sr-only" htmlFor="shard-state">{t("Shard state")}</label><DataGridFilters definitions={[{id:'state',label:t('Shard state'),type:'select',operators:['eq','neq','in'],options:['UNASSIGNED','STARTED','RELOCATING','INITIALIZING'].map(value=>({value,label:value}))}]} values={gridState.filters} onChange={(field,operator,value)=>setGridState({filters:Object.fromEntries([...Object.entries(gridState.filters).filter(([key])=>!key.startsWith(`${field}.`)),...(value?[[`${field}.${operator}`,value]]:[])]),pageIndex:0})}/><label className="sr-only" htmlFor="shard-sort">{t("Sort shards")}</label><SelectField id="shard-sort" className="min-w-36" value={sort} onValueChange={changeSort} options={[["index",t("Index")],["shard",t("Shard")],["state",t("State")],["node",t("Node")],["docs",t("Docs")],["store",t("Store")]].map(([value,label])=>({value,label:t("Sort:")+" "+label}))} /><button type="button" className="h-9 rounded-md border px-3 text-sm" onClick={()=>setGridState({sorting:{id:sort,direction:order==='asc'?'desc':'asc'},pageIndex:0})} aria-label={t(order==='asc'?'Sort descending':'Sort ascending')}>{order==='asc'?'↑':'↓'}</button></div></header>
        <DataGridRequestStatus loading={shardQuery.isLoading} refreshing={shardQuery.isFetching} partial={shardQuery.isPlaceholderData} empty={!shardQuery.isLoading&&shardRows.length===0} error={shardQuery.error?.message} onRetry={()=>shardQuery.refetch()} />{!shardQuery.isError&&!shardQuery.isLoading&&<VirtualShardTable data={shardRows} total={total} height={620} storageKey={`cluster-${clusterId}-shard-columns`} sorting={gridState.sorting} refreshing={shardQuery.isFetching} onRefresh={()=>queryClient.invalidateQueries({queryKey:['cluster',clusterId,'explorer','shards']})} onSort={id=>setGridState({sorting:{id,direction:gridState.sorting?.id===id&&gridState.sorting.direction==='asc'?'desc':'asc'},pageIndex:0})}/>}
        <footer className="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground"><span>{formatNumber(total)} {t("shard copies")} · {t("page")} {page} {t("of")} {pageCount}{shardQuery.isFetching?` · ${t("updating")}`:''}</span><div className="flex items-center gap-2"><label htmlFor="shard-page-size">{t("Rows")}</label><SelectField id="shard-page-size" className="min-w-20" value={String(pageSize)} onValueChange={value=>setGridState({pageSize:Number(value),pageIndex:0})} options={[20,50,100,200].map(value=>({value:String(value),label:String(value)}))} /><Button size="sm" variant="outline" disabled={page===1||shardQuery.isFetching} onClick={()=>setGridState({pageIndex:Math.max(0,page-2)})}>{t("Previous")}</Button><Button size="sm" variant="outline" disabled={page>=pageCount||shardQuery.isFetching} onClick={()=>setGridState({pageIndex:Math.min(pageCount-1,page)})}>{t("Next")}</Button></div></footer>
      </section>
      <section className="rounded-xl border bg-card p-4"><h3 className="mb-3 font-semibold">{t("Active recoveries ·")} {recoveries.length}</h3><DataTable columns={[t("Index"), t("Shard"), t("Stage"), t("Type"), t("Source"), t("Target"), t("Files"), t("Bytes"), t("Translog")]} rows={recoveries.map((recovery: any) => [recovery.index, recovery.shard, <Tag tone="blue">{recovery.stage}</Tag>, recovery.type, recovery.source_node, recovery.target_node, recovery.files_percent, recovery.bytes_percent, recovery.translog_percent])} empty={t("No active shard recoveries")}/></section>
    </>}
  </div>;
}

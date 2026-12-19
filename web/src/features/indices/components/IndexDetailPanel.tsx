import { useTranslation } from 'react-i18next';
import React from 'react';
import '@/shared/i18n/features';
import { useIndexDetail } from '../hooks/useIndexDetail';
import type { IndexDetailPanelProps } from '../types';
import { formatBytes } from '@/shared/lib/format';
import { DataTable } from '@/components/ui/data-table';

function JsonBlock({ value }: { value: unknown }) { return <pre className="index-json overflow-auto rounded-md bg-muted/50 p-3 text-xs">{JSON.stringify(value, null, 2)}</pre>; }
function FieldTree({ nodes }: { nodes: any[] }) {
  return <ul className="space-y-1">{nodes.map(node => <li key={node.path} className="pl-3"><div className="flex flex-wrap gap-2 text-sm"><strong>{node.name}</strong><span className="text-muted-foreground">{node.type}</span><code className="text-xs text-muted-foreground">{node.path}</code></div>{node.children?.length ? <div className="mt-1 border-l pl-3"><FieldTree nodes={node.children}/></div> : null}</li>)}</ul>;
}


export function IndexDetailPanel({ clusterId, name }: IndexDetailPanelProps) {
  const { t } = useTranslation('features');
  const detailQuery = useIndexDetail(clusterId, name);
  const detail = detailQuery.data;
  const stats = detail?.stats || {}; const prim = stats.primaries || {}; const docs = prim.docs || {}; const store = prim.store || {}; const indexing = prim.indexing || {}; const search = prim.search || {}; const segments = prim.segments || {};
  const typeRows = Object.entries(detail?.field_types || {}).map(([type, count]) => [type, String(count)]);
  const statItems: [string, React.ReactNode][] = [['Fields', detail?.field_count ?? '—'], [t("Documents"), docs.count ?? '—'], [t("Deleted docs"), docs.deleted ?? '—'], [t("Primary store"), formatBytes(store.size_in_bytes || 0)], [t("Segments"), segments.count ?? '—'], [t("Indexing ops"), indexing.index_total ?? '—'], [t("Search queries"), search.query_total ?? '—']];
  React.useEffect(() => { if (detailQuery.error) console.error(`Unable to load ${name}: ${detailQuery.error.message}`); }, [detailQuery.error, name]);
  if (detailQuery.isLoading) return <div className="p-8 text-center text-sm text-muted-foreground" role="status">{t("Loading index details…")}</div>;
  if (!detail) return <div className="p-8 text-center text-sm text-muted-foreground">{t("No index detail available.")}</div>;
  return <div className="index-detail space-y-4">
    {detailQuery.isFetching && <div className="text-xs text-muted-foreground">{t("Refreshing…")}</div>}
    <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-4">{statItems.map(([label, value]) => <div key={label} className="rounded-lg border p-3"><div className="text-xs text-muted-foreground">{label}</div><div className="mt-1 text-lg font-semibold tabular-nums">{value}</div></div>)}</div>
    <details open className="rounded-lg border"><summary className="cursor-pointer px-4 py-3 font-medium">{t("Field mapping ·")} {detail.field_count} {t("fields")}</summary><div className="grid gap-4 border-t p-4 lg:grid-cols-[2fr_1fr]"><div className="max-h-[28rem] overflow-auto"><FieldTree nodes={detail.fields || []}/></div><div><h4 className="mb-2 text-sm font-semibold">{t("Field types")}</h4><DataTable columns={[t("Type"), t("Count")]} rows={typeRows}/></div></div></details>
    <details className="rounded-lg border"><summary className="cursor-pointer px-4 py-3 font-medium">{t("Index settings")}</summary><div className="border-t p-4"><JsonBlock value={detail.settings}/></div></details>
    <details className="rounded-lg border"><summary className="cursor-pointer px-4 py-3 font-medium">{t("Aliases ·")} {Object.keys(detail.aliases || {}).length}</summary><div className="border-t p-4">{Object.keys(detail.aliases || {}).length ? <DataTable columns={[t("Alias"), t("Definition")]} rows={Object.entries(detail.aliases).map(([alias, value]) => [alias, <JsonBlock value={value}/>])}/> : <p className="text-sm text-muted-foreground">{t("No aliases")}</p>}</div></details>
    <details className="rounded-lg border"><summary className="cursor-pointer px-4 py-3 font-medium">{t("Index statistics")}</summary><div className="border-t p-4"><JsonBlock value={stats}/></div></details>
    <details className="rounded-lg border"><summary className="cursor-pointer px-4 py-3 font-medium">{t("Raw mapping JSON")}</summary><div className="border-t p-4"><JsonBlock value={detail.mapping}/></div></details>
  </div>;
}

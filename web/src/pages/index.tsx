import React, { Suspense, lazy, useEffect, useMemo, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { toast } from '@/components/ui/toast';
import { Activity, ArrowUp, ChevronLeft, ChevronRight, CircleGauge, Database, FileSearch, Layers3, Network, Plus, RefreshCw, Settings, SlidersHorizontal, Wrench, ShieldCheck, Zap, Cpu, Server } from 'lucide-react';
import { api } from '@/services/api';
import './style.less';
import '@/styles/product-experience.less';
const ClusterDialogs = lazy(() => import('@/components/ClusterDialogs'));
const IndexDetailPanel = lazy(() => import('@/features/indices').then(m => ({ default: m.IndexDetailPanel })));
const IndexStorageMap = lazy(() => import('@/features/indices').then(m => ({ default: m.IndexStorageMap })));
const ExplorerPanel = lazy(() => import('@/features/explorer').then(m => ({ default: m.ExplorerPanel })));
const InspectionPanel = lazy(() => import('@/features/inspections').then(m => ({ default: m.InspectionPanel })));
const DiagnosticsPanel = lazy(() => import('@/features/diagnostics').then(m => ({ default: m.DiagnosticsPanel })));
const DevToolsPanel = lazy(() => import('@/features/devtools').then(m => ({ default: m.DevToolsPanel })));
const PerformancePanel = lazy(() => import('@/features/performance').then(m => ({ default: m.PerformancePanel })));
const OfflineAnalysisPanel = lazy(() => import('@/features/offline-analysis').then(m => ({ default: m.OfflineAnalysisPanel })));
const SettingsPanel = lazy(() => import('@/features/settings').then(m => ({ default: m.SettingsPanel })));
const NodesPanel = lazy(() => import('@/features/nodes').then(m => ({ default: m.NodesPanel })));
const RuntimeProfilePanel = lazy(() => import('@/features/runtime-profile').then(m => ({ default: m.RuntimeProfilePanel })));
const FeatureFallback = () => { const { t } = useTranslation('common'); return <div className="feature-loading" role="status">{t('Loading module…')}</div>; };
import { useSettingsStore } from '@/shared/store/settings';
import { formatNumber, formatPercent } from '@/shared/lib/format';
const VirtualIndexTable = lazy(() => import('@/shared/components/VirtualIndexTable').then(m => ({ default: m.VirtualIndexTable })));
import { Button as ShadcnButton } from '@/components/ui/button';
import { Card as UiCard, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge as UiBadge } from '@/components/ui/badge';


function InspectionQuickStart({ onRun }: { onRun: () => Promise<void> }) {
  const { t } = useTranslation('common');
  const [running, setRunning] = useState(false);
  const run = async () => { if (running) return; setRunning(true); try { await onRun(); } finally { setRunning(false); } };
  return <UiCard className="inspection-card"><CardHeader><div className="quick-icon"><Zap size={18}/></div><CardTitle>{t('Inspection quick start')}</CardTitle></CardHeader><CardContent className="inspection-card-content"><h4>{t('Find the cause, not just the symptom.')}</h4><p>{t('Run checks for JVM pressure, shard sizing, disk watermarks, cluster allocation and index hygiene.')}</p><ShadcnButton type="button" className="overview-inspection-button" onClick={run} disabled={running}>{running ? t('Running…') : t('Run cluster inspection')}</ShadcnButton></CardContent></UiCard>;
}

export default function Home() {
  const { t } = useTranslation('common');
  const queryClient = useQueryClient();
  const [clusterId, setClusterId] = useState<number | undefined>();
  const [active, setActive] = useState('overview');
  const language = useSettingsStore(state => state.language);
  useEffect(() => { document.documentElement.lang = language; }, [language]);
  const themePreference = useSettingsStore(state => state.theme);
  const systemDark = typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches;
  const darkMode = themePreference === 'dark' || (themePreference === 'system' && systemDark);
  const layoutDensity = useSettingsStore(state => state.layout);
  const sidebarCollapsed = useSettingsStore(state => state.sidebarCollapsed);
  const setSidebarCollapsed = useSettingsStore(state => state.setSidebarCollapsed);
  const clustersQuery = useQuery({ queryKey: ['clusters'], queryFn: api.clusters });
  const clusters = clustersQuery.data ?? [];
  const overviewQuery = useQuery({ queryKey: ['cluster', clusterId, 'overview'], queryFn: () => api.overview(clusterId!), enabled: !!clusterId });
  const indicesQuery = useQuery({ queryKey: ['cluster', clusterId, 'indices'], queryFn: () => api.indices(clusterId!), enabled: !!clusterId });
  const overview = overviewQuery.data;
  const indices = indicesQuery.data ?? [];
  const largestIndices = useMemo(() => [...indices].sort((a, b) => b.store_bytes - a.store_bytes).slice(0, 5), [indices]);
  const [loading, setLoading] = useState(false);
  const [wizardOpen, setWizardOpen] = useState(false);
  const [authType, setAuthType] = useState('none');
  const [testing, setTesting] = useState(false);
  const [connectionError, setConnectionError] = useState<string | null>(null);
  const [inspectionFindings, setInspectionFindings] = useState<any | null>(null);
  const [selectedIndex, setSelectedIndex] = useState<string | undefined>();
  const [showBackToTop, setShowBackToTop] = useState(false);
  useEffect(() => { const update = () => setShowBackToTop(window.scrollY > 360); update(); window.addEventListener('scroll', update, { passive: true }); return () => window.removeEventListener('scroll', update); }, []);

  const refreshClusters = async () => {
    try { const rows = await queryClient.fetchQuery({ queryKey: ['clusters'], queryFn: api.clusters, staleTime: 0 }); if (!clusterId && rows.length) setClusterId(rows[0].id); }
    catch (e: any) { toast.error(e.message); }
  };
  useEffect(() => { refreshClusters(); }, []);
  useEffect(() => { if (clustersQuery.error) toast.error(clustersQuery.error.message); }, [clustersQuery.error]);
  useEffect(() => { if (overviewQuery.error) toast.error(t('Cluster query failed: {{message}}', { message: overviewQuery.error.message })); }, [overviewQuery.error]);

  const submitWizard = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const formElement = event.currentTarget;
    try {
      setConnectionError(null);
      const formData = new FormData(formElement);
      const values: Record<string, unknown> = Object.fromEntries(formData.entries());
      values.insecure_skip_verify = formData.has('insecure_skip_verify');
      setTesting(true);
      const saved = await api.createCluster(values);
      setClusterId(saved.id);
      toast.success(t('Cluster connected and saved'));
      setWizardOpen(false); setAuthType('none'); formElement.reset();
      await queryClient.invalidateQueries({ queryKey: ['clusters'] });
    } catch (e: any) { const detail = String(e?.message || t('Unknown error')); const rejectedAuth = /cluster returned 401|cluster returned 403/i.test(detail); const message = rejectedAuth || e?.status === 401 || e?.status === 403 ? t('The cluster rejected the credentials or permissions. Check the authentication settings. Details: {{message}}', { message: detail }) : e?.status === 502 ? t('The cluster is reachable only intermittently or rejected the request. Check the endpoint, network, proxy and cluster availability, then retry. Details: {{message}}', { message: detail }) : t('Unable to connect. Check the endpoint and network, then retry. Details: {{message}}', { message: e?.message || t('Unknown error') }); setConnectionError(message); }
    finally { setTesting(false); }
  };

  const runInspection = async () => {
    if (!clusterId) return;
    try { const result = await api.inspect(clusterId); setInspectionFindings(result); }
    catch (e: any) { toast.error(e?.status === 502 ? t('Inspection failed. The cluster did not respond in time. Check cluster health and retry.') : e.message || t('Inspection failed')); }
  };

  useEffect(() => { setLoading(overviewQuery.isFetching || indicesQuery.isFetching); }, [overviewQuery.isFetching, indicesQuery.isFetching]);

  const currentCluster = clusters.find(c => c.id === clusterId);
  const pageLabels: Record<string, string> = { overview: t('Overview'), nodes: t('Node Explorer'), indices: t('Indices'), explorer: t('Cluster Explorer'), shards: t('Shard Analyzer'), inspection: t('Inspections'), diagnostics: t('Diagnostics'), performance: t('Performance Analyzer'), 'offline-analysis': t('Offline Analysis'), devtools: t('DevTools'), 'runtime-profile': t('Runtime Profile'), settings: t('Global Settings') };
  const currentPageLabel = pageLabels[active] || t('Overview');
  const pageDescriptions: Record<string, string> = {
    overview: t('A live summary of cluster health, capacity and index footprint.'),
    nodes: t('Inspect node roles, resource pressure and thread-pool activity.'),
    indices: t('Explore index health, storage footprint and document distribution.'),
    explorer: t('Trace cluster topology, node resources and shard placement.'),
    shards: t('Investigate shard allocation, state, recovery and unassigned copies.'),
    inspection: t('Run guided checks for common Elasticsearch operational risks.'),
    diagnostics: t('Correlate findings with evidence and root-cause candidates.'),
    performance: t('Compare node-level runtime metrics and identify bottlenecks.'),
    'offline-analysis': t('Export evidence and analyze garbage-collection and slow logs.'),
    devtools: t('Execute Elasticsearch API requests with an interactive REST editor.'),
    'runtime-profile': t('Monitor Inspect process memory, goroutines and runtime activity.'),
    settings: t('Configure appearance, language and application behavior.'),
  };

  const navigationGroups = [
    { key: 'monitor', label: t('MONITOR'), items: [
      { key: 'overview', label: t('Overview'), icon: CircleGauge },
      { key: 'nodes', label: t('Node Explorer'), icon: Server },
      { key: 'indices', label: t('Indices'), icon: Database },
    ] },
    { key: 'analyze', label: t('ANALYZE'), items: [
      { key: 'explorer', label: t('Cluster Explorer'), icon: Layers3 },
      { key: 'shards', label: t('Shard Analyzer'), icon: Network },
      { key: 'inspection', label: t('Inspections'), icon: Zap },
      { key: 'diagnostics', label: t('Diagnostics'), icon: ShieldCheck },
      { key: 'performance', label: t('Performance Analyzer'), icon: Activity },
      { key: 'offline-analysis', label: t('Offline Analysis'), icon: FileSearch },
    ] },
    { key: 'tools', label: t('TOOLS'), items: [
      { key: 'devtools', label: t('DevTools'), icon: Wrench },
      { key: 'runtime-profile', label: t('Runtime Profile'), icon: Cpu },
    ] },
    { key: 'preferences', label: t('PREFERENCES'), items: [
      { key: 'settings', label: t('Settings'), icon: SlidersHorizontal },
    ] },
  ];

  return <div className={`app-shell ${layoutDensity === 'compact' ? 'layout-compact' : ''} ${darkMode ? 'theme-dark dark' : ''}`}>
    <a className="skip-to-content" href="#main-content">{t('Skip to content')}</a>
    <aside className={`app-sider ${sidebarCollapsed ? 'is-collapsed' : ''}`} style={{ width: sidebarCollapsed ? 72 : 248 }}>
      <div className={`brand ${sidebarCollapsed ? 'brand-collapsed' : ''}`}>
        <div className="brand-mark"><ShieldCheck size={19} /></div>
        {!sidebarCollapsed && <div><b>{t('Inspect')}</b><small>{t('Cluster observability')}</small></div>}
      </div>
      <nav className="app-menu" aria-label={t('Workspace navigation')}>
        {navigationGroups.map(group => <div className="app-menu-group" key={group.key} role="group" aria-label={group.label}>
          {!sidebarCollapsed && <div className="app-menu-group-label">{group.label}</div>}
          {group.items.map(({ key, label, icon: Icon }) => <button key={key} type="button" title={label} aria-label={label} aria-current={active === key ? 'page' : undefined} className={`app-menu-item ${active === key ? 'is-selected' : ''}`} onClick={() => setActive(key)}><span className={`app-menu-icon app-menu-icon-${key}`}><Icon size={16} strokeWidth={1.9}/></span>{!sidebarCollapsed && <span className="app-menu-item-label">{label}</span>}</button>)}
        </div>)}
      </nav>
      {!sidebarCollapsed && <>
        <div className="side-label cluster-label">{t('CONNECTIONS')} <ShadcnButton variant="ghost" size="sm" className="side-add-cluster" aria-label={t('Add cluster')} onClick={() => {setAuthType('none');setConnectionError(null);setWizardOpen(true);}}><Plus size={15}/></ShadcnButton></div>
        <div className="cluster-list">{clusters.map(c => <button key={c.id} type="button" className={`cluster-item ${clusterId===c.id?'selected':''}`} onClick={() => {setClusterId(c.id);setActive('overview');setSelectedIndex(undefined)}}><span className="cluster-dot"/><span className="cluster-name">{c.name}</span><span className="cluster-version">{c.version || ''}</span></button>)}{!clusters.length && <span className="empty-hint">{t('No clusters connected')}</span>}</div>
      </>}
      <div className={`sider-bottom ${sidebarCollapsed ? 'sider-bottom-collapsed' : ''}`}>
        {!sidebarCollapsed && <span className="copyright">© {new Date().getFullYear()} Inspect</span>}
        <span className="app-version" title={`${t('Version')} ${__APP_BUILD_INFO__.version}`} aria-label={`${t('Version')} ${__APP_BUILD_INFO__.version}`}>{__APP_BUILD_INFO__.version}</span>
      </div>
    </aside>
    <div className="app-main">
      <div className="topbar">
        <div className="topbar-navigation">
          <ShadcnButton variant="ghost" className="sidebar-toggle" onClick={() => setSidebarCollapsed(!sidebarCollapsed)} aria-label={sidebarCollapsed ? t("Expand sidebar") : t("Collapse sidebar")}>{sidebarCollapsed ? <ChevronRight/> : <ChevronLeft/>}</ShadcnButton>
          <div className="app-breadcrumb"><button type="button" onClick={() => setActive('overview')}>{t('Workspace')}</button><span>/</span>{active !== 'settings' && <><span>{currentCluster?.name || t('Cluster')}</span><span>/</span></>}<strong>{currentPageLabel}</strong></div>
        </div>
        <div className="topbar-actions">
          {currentCluster ? <div className="cluster-context">
            <span className="cluster-context-dot" />
            <div className="cluster-context-copy"><b>{currentCluster.name}</b><span>{/elasticsearch/i.test(currentCluster.distribution || '') ? 'Elasticsearch' : (currentCluster.distribution || 'Elasticsearch')}</span></div>
          </div> : <UiBadge variant="secondary" className="connection-state">{t('NO CLUSTER')}</UiBadge>}
          {active==='overview'&&<ShadcnButton variant="ghost" size="icon" className="topbar-refresh" title={t('Refresh')} aria-label={t('Refresh')} onClick={() => {refreshClusters(); if(clusterId) {queryClient.invalidateQueries({queryKey:['cluster',clusterId]});}}}><RefreshCw size={16}/></ShadcnButton>}
          <ShadcnButton onClick={() => {setAuthType('none');setConnectionError(null);setWizardOpen(true);}}><Plus size={15}/>{t('Add cluster')}</ShadcnButton>
        </div>
      </div>
    <main className="main-content" id="main-content" tabIndex={-1}>
      {!clusters.length && active !== 'settings' && active !== 'runtime-profile' ? <section className="welcome" aria-labelledby="welcome-title">
        <div className="welcome-main">
          <div className="welcome-copy">
            <div className="welcome-eyebrow"><span className="welcome-eyebrow-dot"/>{t('ELASTICSEARCH OBSERVABILITY')}</div>
            <h2 id="welcome-title">{t('Understand every layer of your cluster.')}</h2>
            <p className="welcome-description">{t('Connect an Elasticsearch, OpenSearch, or Easysearch cluster to explore health, nodes, shards, indices and performance from one focused workspace.')}</p>
            <div className="welcome-actions"><ShadcnButton size="lg" onClick={() => {setAuthType('none');setConnectionError(null);setWizardOpen(true);}}><Plus size={18}/>{t('Connect your first cluster')}</ShadcnButton><span className="welcome-note">{t('No agent required · Read-only inspection')}</span></div>
          </div>
          <div className="welcome-visual" aria-hidden="true">
            <div className="welcome-visual-grid"/>
            <div className="welcome-orbit welcome-orbit-outer"/><div className="welcome-orbit welcome-orbit-inner"/>
            <div className="welcome-link welcome-link-a"/><div className="welcome-link welcome-link-b"/><div className="welcome-link welcome-link-c"/>
            <div className="welcome-hub"><ShieldCheck size={25}/><span>{t('INSPECT')}</span></div>
            <div className="welcome-node welcome-node-a"><span className="welcome-node-icon"><Server size={16}/></span><span><b>{t('Nodes')}</b><small>{t('Resource health')}</small></span></div>
            <div className="welcome-node welcome-node-b"><span className="welcome-node-icon is-data"><Database size={16}/></span><span><b>{t('Indices')}</b><small>{t('Storage and shards')}</small></span></div>
            <div className="welcome-node welcome-node-c"><span className="welcome-node-icon is-performance"><Activity size={16}/></span><span><b>{t('Performance')}</b><small>{t('Runtime signals')}</small></span></div>
            <div className="welcome-visual-caption"><span className="welcome-caption-pulse"/>{t('One workspace · Full visibility')}</div>
          </div>
        </div>
        <div className="welcome-capabilities">
          <article><span className="welcome-capability-icon is-health"><ShieldCheck size={17}/></span><div><b>{t('See cluster health clearly')}</b><p>{t('Spot pressure and allocation issues before they become incidents.')}</p></div></article>
          <article><span className="welcome-capability-icon is-data"><Database size={17}/></span><div><b>{t('Understand your data')}</b><p>{t('Explore index footprints, shard placement and node distribution.')}</p></div></article>
          <article><span className="welcome-capability-icon is-performance"><Activity size={17}/></span><div><b>{t('Find performance bottlenecks')}</b><p>{t('Move from live metrics to actionable diagnostics and evidence.')}</p></div></article>
        </div>
      </section> : <div className="page-content" aria-busy={loading}>
        <div className="page-heading"><div><h2>{active==='overview'?t("Cluster overview"):active==='nodes'?t('Node Explorer'):active==='indices'?t("Index explorer"):active==='explorer'?t('Cluster Explorer'):active==='shards'?t('Shard Analyzer'):active==='inspection'?t("Cluster inspections"):active==='diagnostics'?t("Cluster diagnostics"):active==='performance'?t("Cluster performance"):active==='offline-analysis'?t("Export evidence and analyze GC logs"):active==='runtime-profile'?t('Runtime Profile'):active==='settings'?t('Global Settings'):t("Guided DevTools")}</h2><p className="page-subtitle">{pageDescriptions[active] || ''}</p></div></div>
        {active==='overview' && <>
          <div className="overview-stat-grid">{[
            [t("Nodes"), overview?.nodes, t("Cluster members")],
            [t('Indices'), overview?.indices, t("Open indices")],
            [t("Shards"), overview?.shards, t('{{count}} unassigned', { count: overview?.unassigned_shards || 0 })],
            [t("Documents"), formatNumber(overview?.docs || 0), t("Across all indices")],
          ].map(([label, value, hint]) => <UiCard key={String(label)} className="overview-stat-card"><CardContent className="overview-stat-content"><span>{label}</span><strong>{value ?? '—'}</strong><small>{hint}</small></CardContent></UiCard>)}</div>
          <div className="overview-main-grid">
            <UiCard><CardHeader><div className="overview-card-heading"><CardTitle>{t('Cluster health')}</CardTitle><UiBadge variant={overview?.status === 'green' ? 'success' : overview?.status === 'yellow' ? 'warning' : 'destructive'}>{overview?.status || 'unknown'}</UiBadge></div></CardHeader><CardContent>
              <div className="overview-progress-grid"><div><div className="metric-label">{t("JVM heap usage")} <b>{formatPercent(overview?.heap_percent || 0)}</b></div><div className="metric-track"><span style={{width: `${Math.min(100, overview?.heap_percent || 0)}%`}} className={(overview?.heap_percent || 0) >= 80 ? 'is-warning' : ''}/></div></div><div><div className="metric-label">{t("Disk usage")} <b>{formatPercent(overview?.disk_percent || 0)}</b></div><div className="metric-track"><span style={{width: `${Math.min(100, overview?.disk_percent || 0)}%`}} className={(overview?.disk_percent || 0) >= 90 ? 'is-warning' : ''}/></div></div></div>
              <div className="health-grid"><div><small>{t('Active shards')}</small><b>{overview?.active_shards ?? '—'}</b></div><div><small>{t('Relocating')}</small><b>{overview?.relocating_shards ?? '—'}</b></div><div><small>{t('Initializing')}</small><b>{overview?.initializing_shards ?? '—'}</b></div><div><small>{t('Data nodes')}</small><b>{overview?.data_nodes ?? '—'}</b></div></div>
            </CardContent></UiCard>
            <InspectionQuickStart onRun={runInspection}/>
          </div>
          <Suspense fallback={<FeatureFallback/>}><IndexStorageMap clusterId={clusterId!} indices={indices}/></Suspense>
          <UiCard className="table-card"><CardHeader><div className="overview-card-heading"><CardTitle className="largest-indices-title"><Database size={16}/>{t('Largest indices')}</CardTitle><ShadcnButton variant="link" onClick={()=>setActive('indices')}>{t('View all indices →')}</ShadcnButton></div></CardHeader><CardContent><Suspense fallback={<FeatureFallback/>}><VirtualIndexTable data={largestIndices} height={260} compact storageKey="overview-largest-indices-v2"/></Suspense></CardContent></UiCard>
        </>}
        {active==='nodes' && <Suspense fallback={<FeatureFallback/>}><NodesPanel clusterId={clusterId!}/></Suspense>}
        {active==='indices' && <>
          <Suspense fallback={<FeatureFallback/>}><IndexStorageMap clusterId={clusterId!} indices={indices}/></Suspense>
          <UiCard className="table-card"><CardHeader><CardTitle>{t("Indices")}</CardTitle></CardHeader><CardContent><Suspense fallback={<FeatureFallback/>}><VirtualIndexTable data={indices} onSelect={record => setSelectedIndex(record.name)} compact={layoutDensity === 'compact'}/></Suspense>{selectedIndex && <div className="virtual-index-detail"><div className="virtual-index-detail-heading"><strong>{selectedIndex}</strong><ShadcnButton variant="ghost" onClick={() => setSelectedIndex(undefined)}>{t('Close')}</ShadcnButton></div><Suspense fallback={<FeatureFallback/>}><IndexDetailPanel clusterId={clusterId!} name={selectedIndex}/></Suspense></div>}</CardContent></UiCard>
        </>}
        {active==='explorer' && <Suspense fallback={<FeatureFallback/>}><ExplorerPanel clusterId={clusterId!} mode="cluster"/></Suspense>}
        {active==='shards' && <Suspense fallback={<FeatureFallback/>}><ExplorerPanel clusterId={clusterId!} mode="shards"/></Suspense>}
        {active==='inspection' && <Suspense fallback={<FeatureFallback/>}><InspectionPanel clusterId={clusterId!} onRun={runInspection}/></Suspense>}
        {active==='diagnostics' && <Suspense fallback={<FeatureFallback/>}><DiagnosticsPanel clusterId={clusterId!}/></Suspense> }
        {active==='performance' && <Suspense fallback={<FeatureFallback/>}><PerformancePanel clusterId={clusterId!}/></Suspense> }
        {active==='offline-analysis' && currentCluster && <Suspense fallback={<FeatureFallback/>}><OfflineAnalysisPanel cluster={currentCluster}/></Suspense>}
        {active==='devtools' && <Suspense fallback={<FeatureFallback/>}><DevToolsPanel clusterId={clusterId!}/></Suspense>}
        {active==='runtime-profile' && <Suspense fallback={<FeatureFallback/>}><RuntimeProfilePanel/></Suspense>}
        {active==='settings' && <Suspense fallback={<FeatureFallback/>}><SettingsPanel/></Suspense>}
      </div>}
    </main></div>
    {showBackToTop && <button type="button" className="back-to-top" onClick={() => window.scrollTo({ top: 0, behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })} aria-label={t('Back to top')} title={t('Back to top')}><ArrowUp size={18}/></button>}
    <Suspense fallback={null}><ClusterDialogs wizardOpen={wizardOpen} setWizardOpen={setWizardOpen} authType={authType} setAuthType={setAuthType} testing={testing} connectionError={connectionError} onWizardSubmit={submitWizard} inspectionFindings={inspectionFindings} setInspectionFindings={setInspectionFindings}/></Suspense>
  </div>;
}

import { expect, test } from '@playwright/test';

test.beforeEach(async ({ page }) => {
  await page.request.post(`${mockURL}/__mock/status`, { data: { status: 'green' } });
  const clusters = await page.request.get('http://127.0.0.1:18082/api/clusters');
  if (clusters.ok()) { for (const cluster of await clusters.json()) await page.request.delete(`http://127.0.0.1:18082/api/clusters/${cluster.id}`); }
});

const mockURL = 'http://127.0.0.1:19200';
async function setHealth(page: import('@playwright/test').Page, status: 'green'|'yellow'|'red') {
  await page.request.post(`${mockURL}/__mock/status`, { data: { status } });
  const refresh = page.waitForResponse(response => response.url().includes('/api/clusters/') && response.url().endsWith('/overview') && response.status() === 200);
  await page.getByRole('button', { name: /Refresh/i }).click();
  await refresh;
}

async function connectMock(page: import('@playwright/test').Page) {
  await page.goto('/');
  await page.locator('.topbar-actions').getByRole('button', { name: /Add cluster/i }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  const name = dialog.getByPlaceholder(/Production cluster/i);
  await expect(name).toBeFocused();
  await name.fill('Inspect E2E ES');
  await dialog.locator('input[name="endpoint"]').fill(mockURL);
  await dialog.getByRole('button', { name: /Test & connect/i }).click();
  await expect(dialog).toBeHidden({ timeout: 15000 });
  await expect(page.getByText('Inspect E2E ES').first()).toBeVisible();
}


test('runtime profile is available without a cluster and streams process resource samples', async ({ page }) => {
  let sample = 0;
  await page.route('**/api/runtime/profile', route => {
    const current = sample++;
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ enabled: true, snapshot: { timestamp: new Date(Date.now() + current * 2000).toISOString(), go_version: 'go1.27.5', goroutines: 42 + current, gomaxprocs: 8, cgo_calls: 3, heap_alloc_bytes: 32 * 1024 * 1024, heap_inuse_bytes: 36 * 1024 * 1024, heap_sys_bytes: 64 * 1024 * 1024, stack_inuse_bytes: 2 * 1024 * 1024, stack_sys_bytes: 4 * 1024 * 1024, sys_bytes: 80 * 1024 * 1024, total_alloc_bytes: 120 * 1024 * 1024 + current * 2 * 1024 * 1024, mallocs: 10000, frees: 8000, num_gc: 12, gc_cpu_fraction: 0.002, process_cpu_seconds: 10.5 + current * 0.5, process_rss_bytes: 96 * 1024 * 1024 } }) });
  });
  await page.goto('/');
  await page.getByRole('button', { name: /Runtime Profile/i }).click();
  await expect(page.getByText('Live process monitor')).toBeVisible();
  await expect(page.getByText('42', { exact: true })).toBeVisible();
  await expect(page.getByText('96.0 MB', { exact: true })).toBeVisible();
  await expect(page.getByText('32.0 MB', { exact: true })).toBeVisible();
  const cpuMetric = page.locator('article').filter({ hasText: 'Process CPU' }).locator('strong');
  const allocationMetric = page.locator('article').filter({ hasText: 'Allocation rate' }).locator('strong');
  await expect(cpuMetric).toHaveText(/\d+\.\d+%/, { timeout: 7000 });
  await expect(allocationMetric).toHaveText(/\d.*\/s$/, { timeout: 7000 });
});

test('first-run workspace is discoverable, keyboard accessible and responsive in both themes', async ({ page }) => {
  await page.addInitScript(() => { const current = JSON.parse(localStorage.getItem('inspect-preferences') || '{}'); localStorage.setItem('inspect-preferences', JSON.stringify({ ...current, theme: 'dark', language: 'en-US' })); });
  await page.goto('/');
  await expect(page.locator('.app-sider')).not.toHaveClass(/is-collapsed/);
  await expect(page.getByText('MONITOR', { exact: true })).toBeVisible();
  await expect(page.getByText('ANALYZE', { exact: true })).toBeVisible();
  await expect(page.getByText('TOOLS', { exact: true })).toBeVisible();
  await expect(page.getByText('PREFERENCES', { exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Understand every layer of your cluster.' })).toBeVisible();
  await expect(page.locator('.welcome-capabilities article')).toHaveCount(3);
  const darkHero = await page.locator('.welcome-main').evaluate(element => getComputedStyle(element).backgroundImage);
  expect(darkHero).toContain('rgb(17, 27, 43)');

  await page.keyboard.press('Tab');
  await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.locator('#main-content')).toBeFocused();

  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator('.app-sider')).toHaveCSS('width', '64px');
  await expect(page.getByRole('button', { name: 'Overview' })).toBeVisible();
  await expect(page.locator('.welcome-main')).toBeVisible();
  const mobileGeometry = await page.evaluate(() => ({ viewport: window.innerWidth, document: document.documentElement.scrollWidth }));
  expect(mobileGeometry.document).toBeLessThanOrEqual(mobileGeometry.viewport);

  await page.setViewportSize({ width: 1280, height: 800 });
  await page.getByRole('button', { name: 'Collapse sidebar' }).click();
  await expect(page.locator('.app-sider')).toHaveClass(/is-collapsed/);
  await page.reload();
  await expect(page.locator('.app-sider')).toHaveClass(/is-collapsed/);
});

test('cluster connection, health states, indices, mapping, shards and recovery', async ({ page }) => {
  await page.route('**/api/clusters/*/nodes', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify([
    { id:'node-a-id', name:'node-a', roles:['master','data','ingest'], heap_percent:42.5, cpu_percent:18.2, disk_percent:61.3, thread_pool_queue:2, thread_pool_active:4, thread_pool_rejected:0 },
    { id:'node-b-id', name:'node-b', roles:['data','ingest'], heap_percent:83.1, cpu_percent:76.4, disk_percent:91.2, thread_pool_queue:18, thread_pool_active:12, thread_pool_rejected:7 },
  ]) }));
  await connectMock(page);
  await expect(page.getByText('A live summary of cluster health, capacity and index footprint.')).toBeVisible();
  const navLabels = await page.locator('.app-menu-item').evaluateAll(items => items.slice(0,3).map(item => item.getAttribute('title')));
  expect(navLabels).toEqual(['Overview','Node Explorer','Indices']);
  await page.locator('.app-menu-item').nth(1).click();
  await expect(page.getByText('Live cluster node inventory')).toBeVisible();
  await expect(page.getByText('Inspect node roles, resource pressure and thread-pool activity.')).toBeVisible();
  await expect(page.getByText('node-a', { exact:true })).toBeVisible();
  await expect(page.getByText('node-b', { exact:true })).toBeVisible();
  await expect(page.getByText('83.1%', { exact:true })).toBeVisible();
  await page.locator('.app-menu-item').nth(0).click();
  await expect(page.locator('.cluster-context-copy span')).toHaveText('Elasticsearch');
  await expect(page.locator('.cluster-context-copy span')).not.toContainText(/compatible|8\.17\.0/i);
  await expect(page.getByText('green', { exact: true }).first()).toBeVisible();
  await setHealth(page, 'yellow');
  await expect(page.getByText('yellow', { exact: true }).first()).toBeVisible();
  await setHealth(page, 'red');
  await expect(page.getByText('red', { exact: true }).first()).toBeVisible();
  await setHealth(page, 'green');

  await page.getByRole('button', { name: /^Indices$/i }).click();
  const indexTable = page.getByRole('region', { name: /Index table/i });
  await expect(indexTable.getByText('metrics-large', { exact: true })).toBeVisible();
  await expect(indexTable.getByText('250,000,000', { exact: true })).toBeVisible();
  await expect(indexTable.getByText('empty-index', { exact: true })).toBeVisible();
  await expect(indexTable.getByText('orders-unassigned', { exact: true })).toBeVisible();
  const indexHeaders = indexTable.locator('thead th');
  const firstIndexRow = indexTable.locator('tbody tr[data-index]').first();
  await expect(indexHeaders).toHaveCount(9);
  await expect(firstIndexRow.locator('td')).toHaveCount(9);
  const indexSortButton = indexTable.getByRole('button', { name: /Sort column: Index/i });
  await indexSortButton.click();
  await expect(indexTable.locator('thead th').first()).toHaveAttribute('aria-sort', 'ascending');
  const ascendingFirstName = await indexTable.locator('tbody tr[data-index]').first().locator('td').first().textContent();
  await indexSortButton.click();
  await expect(indexTable.locator('thead th').first()).toHaveAttribute('aria-sort', 'descending');
  await expect(indexTable.locator('tbody tr[data-index]').first().locator('td').first()).not.toHaveText(ascendingFirstName || '');
  const headerAndCellWidths = await Promise.all([indexHeaders.all(), firstIndexRow.locator('td').all()]).then(async ([headers, cells]) => Promise.all(headers.map(async (header, index) => {
    const headerBox = await header.boundingBox();
    const cellBox = await cells[index].boundingBox();
    return { headerX: headerBox!.x, cellX: cellBox!.x, headerWidth: headerBox!.width, cellWidth: cellBox!.width };
  })));
  for (const column of headerAndCellWidths) {
    expect(Math.abs(column.headerX - column.cellX)).toBeLessThan(1);
    expect(Math.abs(column.headerWidth - column.cellWidth)).toBeLessThan(1);
  }
  await page.locator('.virtual-index-row').filter({ hasText: 'logs-2026.12' }).locator('td.is-selectable').evaluate(element => element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true })));
  await expect(page.locator('.virtual-index-detail')).toBeVisible();
  await expect(page.getByText(/Field mapping/i).first()).toBeVisible({ timeout: 10000 });
  await expect(page.getByText(/Raw mapping JSON/i)).toBeVisible();
  await page.getByRole('button', { name: /Columns/i }).click();
  await expect(page.getByRole('dialog', { name: /Visible columns/i })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog', { name: /Visible columns/i })).toHaveCount(0);

  await page.getByRole('button', { name: /Shard Analyzer/i }).click();
  await expect(page.getByText(/UNASSIGNED|未分配/i).first()).toBeVisible({ timeout: 10000 });
  const shardControls = page.locator('.shard-analyzer-controls');
  const shardIndexFilter = shardControls.getByRole('textbox', { name: 'Index' });
  const shardNodeFilter = shardControls.getByRole('textbox', { name: 'Node' });
  const shardStateFilter = shardControls.getByRole('button', { name: 'State', exact: true });
  await expect(shardIndexFilter).toBeVisible();
  await expect(shardNodeFilter).toBeVisible();
  await expect(shardStateFilter).toBeVisible();
  const desktopIndexBox = await shardIndexFilter.boundingBox();
  const desktopNodeBox = await shardNodeFilter.boundingBox();
  const desktopStateBox = await shardStateFilter.boundingBox();
  expect(desktopIndexBox).not.toBeNull();
  expect(desktopNodeBox).not.toBeNull();
  expect(desktopStateBox).not.toBeNull();
  expect(desktopIndexBox!.x + desktopIndexBox!.width).toBeLessThanOrEqual(desktopNodeBox!.x + 1);
  expect(desktopNodeBox!.x + desktopNodeBox!.width).toBeLessThanOrEqual(desktopStateBox!.x + 1);
  await page.setViewportSize({ width: 390, height: 844 });
  for (const control of [shardIndexFilter, shardNodeFilter, shardStateFilter]) {
    const box = await control.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.x + box!.width).toBeLessThanOrEqual(390);
  }
  await page.setViewportSize({ width: 1920, height: 1000 });
  const wideFill = await page.locator('.virtual-shard-scroll').evaluate(element => ({ client: element.clientWidth, table: element.querySelector('table')!.getBoundingClientRect().width, first: element.querySelector('thead th')!.getBoundingClientRect().width }));
  expect(Math.abs(wideFill.client-wideFill.table)).toBeLessThanOrEqual(2);
  expect(wideFill.first).toBeGreaterThan(240);
  await page.setViewportSize({ width: 1280, height: 800 });
  const shardRefresh = page.getByRole('button', { name: /Refresh topology/i });
  await expect(shardRefresh).toBeVisible();
  await expect(shardRefresh).not.toContainText(/Refresh/i);
  const shardScroll = page.locator('.virtual-shard-scroll');
  const shardTable = page.locator('.virtual-shard-grid');
  await expect(shardTable).toBeVisible();
  const tableFill = await shardScroll.evaluate(element => ({ client: element.clientWidth, table: element.querySelector('table')!.getBoundingClientRect().width }));
  expect(tableFill.table).toBeGreaterThanOrEqual(tableFill.client - 2);
  const shardHeaders = page.locator('.virtual-shard-grid thead th');
  const shardFirstRow = page.locator('.virtual-shard-grid tbody tr[data-index]').first();
  await expect(shardFirstRow).toBeVisible();
  const shardCells = shardFirstRow.locator('td');
  await expect(shardCells).toHaveCount(await shardHeaders.count());
  const shardGeometry = await Promise.all([shardHeaders.all(), shardCells.all()]).then(async ([headers, cells]) => Promise.all(headers.map(async (header, index) => {
    const h = await header.boundingBox(); const c = await cells[index].boundingBox();
    return { hx: h!.x, cx: c!.x, hw: h!.width, cw: c!.width };
  })));
  for (const column of shardGeometry) { expect(Math.abs(column.hx-column.cx)).toBeLessThan(1); expect(Math.abs(column.hw-column.cw)).toBeLessThan(1); }
  const summaryBeforeSort = await page.locator('.explorer-stat-grid').boundingBox();
  await page.route('**/api/clusters/*/explorer/shards*', async route => { const response = await route.fetch(); await new Promise(resolve => setTimeout(resolve, 350)); await route.fulfill({ response }); });
  const indexSort = page.locator('.virtual-shard-sort').filter({ hasText: 'Index' });
  await indexSort.click();
  await expect(shardScroll).toHaveAttribute('aria-busy', 'true');
  await expect(shardScroll).toHaveAttribute('aria-busy', 'false', { timeout: 10000 });
  const summaryAfterSort = await page.locator('.explorer-stat-grid').boundingBox();
  expect(Math.abs(summaryBeforeSort!.y-summaryAfterSort!.y)).toBeLessThan(1);
  const shardColumnSettings = page.getByRole('button', { name: /Column settings/i });
  await expect(shardColumnSettings).toBeVisible();
  await expect(shardColumnSettings).not.toContainText(/Column|Columns/i);
  await shardColumnSettings.click();
  await expect(page.getByRole('dialog', { name: /Visible columns/i })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: /Cluster Explorer/i }).click();
  await expect(page.getByText('Live topology snapshot')).toBeVisible();
  await expect(page.locator('.explorer-stat-grid .explorer-stat-card')).toHaveCount(4);
  await expect(page.getByText(/mock-node-1|Node/i).first()).toBeVisible({ timeout: 10000 });
  await page.getByRole('button', { name: /Shard Analyzer/i }).click();
  await expect(page.getByText('Shard allocation snapshot')).toBeVisible();
  await expect(page.locator('.explorer-stat-grid .explorer-stat-card')).toHaveCount(4);
  await expect(page.getByText(/Active recoveries/i)).toBeVisible();
  await expect(page.getByText('logs-2026.12', { exact: true }).last()).toBeVisible();
});


test('Diagnostics history grids page, filter and preserve high-water snapshots', async ({ page }) => {
  const pageRequests: Array<{ path: string; page: string | null; snapshot: string | null; q: string | null; sort: string | null; order: string | null; stateFilter: string | null }> = [];
  const pageRows = (kind: string, query: URL) => {
    const current = Number(query.searchParams.get('page') || '1');
    const snapshot = Number(query.searchParams.get('snapshot') || '21');
    pageRequests.push({ path: query.pathname, page: query.searchParams.get('page'), snapshot: query.searchParams.get('snapshot'), q: query.searchParams.get('q'), sort: query.searchParams.get('sort'), order: query.searchParams.get('order'), stateFilter: query.searchParams.get('filter.state.eq') });
    const rows = Array.from({ length: 21 }, (_, index) => {
      const id = index + 1;
      if (kind === 'history') return { id, cluster_id: 1, generated_at: new Date(Date.UTC(2026, 11, 22, 0, id)).toISOString(), finding_count: id % 5, summary: { critical: id % 3, warning: id % 2, info: 0 }, report: { findings: [] } };
      if (kind === 'interventions') return { id, cluster_id: 1, root_cause_id: `root-${id}`, occurred_at: new Date(Date.UTC(2026, 11, 22, 0, id)).toISOString(), title: `Intervention ${id}`, action: 'Reduce query concurrency', notes: '' };
      if (kind === 'alerts') return { id, cluster_id: 1, dedupe_key: `rule:${id}`, rule_code: 'RULE_TEST', entity_id: `node-${id}`, severity: id % 2 ? 'warning' : 'critical', title: `Alert ${id}`, summary: `Alert summary ${id}`, state: id % 2 ? 'firing' : 'resolved', pending_count: 0, first_seen_at: new Date().toISOString(), last_seen_at: new Date().toISOString(), updated_at: new Date().toISOString() };
      if (kind === 'events') return { id, alert_id: id, cluster_id: 1, dedupe_key: `rule:${id}`, transition: id % 2 ? 'firing' : 'resolved', occurred_at: new Date().toISOString(), summary: `Transition ${id}`, severity: 'warning', title: `Event ${id}`, entity_id: `node-${id}`, data_quality_status: 'complete', window_start: new Date().toISOString(), window_end: new Date().toISOString() };
      if (kind === 'deliveries') return { id, event_id: id, cluster_id: 1, dedupe_key: `rule:${id}`, transition: 'firing', summary: `Delivery ${id}`, severity: 'warning', title: `Delivery ${id}`, entity_id: `node-${id}`, data_quality_status: 'complete', status: id % 2 ? 'sent' : 'failed', attempts: 1, next_attempt_at: new Date().toISOString(), created_at: new Date().toISOString(), updated_at: new Date().toISOString(), last_error: `Delivery ${id}` };
      return { id, cluster_id: 1, root_cause_id: `root-${id}`, kind: 'jvm', outcome: id % 2 ? 'confirmed' : 'inconclusive', predicted_confidence: 0.8, notes: `Review ${id}`, reviewed_at: new Date().toISOString() };
    });
    return { items: rows.slice((current - 1) * 20, current * 20), total: 21, page: current, page_size: 20, snapshot };
  };
  await page.route('**/api/clusters/*/diagnostics', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ cluster_id: 1, generated_at: new Date().toISOString(), summary: { critical: 0, warning: 0, info: 0 }, findings: [], root_causes: [], recommendations: [] }) }));
  await page.route('**/api/clusters/*/diagnostics/rules', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ cluster_id: 1, rules: {} }) }));
  await page.route('**/api/clusters/*/diagnostics/rules/catalog', route => route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }));
  await page.route('**/api/diagnostics/knowledge-base', route => route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }));
  await page.route('**/api/clusters/*/diagnostics/schedule', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ cluster_id: 1, enabled: false, interval_seconds: 300 }) }));
  for (const [suffix, kind] of [['diagnostics/history', 'history'], ['diagnostics/interventions', 'interventions'], ['alerts/events', 'events'], ['alerts/notifications', 'deliveries'], ['diagnostics/root-causes/reviews', 'reviews'], ['alerts', 'alerts']] as const) {
    await page.route(`**/api/clusters/*/${suffix}*`, route => {
      const url = new URL(route.request().url());
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(pageRows(kind, url)) });
    });
  }
  await connectMock(page);
  await page.locator('.app-menu-item[title="Diagnostics"]').click();
  await expect(page.getByRole('tablist', { name: 'Diagnostics sections' })).toBeVisible();
  // The root-cause review list is available from the current findings view.
  const reviewGrid = page.locator('.ui-data-grid').first();
  await expect(reviewGrid).toBeVisible();
  await expect(reviewGrid.getByText('Review 1', { exact: true })).toBeVisible();
  await reviewGrid.getByRole('button', { name: 'Next' }).click();
  await expect(reviewGrid.getByText('Review 21', { exact: true })).toBeVisible();
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/diagnostics/root-causes/reviews') && item.page === '2' && item.snapshot === '21')).toBeTruthy();

  await page.getByRole('tab', { name: /History/ }).click();
  const historyGrid = page.locator('.ui-data-grid').nth(0);
  await expect(historyGrid.getByText('#1', { exact: true })).toBeVisible();
  await historyGrid.getByRole('button', { name: 'Next' }).click();
  await expect(historyGrid.getByText('#21', { exact: true })).toBeVisible();
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/diagnostics/history') && item.page === '2' && item.snapshot === '21')).toBeTruthy();
  const interventionGrid = page.locator('.ui-data-grid').nth(1);
  await expect(interventionGrid.getByText('Intervention 1', { exact: true })).toBeVisible();
  await interventionGrid.getByRole('button', { name: 'Next' }).click();
  await expect(interventionGrid.getByText('Intervention 21', { exact: true })).toBeVisible();
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/diagnostics/interventions') && item.page === '2' && item.snapshot === '21')).toBeTruthy();

  await page.getByRole('tab', { name: /Alerts & notifications/ }).click();
  const alertGrid = page.locator('.ui-data-grid').nth(0);
  await expect(alertGrid.getByText('Alert summary 1', { exact: true })).toBeVisible();
  await alertGrid.getByRole('button', { name: 'Next' }).click();
  await expect(alertGrid.getByText('Alert summary 21', { exact: true })).toBeVisible();
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/alerts') && item.page === '2' && item.snapshot === '21')).toBeTruthy();
  const eventGrid = page.locator('.ui-data-grid').nth(1);
  await expect(eventGrid.getByText('Transition 1', { exact: true })).toBeVisible();
  await eventGrid.getByRole('button', { name: 'Next' }).click();
  await expect(eventGrid.getByText('Transition 21', { exact: true })).toBeVisible();
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/alerts/events') && item.page === '2' && item.snapshot === '21')).toBeTruthy();
  const deliveryGrid = page.locator('.ui-data-grid').nth(2);
  await expect(deliveryGrid.getByText('Delivery 1', { exact: true })).toBeVisible();
  await deliveryGrid.getByRole('button', { name: 'Next' }).click();
  await expect(deliveryGrid.getByText('Delivery 21', { exact: true })).toBeVisible();
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/alerts/notifications') && item.page === '2' && item.snapshot === '21')).toBeTruthy();

  // Filter input changes must restart the snapshot instead of reusing a stale one.
  const search = alertGrid.getByRole('textbox', { name: 'Search' });
  await search.fill('node-2');
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/alerts') && item.page === '1' && item.snapshot === null && item.q === 'node-2')).toBeTruthy();
  await alertGrid.getByRole('button', { name: 'State', exact: true }).click();
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/alerts') && item.page === '1' && item.snapshot === null && item.sort === 'state' && item.order === 'asc')).toBeTruthy();
  await alertGrid.locator('summary[aria-label="Filter state"]').click();
  await alertGrid.locator('.ui-data-grid-filter-option').filter({ hasText: 'Firing' }).click({ force: true });
  await expect.poll(() => pageRequests.some(item => item.path.endsWith('/alerts') && item.page === '1' && item.snapshot === null && item.stateFilter === 'firing')).toBeTruthy();
});

test('DevTools uses a Kibana-style editor with REST and request-body completion', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('inspect-preferences', JSON.stringify({ theme: 'dark' })));
  await connectMock(page);
  await expect(page.locator('.app-version')).toHaveText(/^v\d+\.\d+\.\d+/);
  await page.getByRole('button', { name: /DevTools|开发者工具/i }).click();
  const buildInfo = page.locator('.devtools-build-info');
  await expect(buildInfo.locator('summary')).toContainText('Build information');
  await buildInfo.locator('summary').click();
  await expect(buildInfo).toContainText('Build time');
  await expect(buildInfo).toContainText('Git commit');
  await expect(buildInfo).toContainText('Git branch');
  await expect(buildInfo).toContainText('Go version');
  await expect(buildInfo).toContainText('Build platform');
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await buildInfo.getByRole('button', { name: /Copy build information/i }).click();
  const buildText = await page.evaluate(() => navigator.clipboard.readText());
  expect(buildText).toContain('Git commit:');
  expect(buildText).toContain('Build time:');
  await page.route('**/api/health', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ status: 'ok', version: '0.2.0-test' }) }));
  await page.route('**/api/runtime/profile', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ enabled: true, snapshot: { timestamp: new Date().toISOString(), go_version: 'go1.27.5', goroutines: 12, gomaxprocs: 4, heap_alloc_bytes: 1024, process_rss_bytes: 2048 } }) }));
  const reportDownload = page.waitForEvent('download');
  await buildInfo.getByRole('button', { name: /Export diagnostic report/i }).click();
  const reportFile = await reportDownload;
  const reportPath = await reportFile.path();
  const report = JSON.parse(await (await import('node:fs/promises')).readFile(reportPath!, 'utf8'));
  expect(report.report.format).toBe('esinspector-diagnostic-report');
  expect(report.application.build.commit).toBeTruthy();
  expect(report.application.browser.user_agent).toContain('Chrome');
  expect(report.service.version).toBe('0.2.0-test');
  expect(report.service.runtime.go_version).toBe('go1.27.5');
  expect(report.connected_cluster.version).toBe('8.15.0');
  expect(report.privacy.credentials_included).toBe(false);
  expect(JSON.stringify(report)).not.toContain('\"password\":');
  expect(JSON.stringify(report)).not.toContain('\"api_key\":');
  const editor = page.locator('.inspect-console-editor .monaco-editor');
  await expect(editor).toBeVisible({ timeout: 20000 });
  const editorBackground = await editor.locator('.monaco-editor-background').evaluate(element => getComputedStyle(element).backgroundColor);
  expect(editorBackground).not.toBe('rgb(255, 255, 255)');
  await expect(editor).toHaveClass(/vs-dark/);
  await expect(page.getByRole('button', { name: /Run request/i })).toBeVisible();
  await expect(page.locator('.devtools-request-actions')).toBeVisible();
  const requestToolbarBox = await page.locator('.devtools-request-actions').boundingBox();
  const editorBox = await page.locator('.inspect-console-editor').boundingBox();
  expect(requestToolbarBox!.y + requestToolbarBox!.height).toBeLessThan(editorBox!.y);
  await expect(page.getByRole('button', { name: /Audit log/i })).toBeVisible();
  await page.getByRole('button', { name: /Audit log/i }).click();
  await expect(page.locator('.devtools-inspector-drawer')).toContainText('No operation attempts recorded');
  await expect(page.locator('.devtools-inspector-drawer')).toContainText('Read-only requests are listed under Recent requests');
  const auditDrawer = await page.locator('.devtools-inspector-drawer').boundingBox();
  const executeButton = await page.getByRole('button', { name: /Run request/i }).boundingBox();
  expect(auditDrawer!.y+auditDrawer!.height).toBeLessThan(executeButton!.y);
  await page.getByRole('button', { name: /Close/i }).click();
  await page.locator('.devtools-request-menu > summary').click();
  await expect(page.getByRole('button', { name: /Format JSON/i })).toBeVisible();
  await expect(page.getByRole('button', { name: /Copy as cURL/i })).toBeVisible();
  await expect(page.getByRole('button', { name: /Fullscreen/i })).toBeVisible();
  await expect(page.getByRole('button', { name: /Recent requests/i })).toBeVisible();
  await page.getByRole('button', { name: /Fullscreen/i }).click();
  await expect(page.locator('.devtools-layout')).toHaveClass(/is-fullscreen/);
  await expect(page.getByRole('button', { name: /Exit fullscreen/i })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('.devtools-layout')).not.toHaveClass(/is-fullscreen/);
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.getByRole('button', { name: /Copy as cURL/i }).click();
  const curlCommand = await page.evaluate(() => navigator.clipboard.readText());
  expect(curlCommand).toContain('http://127.0.0.1:19200');
  expect(curlCommand).toContain('/_cluster/health');
  const editorAssets = await page.evaluate(() => performance.getEntriesByType('resource').map(entry => entry.name).filter(url => url.toLowerCase().includes('monaco') || url.includes('/vs/loader.js')));
  expect(editorAssets.length).toBeGreaterThan(0);
  expect(await page.evaluate(urls => urls.every(url => new URL(url).origin === window.location.origin), editorAssets)).toBe(true);

  await editor.click({ position: { x: 100, y: 20 } });
  await page.keyboard.press('Control+A');
  await page.keyboard.type('GET /_cat');
  await page.keyboard.press('Control+Space');
  await expect(page.getByRole('listbox', { name: 'Suggest' })).toBeVisible({ timeout: 10000 });
  await expect(page.getByText('/_cat/indices', { exact: true }).first()).toBeVisible();

  await page.keyboard.press('Escape');
  await editor.click({ position: { x: 100, y: 20 } });
  await page.keyboard.press('Control+A');
  await page.keyboard.type('GET /logs');
  await page.keyboard.press('Control+Space');
  await expect(page.getByText('logs-2026.12', { exact: true }).first()).toBeVisible({ timeout: 10000 });

  await page.keyboard.press('Escape');
  await editor.click({ position: { x: 100, y: 20 } });
  await page.keyboard.press('Control+A');
  await page.keyboard.type('POST /_search');
  await page.keyboard.press('Escape');
  await page.keyboard.press('Enter');
  await page.keyboard.type('{');
  await page.keyboard.press('Escape');
  await page.keyboard.press('Enter');
  await page.keyboard.type('"query": {');
  await page.keyboard.press('Escape');
  await page.keyboard.press('Enter');
  await page.keyboard.type('"');
  await page.keyboard.press('Control+Space');
  await expect(page.getByRole('listbox', { name: 'Suggest' })).toBeVisible({ timeout: 10000 });

  await page.keyboard.press('Escape');
  await editor.click({ position: { x: 100, y: 20 } });
  await page.keyboard.press('Control+A');
  await page.keyboard.type('POST /_search');
  await page.keyboard.press('Escape');
  await page.keyboard.press('Enter');
  await page.keyboard.type('{\"size\":10,\"query\":{\"match_all\":{}}}');
  await page.keyboard.press('Escape');
  await page.keyboard.press('Control+I');
  await expect(page.locator('.view-lines')).toContainText('\"size\": 10');

  await editor.click({ position: { x: 100, y: 20 } });
  await page.keyboard.press('Control+A');
  await page.keyboard.type('GET /_cluster/health');
  await page.keyboard.press('Escape');
  await page.keyboard.press('Control+Enter');
  await expect(page.locator('.devtools-response-panel').getByText('200', { exact: true })).toBeVisible({ timeout: 10000 });
  await expect(page.locator('.devtools-response-panel')).toContainText('GET /_cluster/health');
  await expect(page.locator('.devtools-response-panel')).toContainText('Response body');
  await expect(page.getByRole('button', { name: /Copy response/i })).toBeVisible();
  await expect(page.locator('.devtools-response-toolbar')).toContainText('GET /_cluster/health');
  await expect(page.locator('.devtools-response .json-key').first()).toBeVisible();
  const jsonKeyColor = await page.locator('.devtools-response .json-key').first().evaluate(element => getComputedStyle(element).color);
  expect(jsonKeyColor).toBe('rgb(125, 211, 252)');
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.getByRole('button', { name: /Copy response/i }).click();
  await expect(page.getByRole('button', { name: /Copied/i })).toBeVisible();
  const copyBox = await page.getByRole('button', { name: /Copy response/i }).boundingBox();
  const responseBox = await page.locator('.devtools-response').boundingBox();
  expect(copyBox!.y+copyBox!.height).toBeLessThan(responseBox!.y);
  await expect(page.locator('.devtools-inspector-drawer')).toHaveCount(0);
  await page.getByRole('button', { name: /Recent requests/i }).click();
  await expect(page.locator('.devtools-inspector-drawer')).toBeVisible();
  await expect(page.locator('.devtools-inspector-drawer')).toContainText('/_cluster/health');
  await expect(page.locator('.devtools-inspector-drawer')).toContainText('GET');
  const drawerBox = await page.locator('.devtools-inspector-drawer').boundingBox();
  const runBox = await page.getByRole('button', { name: /Run request/i }).boundingBox();
  expect(drawerBox!.y+drawerBox!.height).toBeLessThan(runBox!.y);
  await page.locator('.devtools-inspector-drawer').getByRole('button', { name: /Load/i }).first().click();
  await expect(page.locator('.devtools-inspector-drawer')).toHaveCount(0);
  await expect(page.locator('.devtools-request-editor')).toBeVisible();
  await expect(page.locator('.devtools-request-actions')).toBeVisible();
  await expect(page.getByRole('button', { name: /Run request/i })).toBeVisible();
  await editor.locator('.margin').click({ position: { x: 8, y: 20 } });
  await expect(page.locator('.devtools-response-panel').getByText('200', { exact: true })).toBeVisible({ timeout: 10000 });
});

test('cluster inspection stays responsive while a request is pending', async ({ page }) => {
  await connectMock(page);
  await page.route('**/api/clusters/*/inspections', async route => {
    await new Promise(resolve => setTimeout(resolve, 1200));
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ id: 1, status: 'completed', finding_count: 0, findings: [] }) });
  });
  const run = page.getByRole('button', { name: /Run cluster inspection/i });
  expect(await run.evaluate(button => button.closest('form') !== null)).toBe(false);
  await run.click({ noWaitAfter: true });
  await expect(page.getByRole('button', { name: /Running/i })).toBeVisible();
  const indices = page.getByRole('button', { name: /^Indices$/i });
  await indices.click();
  await expect(page.locator('.virtual-index-grid')).toBeVisible();
});

test('feature pages expose one scoped refresh and inspection filters live in column headers', async ({ page }) => {
  await connectMock(page);
  await page.getByRole('button', { name: /Inspections/i }).click();
  await expect(page.locator('.topbar-refresh')).toHaveCount(0);
  await expect(page.getByRole('button', { name: /^刷新$|^Refresh$/i })).toHaveCount(1);
  await expect(page.getByRole('textbox', { name: /Search/i })).toHaveCount(1);
  const startedFilter = page.locator('details.ui-data-grid-filter-menu > summary[aria-label="Filter started"]');
  await startedFilter.click();
  const filterInput = page.getByRole('textbox', { name: 'Filter started' });
  await expect(filterInput).toBeVisible();
  await filterInput.fill('no-match');
  await expect(page.getByText(/No inspections yet/i)).toBeVisible();
  await filterInput.fill('');

  await page.getByRole('button', { name: /Performance Analyzer/i }).click();
  await expect(page.locator('.topbar-refresh')).toHaveCount(0);
  await expect(page.getByRole('button', { name: /^刷新$|^Refresh$/i })).toHaveCount(1);
});

test('saved diagnostic runs can be cleared with explicit confirmation', async ({ page }) => {
  await connectMock(page);
  await page.getByRole('button', { name: /Diagnostics/i }).click();
  await expect(page.getByRole('tab', { name: /History/i })).toBeVisible({ timeout: 15000 });
  await page.getByRole('tab', { name: /History/i }).click();
  await expect(page.getByText('#1', { exact: true })).toBeVisible({ timeout: 15000 });
  await page.getByRole('button', { name: /Clear history/i }).click();
  const dialog = page.getByRole('dialog', { name: /Clear saved diagnostic history/i });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(/Rule settings, alert history, interventions and reviews are not deleted/i);
  const cleared = page.waitForResponse(response => response.url().endsWith('/diagnostics/history') && response.request().method() === 'DELETE');
  await dialog.getByRole('button', { name: /Clear history/i }).click();
  expect((await cleared).ok()).toBeTruthy();
  await expect(page.getByText(/No diagnostic runs saved yet/i)).toBeVisible();
});

test('diagnostic rule configuration and node-selectable thread-pool hotspots', async ({ page }) => {
  await connectMock(page);
  await page.getByRole('button', { name: /Diagnostics/i }).click();
  const rulesTab = page.getByRole('tab', { name: /Rule configuration/i });
  await expect(rulesTab).toBeVisible();
  await rulesTab.click();
  await expect(page.getByText(/Settings are stored per cluster/i)).toBeVisible();
  await expect(page.locator('.diagnostics-page input[type="number"]').first()).toBeVisible({ timeout: 10000 });
  await expect(page.getByRole('switch').first()).toBeVisible();

  await page.getByRole('button', { name: /Performance Analyzer/i }).click();
  await page.getByRole('button', { name: /Collect now/i }).click();
  await expect(page.getByText('Thread-pool hotspots', { exact: true })).toBeVisible({ timeout: 15000 });
  const nodeTabs = page.getByRole('tablist', { name: 'Node performance' });
  await expect(nodeTabs.getByRole('tab')).toHaveCount(2);
  await expect(page.locator('.performance-node-single > section')).toHaveCount(1);
  await nodeTabs.getByRole('tab', { name: /mock-node-2/i }).click();
  await expect(page.locator('.performance-node-single > section')).toContainText('mock-node-2');
  await page.getByRole('button', { name: 'Compare nodes' }).click();
  await nodeTabs.getByRole('tab', { name: /mock-node-1/i }).click();
  await expect(page.locator('.performance-node-compare-grid > section')).toHaveCount(2);
  await page.getByRole('button', { name: 'Exit comparison' }).click();
  const nodePicker = page.getByLabel('Select node');
  await expect(nodePicker).toBeVisible();
  await nodePicker.click();
  await page.getByRole('option', { name: /mock-node-2/i }).click();
  await expect(page.getByText('Thread-pool hotspots', { exact: true })).toBeVisible();
  const poolFilter = page.getByLabel('Filter thread pool types');
  await expect(poolFilter).toBeVisible();
  await poolFilter.click();
  const poolMenu = page.locator('.thread-pool-table details[open] .ui-data-grid-filter-popover');
  await expect(poolMenu.getByText('write', { exact: true })).toBeVisible();
  await expect(poolMenu.getByRole('checkbox', { name: 'write' })).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'Filter thread pools' })).toHaveCount(0);
  const queueSort = page.locator('.thread-pool-table thead th').nth(1);
  await queueSort.getByRole('button').click();
  await expect(queueSort).toHaveAttribute('aria-sort', 'ascending');
  await queueSort.getByRole('button').click();
  await expect(queueSort).toHaveAttribute('aria-sort', 'descending');

  await page.getByRole('button', { name: /Settings/i }).click();
  await page.locator('.settings-floating-menu > summary').click();
  await page.getByRole('tab', { name: /Appearance/i }).click();
  await page.getByLabel(/Language/i).click();
  await page.getByRole('option', { name: /简体中文/i }).click();
  await page.getByRole('button', { name: /性能分析/i }).click();
  await expect(page.getByText('线程池热点', { exact: true })).toBeVisible();
  await expect(page.getByLabel('选择节点')).toBeVisible();
  await page.getByRole('button', { name: /故障诊断/i }).click();
  await page.getByRole('tab', { name: /规则配置/i }).click();
  await expect(page.getByText('设置按集群分别保存，并应用于后续诊断。')).toBeVisible();
});

test('proxy save, masked readback, replacement and clear', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('.app-sider')).not.toHaveClass(/is-collapsed/);
  const refreshButton = page.getByRole('button', { name: /Refresh/i });
  await expect(refreshButton).toBeVisible();
  await expect(refreshButton).not.toContainText('Refresh');
  await page.getByRole('button', { name: /Settings/i }).click();
  const settingsMenu = page.locator('.settings-floating-menu');
  await expect(settingsMenu).toBeVisible();
  const settingsTrigger = settingsMenu.locator('summary');
  await expect(settingsTrigger).toBeVisible();
  const settingsTriggerBox = await settingsTrigger.boundingBox();
  const settingsContent = await page.locator('.settings-tab-panel').boundingBox();
  expect(settingsTriggerBox).not.toBeNull();
  expect(settingsContent).not.toBeNull();
  expect(settingsTriggerBox!.x).toBeGreaterThan(settingsContent!.x);
  await settingsTrigger.click();
  await expect(page.getByRole('tablist', { name: /Settings sections/i })).toBeVisible();
  await expect(page.getByRole('tablist', { name: /Settings sections/i })).toHaveAttribute('aria-orientation', 'vertical');
  await expect(page.locator('.settings-tabs')).toHaveCSS('position', 'absolute');
  await expect(page.getByRole('tab', { name: /Network/i })).toHaveAttribute('aria-selected', 'true');
  const webhook = page.getByLabel(/Webhook URL/i);
  await expect(webhook).toHaveAttribute('type', 'password');
  const eye = page.getByRole('button', { name: /Show password/i });
  const inputBox = await webhook.boundingBox();
  const eyeBox = await eye.boundingBox();
  const passwordShell = await webhook.locator('xpath=..').boundingBox();
  expect(inputBox).not.toBeNull();
  expect(eyeBox).not.toBeNull();
  expect(passwordShell).not.toBeNull();
  expect(eyeBox!.x + eyeBox!.width).toBeLessThanOrEqual(passwordShell!.x + passwordShell!.width);
  expect(eyeBox!.x).toBeGreaterThanOrEqual(passwordShell!.x);
  expect(eyeBox!.y + eyeBox!.height / 2).toBeCloseTo(passwordShell!.y + passwordShell!.height / 2, 0);
  await eye.click();
  await expect(webhook).toHaveAttribute('type', 'text');
  await page.getByRole('button', { name: /Hide password/i }).click();
  await expect(webhook).toHaveAttribute('type', 'password');
  const proxy = page.getByLabel(/Proxy URL/i);
  await proxy.fill('http://alice:secret@127.0.0.1:7890?token=hidden#fragment');
  await page.locator('.settings-form').getByRole('button', { name: /^Save$/i }).click();
  await expect(page.getByRole('status')).toContainText('http://127.0.0.1:7890');
  await expect(page.getByRole('status')).not.toContainText('secret');
  await proxy.fill('http://bob:other@127.0.0.1:7891');
  await page.locator('.settings-form').getByRole('button', { name: /^Save$/i }).click();
  await expect(page.getByRole('status')).toContainText('http://127.0.0.1:7891');
  await page.locator('.settings-form').getByRole('button', { name: /^Clear$/i }).click();
  await page.locator('.settings-form').getByRole('button', { name: /^Save$/i }).click();
  await expect(page.getByText(/A global proxy is configured/i)).toHaveCount(0);
});

test('large index treemap stays responsive, uses distinct colors and inherits dark profiler theme', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('inspect-preferences', JSON.stringify({ theme: 'dark' })));
  const largeIndices = Array.from({ length: 50_000 }, (_, i) => ({ name: `stress-index-${String(i).padStart(5, '0')}`, health: ['green', 'yellow', 'red'][i % 3], status: 'open', primaries: 1, replicas: 1, docs: i * 100, deleted_docs: 0, store_bytes: (50_001 - i) * 4096, primary_store_bytes: (50_001 - i) * 2048, field_count: 30 }));
  await page.route('**/api/clusters/*/indices', route => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(largeIndices) }));
  await connectMock(page);
  const map = page.locator('.storage-map-canvas-surface');
  const mapReadyAt = Date.now();
  await expect(map).toHaveAttribute('data-tile-count', '50000', { timeout: 15000 });
  expect(Date.now() - mapReadyAt).toBeLessThan(10_000);
  expect(Number(await map.getAttribute('data-palette-size'))).toBeGreaterThan(1);

  // Switching pages while the map is progressively painting 50k tiles must remain interactive.
  await page.getByRole('button', { name: /^Indices$/i }).click();
  const stressTable = page.locator('.virtual-index-table');
  await expect(stressTable).toBeVisible({ timeout: 5000 });
  await expect(stressTable.getByText('50,000 indices')).toBeVisible();
  await expect.poll(() => stressTable.locator('tbody tr[data-index]').count()).toBeGreaterThan(0);
  expect(await stressTable.locator('tbody tr[data-index]').count()).toBeLessThan(40);
  await page.getByRole('button', { name: /Overview/i }).click();
  await expect(page.locator('.storage-map-canvas-surface')).toBeVisible();
  await expect(page.locator('.storage-map-canvas-surface')).toHaveAttribute('data-tile-count', '50000');

  await map.focus();
  await map.press('Enter');
  await expect(page.getByRole('button', { name: /Back to all indices/i })).toBeVisible();
  await map.press('Enter');
  const profiler = page.locator('.storage-profiler-drawer');
  await expect(profiler).toBeVisible();
  await expect(profiler).toHaveClass(/theme-dark/);
  await expect.poll(() => profiler.evaluate(element => getComputedStyle(element).backgroundColor)).toBe('rgb(17, 27, 43)');
  // Wait for the entrance animation to finish before asserting final geometry.
  // The initial translateX(24px) is intentional motion, not a persistent layout offset.
  await expect(profiler).toHaveCSS('transform', 'none');
  const drawerBox = await profiler.boundingBox();
  expect(drawerBox).not.toBeNull();
  const viewportWidth = await page.evaluate(() => window.innerWidth);
  expect(Math.abs(drawerBox!.x + drawerBox!.width - viewportWidth)).toBeLessThan(20);
  expect(drawerBox!.height).toBeGreaterThan(700);
  await profiler.getByText(/Index settings/i).click();
  await expect(profiler.locator('details').filter({ hasText: /Index settings/i })).toHaveAttribute('open', '');
  await page.getByRole('button', { name: /Close/i }).click();
  await expect(profiler).toHaveCount(0);

  // The profiler should become a full-width sheet on narrow screens and honor reduced motion.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await map.focus();
  await map.press('Enter');
  await expect(profiler).toBeVisible();
  await expect(profiler).toHaveCSS('transform', 'none');
  const mobileDrawerBox = await profiler.boundingBox();
  expect(mobileDrawerBox).not.toBeNull();
  expect(Math.abs(mobileDrawerBox!.x)).toBeLessThan(1);
  expect(Math.abs(mobileDrawerBox!.width - 390)).toBeLessThan(1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByRole('button', { name: /Close/i }).click();
  await expect(profiler).toHaveCount(0);
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await page.setViewportSize({ width: 1280, height: 800 });

  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  const backToTop = page.getByRole('button', { name: /Back to top/i });
  await expect(backToTop).toBeVisible();
  await expect(page.locator('.app-sider')).toHaveCSS('position', 'sticky');
  await expect(page.locator('.brand')).toBeVisible();
  await backToTop.click();
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0);
});

test('settings tabs, locale, themes, switch, select and responsive layouts', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: /Settings/i }).click();
  await page.locator('.settings-floating-menu > summary').click();
  await page.getByRole('tab', { name: /Appearance/i }).click();
  await expect(page.getByRole('tabpanel')).toBeVisible();
  const language = page.getByLabel(/Language/i);
  await language.click();
  await page.getByRole('option', { name: /简体中文/i }).click();
  await expect(page.locator('.page-heading h2', { hasText: '全局设置' })).toBeVisible();
  await page.getByLabel(/语言/).click();
  await page.getByRole('option', { name: /English/i }).click();
  await expect(page.locator('.page-heading h2', { hasText: 'Global Settings' })).toBeVisible();
  await page.getByLabel(/Theme/i).click();
  const popup = page.getByRole('listbox');
  await expect(popup).toBeVisible();
  const popupBox = await popup.boundingBox();
  expect(popupBox).not.toBeNull();
  expect(popupBox!.x).toBeGreaterThanOrEqual(0);
  expect(popupBox!.x + popupBox!.width).toBeLessThanOrEqual(1280);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect.poll(async () => { const box = await popup.boundingBox(); return box ? box.x + box.width : Number.POSITIVE_INFINITY; }).toBeLessThanOrEqual(390);
  const narrowPopup = await popup.boundingBox();
  expect(narrowPopup!.x + narrowPopup!.width).toBeLessThanOrEqual(390);
  await page.getByRole('option', { name: /Light/i }).click();
  await expect(page.locator('.app-shell')).not.toHaveClass(/theme-dark/);
  await page.getByLabel(/Theme/i).click();
  await page.getByRole('option', { name: /Dark/i }).click();
  await expect(page.locator('.app-shell')).toHaveClass(/theme-dark/);
  const sidebarSwitch = page.getByRole('switch', { name: /Collapse sidebar by default/i });
  await expect(sidebarSwitch).toHaveAttribute('aria-checked', 'false');
  await sidebarSwitch.click();
  await expect(sidebarSwitch).toHaveAttribute('aria-checked', 'true');
  await sidebarSwitch.click();
  await expect(sidebarSwitch).toHaveAttribute('aria-checked', 'false');
  await expect(sidebarSwitch).not.toHaveAttribute('data-checked', '');
  await page.locator('.settings-floating-menu > summary').click();
  await page.getByRole('tab', { name: /^Workspace$/i }).click();
  await expect(page.getByText(/Preferences are stored in this browser/i)).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.locator('.settings-floating-menu > summary').click();
  await expect(page.getByRole('tablist', { name: /Settings sections/i })).toBeVisible();
  const floatingMenuBox = await page.locator('.settings-tabs').boundingBox();
  expect(floatingMenuBox).not.toBeNull();
  expect(floatingMenuBox!.x + floatingMenuBox!.width).toBeLessThanOrEqual(390);
  await page.screenshot({ path: 'test-results/mobile-settings.png', fullPage: true });
});

test('dialog dismissal by Escape, outside click protection and scroll-safe input', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 600 });
  await page.goto('/');
  await page.locator('.topbar-actions').getByRole('button', { name: /Add cluster/i }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog.locator('input[name="name"]')).toBeFocused();
  const dialogBox = await dialog.boundingBox();
  expect(dialogBox).not.toBeNull();
  expect(dialogBox!.height).toBeLessThanOrEqual(568);
  await dialog.locator('input[name="endpoint"]').scrollIntoViewIfNeeded();
  await dialog.locator('input[name="endpoint"]').fill('http://127.0.0.1:19200');
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await page.locator('.topbar-actions').getByRole('button', { name: /Add cluster/i }).click();
  await expect(dialog).toBeVisible();
  await page.locator('.ui-dialog-backdrop').click({ position: { x: 5, y: 5 } });
  await expect(dialog).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
});


test('extended performance retention windows, trend comparisons and offline evidence export', async ({ page }) => {
  await connectMock(page);
  const observedAt = new Date().toISOString();
  const sample = (cpu: number, heap: number, offset = 0, nodeId = 'mock-node-1') => ({
    cluster_id: 1, node_id: nodeId, node_name: nodeId, observed_at: new Date(Date.parse(observedAt) + offset * 60_000).toISOString(),
    cpu_percent: cpu, heap_used_percent: heap, heap_used_bytes: 5_000_000_000, heap_max_bytes: 8_000_000_000,
    gc_count: { young: 120 + offset * 2 }, gc_time_millis: { young: 2400 + offset * 300 }, search_query_total: { all: 500 }, search_query_time_millis: { all: 900 },
    indexing_total: { all: 200 }, indexing_time_millis: { all: 600 }, thread_pool_queue: { search: 60, write: 2 },
    thread_pool_active: { search: 8, write: 2 }, thread_pool_rejected: { search: 80 + offset * 20, write: 3 + offset },
    fs_read_operations: 100, fs_read_bytes: 1000000, fs_write_operations: 50, fs_write_bytes: 500000,
    fs_available_bytes: 10000000000, fs_io_available: true, fs_available: true,
  });
  await page.route('**/api/clusters/*/performance?range=*', route => route.fulfill({
    status: 200, contentType: 'application/json', body: JSON.stringify({
      cluster_id: 1, range: '5m', retention_minutes: 360, hot_window_minutes: 5, generated_at: observedAt,
      trends: [{
        observed_samples: 3, expected_samples: 3, sample_coverage_percent: 100, gap_count: 0,
        node_id: 'mock-node-1', node_name: 'mock-node-1', samples: [sample(30, 50, 0), sample(55, 60, 1), sample(92, 85, 2)],
        cpu_available: true, heap_available: true, cpu_average_percent: 59, cpu_peak_percent: 92, cpu_change_pp: 62,
        heap_average_percent: 65, heap_peak_percent: 85, heap_change_pp: 35,
        thread_pools: [{ name: 'search', queue: 60, queue_available: true, active: 8, active_available: true, rejected_available: true, rejected_delta: 40, rejected_per_second: 2, average_queue: 23, peak_queue: 60, counter_reset: false }],
        rejected_delta: 40, rejected_per_second: 2, fs_read_bytes_delta: 1000, fs_write_bytes_delta: 500,
        fs_read_operations_delta: 10, fs_write_operations_delta: 5, gc_count_delta: 10, gc_time_delta_millis: 300,
        search_query_count_delta: 100, search_query_time_delta_millis: 200, search_avg_latency_millis: 2,
        indexing_count_delta: 50, indexing_time_delta_millis: 100, indexing_avg_latency_millis: 2,
        gc_available: true, thread_pool_available: true, fs_io_available: true, counter_reset: false,
      }, {
        observed_samples: 3, expected_samples: 3, sample_coverage_percent: 100, gap_count: 0,
        node_id: 'mock-node-2', node_name: 'mock-node-2', samples: [sample(20, 40, 0, 'mock-node-2'), sample(35, 48, 1, 'mock-node-2'), sample(50, 55, 2, 'mock-node-2')],
        cpu_available: true, heap_available: true, cpu_average_percent: 35, cpu_peak_percent: 50, cpu_change_pp: 30,
        heap_average_percent: 47, heap_peak_percent: 55, heap_change_pp: 15,
        thread_pools: [], rejected_delta: 0, rejected_per_second: 0, fs_read_bytes_delta: 0, fs_write_bytes_delta: 0,
        fs_read_operations_delta: 0, fs_write_operations_delta: 0, gc_count_delta: 4, gc_time_delta_millis: 600,
        search_query_count_delta: 0, search_query_time_delta_millis: 0, search_avg_latency_millis: 0,
        indexing_count_delta: 0, indexing_time_delta_millis: 0, indexing_avg_latency_millis: 0,
        gc_available: true, thread_pool_available: true, fs_io_available: true, counter_reset: false,
      }],
      findings: [{ code: 'PERFORMANCE_THREAD_POOL_HOTSPOT', message_code: 'PERFORMANCE_THREAD_POOL_HOTSPOT',
        message_params: { node: 'mock-node-1', pool: 'search', queue: 60, rejected_per_second: 2 }, severity: 'warning',
        node_id: 'mock-node-1', node_name: 'mock-node-1', summary: 'search pool is hot',
        recommendation: 'Inspect search workload.', observed_at: observedAt }],
    }),
  }));
  await page.getByRole('button', { name: /Performance Analyzer/i }).click();
  await expect(page.getByText('Sample coverage', { exact: true })).toBeVisible();
  await expect(page.getByText(/Thread-pool hotspots/i)).toBeVisible();
  await expect(page.getByText(/PERFORMANCE_THREAD_POOL_HOTSPOT/i)).toBeVisible();
  await expect(page.getByRole('heading', { name: /Cluster metric timeline/i })).toBeVisible();
  await expect(page.getByRole('button', { name: /mock-node-1/i })).toBeVisible();
  await expect(page.getByRole('button', { name: /mock-node-2/i })).toBeVisible();
  await expect(page.getByTestId('metric-small-multiple-cpu_percent')).toBeVisible();
  await expect(page.getByTestId('metric-small-multiple-heap_used_percent')).toBeVisible();
  await expect(page.getByTestId('metric-small-multiple-gc_time')).toBeVisible();
  await expect(page.getByTestId('metric-small-multiple-queue')).toBeVisible();
  const startInput = page.getByLabel(/Start time/i);
  const endInput = page.getByLabel(/End time/i);
  const startValue = await startInput.inputValue();
  const endValue = await endInput.inputValue();
  await startInput.fill(new Date(Date.parse(startValue) + 60_000).toISOString().slice(0, 19));
  await endInput.fill(new Date(Date.parse(endValue) + 60_000).toISOString().slice(0, 19));
  await expect(page.getByRole('button', { name: /Pan earlier/i })).toBeEnabled();
  const zoomedStart = await startInput.inputValue();
  const zoomedEnd = await endInput.inputValue();
  await page.getByRole('button', { name: /Pan earlier/i }).click();
  await expect(startInput).not.toHaveValue(zoomedStart);
  await expect(endInput).not.toHaveValue(zoomedEnd);
  await page.getByRole('button', { name: /Pan later/i }).click();
  await page.getByRole('button', { name: /Reset zoom/i }).click();
  const timelineChart = page.getByRole('img', { name: /Aligned time series across cluster nodes/i });
  await timelineChart.scrollIntoViewIfNeeded();
  const chartBounds = await timelineChart.boundingBox();
  expect(chartBounds).toBeTruthy();
  const beforeDragStart = await startInput.inputValue();
  const beforeDragEnd = await endInput.inputValue();
  await page.mouse.move(chartBounds!.x + chartBounds!.width * 0.2, chartBounds!.y + chartBounds!.height * 0.5);
  await page.mouse.down();
  await expect(page.getByTestId('metric-chart-interaction')).toHaveAttribute('data-dragging', 'true');
  await page.mouse.move(chartBounds!.x + chartBounds!.width * 0.8, chartBounds!.y + chartBounds!.height * 0.5, { steps: 8 });
  await page.mouse.up();
  await expect(startInput).not.toHaveValue(beforeDragStart);
  await expect(endInput).not.toHaveValue(beforeDragEnd);
  await page.getByRole('button', { name: /Reset zoom/i }).click();
  await expect(page.getByLabel(/Time range/i)).toBeVisible();
  await page.getByLabel(/Time range/i).click();
  await expect(page.getByRole('option', { name: /Last 2 hours/i })).toBeVisible();
  await expect(page.getByRole('option', { name: /Last 6 hours/i })).toBeVisible();
  await page.getByRole('option', { name: /Last 6 hours/i }).click();
  await expect(page.getByLabel(/Time range/i)).toContainText(/Last 6 hours/i);
  const preEventZoomStart = new Date(Date.parse(observedAt) + 60_000).toISOString().slice(0, 19);
  const preEventZoomEnd = new Date(Date.parse(observedAt) + 120_000).toISOString().slice(0, 19);
  await startInput.fill(preEventZoomStart);
  await endInput.fill(preEventZoomEnd);

  await page.getByRole('button', { name: /Offline Analysis/i }).click();
  await expect(page.getByRole('tab', { name: /Cluster evidence/i })).toBeVisible();
  await expect(page.getByText(/up to 6 hours of retained performance samples/i)).toBeVisible();
  await expect(page.getByRole('heading', { name: /Import and analyze JVM GC logs/i })).toHaveCount(0);
  await page.getByRole('tab', { name: /GC logs/i }).click();
  await expect(page.getByRole('heading', { name: /Import and analyze JVM GC logs/i })).toBeVisible();
  await page.getByRole('tab', { name: /GC logs/i }).click();
  const gcSection = page.locator('section').filter({ has: page.getByRole('heading', { name: /Import and analyze JVM GC logs/i }) });
  const gcLine = `${observedAt} GC(1) Pause Young (Normal) (G1 Evacuation Pause) 1024M->512M(2048M) 125.0ms`;
  await gcSection.locator('input[type=file]').setInputFiles({ name: 'mock-node-1-gc.log', mimeType: 'text/plain', buffer: Buffer.from(gcLine) });
  await expect(gcSection.getByText(/GC events/i)).toBeVisible();
  await page.getByRole('tab', { name: /Slow logs/i }).click();
  const slowSection = page.locator('section').filter({ has: page.getByRole('heading', { name: /Import and analyze search slow logs/i }) });
  const slowLine = `[${observedAt}][WARN ][i.s.s.query] [mock-node-1] [orders][0] took[42ms], took_millis[42], search_type[QUERY_THEN_FETCH], source[{\"query\":{\"match\":{\"email\":\"alice@example.com\"}}}], id[slow-event-1]`;
  await slowSection.locator('input[type=file]').setInputFiles({ name: 'mock-node-1-slow.log', mimeType: 'text/plain', buffer: Buffer.from(slowLine) });
  await expect(slowSection.getByText(/Slow-log events/i)).toBeVisible();
  await expect(slowSection.getByText(/Top query fingerprints/i)).toBeVisible();
  await expect(slowSection.getByText(/42.00 ms/i)).toBeVisible();
  await expect(slowSection.getByText(/1 of the top 100 slow events align/i)).toBeVisible();
  await expect(slowSection.getByRole('heading', { name: /Unified incident timeline/i })).toBeVisible();
  await expect(slowSection.getByRole('img', { name: /Unified incident timeline/i })).toBeVisible();
  await slowSection.getByRole('button', { name: /young GC pause/i }).click();
  await expect(slowSection.getByText(/125.0 ms/i).last()).toBeVisible();
  await slowSection.getByRole('button', { name: /Slow query/i }).last().click();
  await expect(slowSection.getByText(/42.0 ms/i).last()).toBeVisible();
  await page.getByRole('button', { name: /Performance Analyzer/i }).click();
  await expect(page.getByText(/Selected incident time/i)).toBeVisible();
  await expect(startInput).not.toHaveValue(preEventZoomStart);
  await expect(endInput).not.toHaveValue(preEventZoomEnd);
  expect(Date.parse(await endInput.inputValue()) - Date.parse(await startInput.inputValue())).toBe(60_000);
  await expect(page.getByText(/Evidence near selected time/i)).toBeVisible();
  await expect(page.getByText(/mock-node-1/).last()).toBeVisible();
  await expect(page.getByText(/Incident markers/i)).toBeVisible();
  await expect(page.getByTestId('metric-small-multiple-cpu_percent').getByRole('img', { name: /Slow query:.*42.0 ms/i })).toBeVisible();
  await expect(page.getByTestId('metric-small-multiple-heap_used_percent').getByRole('img', { name: /Slow query:.*42.0 ms/i })).toBeVisible();
  await expect(page.getByTestId('metric-small-multiple-gc_time').getByRole('img', { name: /Slow query:.*42.0 ms/i })).toBeVisible();
  await expect(page.getByTestId('metric-small-multiple-queue').getByRole('img', { name: /Slow query:.*42.0 ms/i })).toBeVisible();
  await expect(slowSection.getByText(/alice@example.com/i)).toHaveCount(0);
  const clusters = await page.request.get('http://127.0.0.1:18082/api/clusters');
  const cluster = (await clusters.json())[0];
  const history = await page.request.get(`http://127.0.0.1:18082/api/clusters/${cluster.id}/performance?range=6h`);
  expect(history.ok()).toBeTruthy();
  expect((await history.json()).retention_minutes).toBe(360);
});


test('opt-in scheduled diagnostics, alert lifecycle UI and webhook SSRF guard', async ({ page }) => {
  await connectMock(page);
  await page.getByRole('button', { name: /Diagnostics/i }).click();
  await page.getByRole('tab', { name: /Alerts & notifications/i }).click();
  const scheduleSwitch = page.getByRole('switch', { name: /Enable scheduled diagnostics/i });
  await expect(scheduleSwitch).toHaveAttribute('aria-checked', 'false');
  await scheduleSwitch.click();
  await page.getByRole('button', { name: /Every 5 minutes/i }).click();
  await page.getByRole('option', { name: /Every minute/i }).click();
  const saved = page.waitForResponse(response => response.url().includes('/diagnostics/schedule') && response.request().method() === 'PUT');
  await page.getByRole('button', { name: /Save schedule/i }).click();
  expect((await saved).ok()).toBeTruthy();
  const clusters = await page.request.get('http://127.0.0.1:18082/api/clusters');
  const cluster = (await clusters.json())[0];
  const schedule = await page.request.get(`http://127.0.0.1:18082/api/clusters/${cluster.id}/diagnostics/schedule`);
  expect(await schedule.json()).toMatchObject({ enabled: true, interval_seconds: 60 });
  await expect(page.getByText(/No alert lifecycle records yet/i)).toBeVisible();

  await page.getByRole('button', { name: /Settings/i }).click();
  await expect(page.getByText(/Diagnostic alert webhook/i)).toBeVisible();
  const webhook = page.getByLabel(/Webhook URL/i);
  await webhook.fill('https://127.0.0.1/private-webhook');
  const rejected = page.waitForResponse(response => response.url().endsWith('/api/notifications/webhook') && response.request().method() === 'PUT');
  await page.locator('form').filter({ has: webhook }).getByRole('button', { name: /^Save$/i }).click();
  const rejectedResponse = await rejected;
  expect(rejectedResponse.status()).toBe(400);
  expect((await rejectedResponse.json()).error).toMatch(/webhook hostname must be a DNS name/i);
  await expect(page.getByText(/Not configured/i)).toBeVisible();
});

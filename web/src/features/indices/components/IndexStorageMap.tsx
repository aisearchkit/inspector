import { useTranslation } from 'react-i18next';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { X } from 'lucide-react';
import '@/shared/i18n/features';
import { createPortal } from 'react-dom';
import type { IndexInfo } from '@/services/api';
import { formatBytes, formatNumber } from '@/shared/lib/format';
import { IndexDetailPanel } from './IndexDetailPanel';
import { getSimilarSizeIndices, layoutIndexTreemap, type StorageMetric } from '../lib/treemap';
import './index-storage-map.less';
import { SelectField } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { useSettingsStore } from '@/shared/store/settings';

const TILE_PALETTE = ['#2563eb', '#0891b2', '#0f9f78', '#65a30d', '#ca8a04', '#ea580c', '#db2777', '#7c3aed', '#475569', '#0d9488'];
const tileColor = (name: string) => {
  let hash = 2166136261;
  for (let i = 0; i < name.length; i++) hash = Math.imul(hash ^ name.charCodeAt(i), 16777619);
  return TILE_PALETTE[(hash >>> 0) % TILE_PALETTE.length];
};
const isClosed = (index: IndexInfo) => ['close', 'closed'].includes((index.status || '').toLowerCase());

export function IndexStorageMap({ clusterId, indices }: { clusterId: number; indices: IndexInfo[] }) {
  const { t } = useTranslation('features');
  const themePreference = useSettingsStore(state => state.theme);
  const systemDark = typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches;
  const darkMode = themePreference === 'dark' || (themePreference === 'system' && systemDark);
  const popupThemeClass = darkMode ? 'dark theme-dark' : '';
  const [metric, setMetric] = useState<StorageMetric>('store_bytes');
  const [query, setQuery] = useState('');
  const [health, setHealth] = useState('all');
  const [showClosed, setShowClosed] = useState(false);
  const [showSystem, setShowSystem] = useState(false);
  const [selected, setSelected] = useState<string>();
  const [focusedTile, setFocusedTile] = useState(0);
  const [focusedRange, setFocusedRange] = useState<{min:number;max:number;label:string} | null>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const filtered = useMemo(() => indices.filter(index =>
    (showClosed || !isClosed(index)) && (showSystem || !index.name.startsWith('.')) && index.name.toLowerCase().includes(query.trim().toLowerCase()) &&
    (health === 'all' || (index.health || 'red').toLowerCase() === health)
  ), [indices, query, health, showClosed, showSystem]);
  const visibleIndices = useMemo(() => focusedRange ? filtered.filter(index => { const bytes = Math.max(0, Number(index[metric]) || 0); return bytes >= focusedRange.min && bytes <= focusedRange.max; }) : filtered, [filtered, focusedRange, metric]);
  const rectangles = useMemo(() => layoutIndexTreemap(visibleIndices, metric), [visibleIndices, metric]);
  const overviewRectangles = useMemo(() => layoutIndexTreemap(filtered, metric, 240, 135), [filtered, metric]);
  const total = useMemo(() => rectangles.reduce((sum, rect) => sum + rect.bytes, 0), [rectangles]);
  const selectedIndex = indices.find(index => index.name === selected);
  useEffect(() => { if (!selected) return; const onKeyDown = (event: KeyboardEvent) => { if (event.key === 'Escape') setSelected(undefined); }; window.addEventListener('keydown', onKeyDown); return () => window.removeEventListener('keydown', onKeyDown); }, [selected]);
  useEffect(() => { setFocusedTile(value => Math.min(value, Math.max(0, rectangles.length - 1))); }, [rectangles.length]);

  useEffect(() => {
    const canvas = canvasRef.current;
    const context = canvas?.getContext('2d');
    if (!canvas || !context) return;
    const ratio = Math.max(1, Math.min(2, window.devicePixelRatio || 1));
    canvas.width = Math.round(1000 * ratio);
    canvas.height = Math.round(560 * ratio);
    context.setTransform(ratio, 0, 0, ratio, 0, 0);
    context.clearRect(0, 0, 1000, 560);
    const backdrop = context.createLinearGradient(0, 0, 1000, 560);
    backdrop.addColorStop(0, darkMode ? '#101b2b' : '#f8fafc');
    backdrop.addColorStop(1, darkMode ? '#152238' : '#edf2f8');
    context.fillStyle = backdrop;
    context.fillRect(0, 0, 1000, 560);
    const drawTile = (rect: (typeof rectangles)[number], index: number) => {
      const inset = 2.5;
      const x = rect.x + inset, y = rect.y + inset, width = Math.max(0, rect.width - inset * 2), height = Math.max(0, rect.height - inset * 2);
      const base = tileColor(rect.index.name);
      const tileGradient = context.createLinearGradient(x, y, x + width, y + height);
      tileGradient.addColorStop(0, base);
      tileGradient.addColorStop(1, 'rgba(15,23,42,.16)');
      context.save();
      context.shadowColor = darkMode ? 'rgba(0,0,0,.28)' : 'rgba(15,23,42,.13)';
      context.shadowBlur = 7;
      context.shadowOffsetY = 2;
      context.fillStyle = tileGradient;
      context.beginPath();
      context.roundRect(x, y, width, height, Math.min(9, Math.max(2, Math.min(width, height) * .08)));
      context.fill();
      context.restore();
      context.strokeStyle = 'rgba(255,255,255,.34)';
      context.lineWidth = 1;
      context.beginPath();
      context.roundRect(x + .5, y + .5, Math.max(0, width - 1), Math.max(0, height - 1), Math.min(9, Math.max(2, Math.min(width, height) * .08)));
      context.stroke();
      if (rect.width > 70 && rect.height > 34) {
        context.save();
        context.beginPath();
        context.roundRect(rect.x + 8, rect.y + 6, Math.max(0, rect.width - 16), Math.max(0, rect.height - 12), 5);
        context.clip();
        context.fillStyle = '#fff';
        context.shadowColor = 'rgba(15,23,42,.42)';
        context.shadowBlur = 2;
        context.font = '650 15px -apple-system, BlinkMacSystemFont, Inter, ui-sans-serif, system-ui, sans-serif';
        const maxNameWidth = Math.max(0, rect.width - 20);
        let label = rect.index.name;
        while (label.length > 5 && context.measureText(label).width > maxNameWidth) label = `${label.slice(0, -2)}…`;
        context.fillText(label, rect.x + 10, rect.y + 22, maxNameWidth);
        if (rect.height > 58) {
          context.font = '550 12px -apple-system, BlinkMacSystemFont, Inter, ui-sans-serif, system-ui, sans-serif';
          context.fillText(`${formatBytes(rect.bytes)} · ${(rect.share * 100).toFixed(2)}%`, rect.x + 10, rect.y + 43, maxNameWidth);
        }
        context.restore();
      }
      if (index === focusedTile) {
        context.strokeStyle = '#ffffff';
        context.lineWidth = 2.5;
        context.beginPath();
        context.roundRect(x + 1, y + 1, Math.max(0, width - 2), Math.max(0, height - 2), 8);
        context.stroke();
      }
    };
    // Yield between batches so very large clusters cannot monopolize the main thread.
    let cursor = 0;
    let frame = 0;
    const drawBatch = () => {
      const end = Math.min(cursor + 500, rectangles.length);
      while (cursor < end) {
        drawTile(rectangles[cursor], cursor);
        cursor++;
      }
      if (cursor < rectangles.length) frame = window.requestAnimationFrame(drawBatch);
    };
    frame = window.requestAnimationFrame(drawBatch);
    return () => window.cancelAnimationFrame(frame);
  }, [rectangles, focusedTile, darkMode]);

  const selectTile = (index: number) => {
    const rect = rectangles[index];
    if (!rect) return;
    if (focusedRange) { setSelected(rect.index.name); return; }
    const min = rect.bytes / 2, max = rect.bytes * 2;
    const peers = getSimilarSizeIndices(filtered, metric, rect.bytes);
    if (rect.share <= 0.08 && peers.length > 1) { setFocusedRange({min,max,label:formatBytes(rect.bytes)}); setFocusedTile(0); }
    else setSelected(rect.index.name);
  };

  const hitTest = (event: React.MouseEvent<HTMLCanvasElement>) => {
    const bounds = event.currentTarget.getBoundingClientRect();
    const x = (event.clientX - bounds.left) / Math.max(1, bounds.width) * 1000;
    const y = (event.clientY - bounds.top) / Math.max(1, bounds.height) * 560;
    return rectangles.findIndex(rect => x >= rect.x && x <= rect.x + rect.width && y >= rect.y && y <= rect.y + rect.height);
  };

  return <>
    <section className="storage-map-card rounded-xl border bg-card p-4 shadow-sm">
      <header className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2 font-semibold">{t("Index Storage Map")} <span className="rounded-full bg-muted px-2 py-0.5 text-xs font-medium">{visibleIndices.length} {t("indices")}</span>{focusedRange && <><span className="text-xs text-muted-foreground">/ {t("Similar-size indices")} · {focusedRange.label}</span><button type="button" className="storage-map-back" onClick={()=>{setFocusedRange(null);setFocusedTile(0);}}>{t("Back to all indices")}</button></>}</div>
        <div className="flex flex-wrap items-center gap-2">
          <label className="sr-only" htmlFor="storage-metric">{t("Storage metric")}</label>
          <SelectField id="storage-metric" className="h-8 min-w-36" value={metric} onValueChange={value => { setMetric(value as StorageMetric); setFocusedRange(null); setFocusedTile(0); }} options={[{value:"store_bytes",label:t("Store Size")},{value:"primary_store_bytes",label:t("Primary Store")}]} />
          <label className="sr-only" htmlFor="storage-search">{t("Search indices")}</label>
          <input id="storage-search" className="h-8 w-44 rounded-md border bg-background px-3 text-sm" placeholder={t("Search indices")} value={query} onChange={event => setQuery(event.target.value)} />
          <label className="sr-only" htmlFor="storage-health">{t("Health filter")}</label>
          <SelectField id="storage-health" className="h-8 min-w-32" value={health} onValueChange={setHealth} options={[{value:"all",label:t("All health")},{value:"green",label:t("Green")},{value:"yellow",label:t("Yellow")},{value:"red",label:t("Red")}]} />
          <Switch checked={showClosed} onCheckedChange={setShowClosed} label={t("Show closed")}/><Switch checked={showSystem} onCheckedChange={setShowSystem} label={t("Show system indices")}/>
        </div>
      </header>
      <div className="storage-map-legend mb-3 flex flex-wrap items-center gap-4 text-xs"><span><i className="storage-map-palette"/>{t("Each color represents an index")}</span><span className="ml-auto text-muted-foreground">{t("Visible total:")} {formatBytes(total)}</span></div>
      {rectangles.length ? <div className="storage-map-canvas" role="group" aria-label={t("Index storage treemap")}>
        <canvas ref={canvasRef} className="storage-map-canvas-surface" role="application" tabIndex={0}
          data-tile-count={rectangles.length} data-palette-size={TILE_PALETTE.length}
          aria-label={`${t("Index storage proportional map")}${rectangles[focusedTile] ? ` · ${rectangles[focusedTile].index.name}` : ''}. ${t("Use arrow keys to move between indices and Enter to inspect.")}`}
          onClick={event => { const hit = hitTest(event); if (hit >= 0) { setFocusedTile(hit); selectTile(hit); } }}
          onKeyDown={event => { if (!rectangles.length) return; if (event.key === 'ArrowRight' || event.key === 'ArrowDown') { event.preventDefault(); setFocusedTile(value => (value + 1) % rectangles.length); } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') { event.preventDefault(); setFocusedTile(value => (value - 1 + rectangles.length) % rectangles.length); } else if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); selectTile(focusedTile); } }} />
        {focusedRange && <button type="button" className="storage-map-overview" onClick={()=>{setFocusedRange(null);setFocusedTile(0);}} aria-label={t("Return to full layout")}><span>{t("Full layout")}</span><svg viewBox="0 0 240 135" role="img" aria-label={t("Full index layout overview")}>{overviewRectangles.map(rect=><rect key={rect.index.name} x={rect.x} y={rect.y} width={Math.max(.5,rect.width)} height={Math.max(.5,rect.height)} fill={tileColor(rect.index.name)} stroke="rgba(255,255,255,.7)" strokeWidth="1"/>)}<rect x="1" y="1" width="238" height="133" fill="none" stroke="white" strokeWidth="2"/></svg><small>{t("Click to return to all indices")}</small></button>}
      </div> : <div className="flex min-h-40 items-center justify-center text-sm text-muted-foreground">{filtered.length ? t("No indices with measurable storage") : t("No indices match the current filters")}</div>}
      <footer className="storage-map-footer mt-3 flex flex-wrap gap-3 text-xs text-muted-foreground"><span>{t("Area is proportional to")} {metric === 'store_bytes' ? t("total store bytes") : t("primary store bytes")} {t("across the currently visible indices.")}</span><span>{focusedRange ? t("Select a tile to inspect its index.") : t("Select a small tile to re-layout indices of a similar size.")}</span></footer>
    </section>
    {selected && createPortal(<div className="storage-profiler-overlay" role="presentation" onMouseDown={event => { if (event.target === event.currentTarget) setSelected(undefined); }}>
      <aside className={`storage-profiler-drawer ${popupThemeClass}`} role="dialog" aria-modal="true" aria-labelledby="storage-profiler-title">
        <div className="storage-profiler-heading">
          <div className="min-w-0"><h2 id="storage-profiler-title" className="truncate font-semibold">{selectedIndex?.name || t("Index Profiler")}</h2><p className="mt-1 text-xs text-muted-foreground">{t("Index details and storage statistics")}</p></div>
          <button type="button" className="storage-profiler-icon" onClick={() => setSelected(undefined)} aria-label={t("Close")}><X size={18}/></button>
        </div>
        {selectedIndex && <IndexDetailPanel clusterId={clusterId} name={selectedIndex.name}/>}
      </aside>
    </div>, document.body)}
  </>;
}

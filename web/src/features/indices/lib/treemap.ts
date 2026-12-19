import type { IndexInfo } from '@/services/api';

export type StorageMetric = 'store_bytes' | 'primary_store_bytes';
export type TreemapRect = { index: IndexInfo; x: number; y: number; width: number; height: number; bytes: number; share: number };
type Item = { index: IndexInfo; bytes: number; weight: number };
type Rect = { x: number; y: number; width: number; height: number };

/** Return indices within a 4x size band around the selected tile. */
export function getSimilarSizeIndices(indices: IndexInfo[], metric: StorageMetric, selectedBytes: number): IndexInfo[] {
  if (!Number.isFinite(selectedBytes) || selectedBytes <= 0) return [];
  const min = selectedBytes / 2;
  const max = selectedBytes * 2;
  return indices.filter(index => {
    const bytes = Number(index[metric]);
    return Number.isFinite(bytes) && bytes >= min && bytes <= max;
  });
}

/** Byte-weighted partitioning with prefix sums and an explicit stack.
 * Avoids recursive calls and repeated array slicing on large or skewed clusters.
 */
export function layoutIndexTreemap(indices: IndexInfo[], metric: StorageMetric, width = 1000, height = 560): TreemapRect[] {
  const items: Item[] = indices.map(index => {
    const bytes = Number(index[metric]);
    const weight = Number.isFinite(bytes) ? Math.max(0, bytes) : 0;
    return { index, bytes: weight, weight };
  }).filter(item => item.weight > 0).sort((a, b) => b.weight - a.weight || a.index.name.localeCompare(b.index.name));
  const total = items.reduce((sum, item) => sum + item.weight, 0);
  if (!items.length || !(total > 0) || !(width > 0) || !(height > 0)) return [];

  const prefix = new Float64Array(items.length + 1);
  for (let i = 0; i < items.length; i++) prefix[i + 1] = prefix[i] + items[i].weight;
  const result: TreemapRect[] = new Array(items.length);
  const stack: Array<{ start: number; end: number; rect: Rect }> = [
    { start: 0, end: items.length, rect: { x: 0, y: 0, width, height } },
  ];

  while (stack.length) {
    const current = stack.pop()!;
    const { start, end, rect } = current;
    if (end - start === 1) {
      const item = items[start];
      result[start] = { ...rect, index: item.index, bytes: item.bytes, share: item.weight / total };
      continue;
    }

    const subsetTotal = prefix[end] - prefix[start];
    const target = prefix[start] + subsetTotal / 2;
    let low = start + 1;
    let high = end - 1;
    while (low < high) {
      const mid = (low + high) >>> 1;
      if (prefix[mid] < target) low = mid + 1;
      else high = mid;
    }
    const split = low;
    const firstTotal = prefix[split] - prefix[start];
    const ratio = firstTotal / subsetTotal;
    if (rect.width >= rect.height) {
      const firstWidth = rect.width * ratio;
      stack.push({ start: split, end, rect: { x: rect.x + firstWidth, y: rect.y, width: rect.width - firstWidth, height: rect.height } });
      stack.push({ start, end: split, rect: { x: rect.x, y: rect.y, width: firstWidth, height: rect.height } });
    } else {
      const firstHeight = rect.height * ratio;
      stack.push({ start: split, end, rect: { x: rect.x, y: rect.y + firstHeight, width: rect.width, height: rect.height - firstHeight } });
      stack.push({ start, end: split, rect: { x: rect.x, y: rect.y, width: rect.width, height: firstHeight } });
    }
  }
  return result;
}

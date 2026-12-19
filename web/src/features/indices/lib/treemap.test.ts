import { describe, expect, it } from 'vitest';
import { getSimilarSizeIndices, layoutIndexTreemap } from './treemap';
import type { IndexInfo } from '@/services/api';

const index = (name: string, store_bytes: number) => ({ name, store_bytes, primary_store_bytes: store_bytes / 2 }) as IndexInfo;

describe('layoutIndexTreemap', () => {
  it('allocates exact area shares by stored bytes', () => {
    const rects = layoutIndexTreemap([index('small', 10), index('large', 30)], 'store_bytes', 1000, 500);
    expect(rects).toHaveLength(2);
    const area = (rect: typeof rects[number]) => rect.width * rect.height;
    const totalArea = rects.reduce((sum, rect) => sum + area(rect), 0);
    const large = rects.find(rect => rect.index.name === 'large')!;
    expect(area(large) / totalArea).toBeCloseTo(0.75, 10);
    expect(large.share).toBeCloseTo(0.75, 10);
  });

  it('handles highly skewed clusters with many indices without recursive stack growth', () => {
    const indices = [index('dominant', 1_000_000_000), ...Array.from({ length: 15_000 }, (_, i) => index(`tiny-${i}`, 1))];
    const rects = layoutIndexTreemap(indices, 'store_bytes');
    expect(rects).toHaveLength(indices.length);
    expect(rects.every(rect => Number.isFinite(rect.x + rect.y + rect.width + rect.height))).toBe(true);
    expect(rects.reduce((sum, rect) => sum + rect.share, 0)).toBeCloseTo(1, 8);
  });

  it('omits zero-sized indices and returns an empty map for no measurable storage', () => {
    expect(layoutIndexTreemap([index('zero', 0)], 'store_bytes')).toEqual([]);
    expect(layoutIndexTreemap([index('zero', 0), index('valid', 100)], 'store_bytes')).toHaveLength(1);
  });
});


describe('getSimilarSizeIndices', () => {
  it('isolates a comparable size band so small indices can be re-laid out independently', () => {
    const indices = [index('huge', 10_000), index('small-a', 100), index('small-b', 180), index('small-c', 350), index('tiny', 20)];
    expect(getSimilarSizeIndices(indices, 'store_bytes', 180).map(item => item.name).sort()).toEqual(['small-a','small-b','small-c']);
  });
  it('returns no peers for invalid selected sizes', () => {
    expect(getSimilarSizeIndices([index('small', 100)], 'store_bytes', 0)).toEqual([]);
  });
});

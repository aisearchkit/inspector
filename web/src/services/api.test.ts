import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, api } from './api';
import i18n from '@/shared/i18n';

afterEach(() => vi.unstubAllGlobals());

describe('request failure and recovery contract', () => {
  it('surfaces an upstream HTTP failure with its status and message', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({error:'cluster returned 502 Bad Gateway'}), {status:502, headers:{'Content-Type':'application/json'}})));
    await expect(api.performance(1, '60m')).rejects.toMatchObject({name:'ApiError',status:502,message:'cluster returned 502 Bad Gateway',detail:'cluster returned 502 Bad Gateway'});
  });
  it('prevents server errors from leaking the opposite locale', async () => {
    await i18n.changeLanguage('zh-CN');
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({error:'cluster returned 502 Bad Gateway'}), {status:502, headers:{'Content-Type':'application/json'}})));
    await expect(api.performance(1, '60m')).rejects.toMatchObject({message:'请求失败',detail:'cluster returned 502 Bad Gateway'});
    await i18n.changeLanguage('en-US');
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({error:'集群连接失败'}), {status:502, headers:{'Content-Type':'application/json'}})));
    await expect(api.performance(1, '60m')).rejects.toMatchObject({message:'Request failed',detail:'集群连接失败'});
  });
  it('turns a disconnected network into an actionable service error', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    await expect(api.history(1)).rejects.toMatchObject({name:'ApiError',message:'Unable to reach the Inspect service. Check that it is running and try again.'});
  });
  it('preserves cancellation semantics instead of reporting a network outage', async () => {
    const controller = new AbortController(); controller.abort();
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new DOMException('Aborted','AbortError')));
    await expect(api.history(1, controller.signal)).rejects.toMatchObject({name:'ApiError',message:'Request was cancelled'});
  });
  it('recovers on a subsequent request after a failed request', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({error:'temporarily unavailable'}), {status:503,headers:{'Content-Type':'application/json'}}))
      .mockResolvedValueOnce(new Response(JSON.stringify({items:[],total:0,page:1,page_size:20}), {status:200,headers:{'Content-Type':'application/json'}}));
    vi.stubGlobal('fetch', fetchMock);
    await expect(api.history(1)).rejects.toBeInstanceOf(ApiError);
    await expect(api.history(1)).resolves.toEqual({items:[],total:0,page:1,page_size:20});
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});


describe('database-backed history query contract', () => {
  it('sends pagination, sorting, search and filters as server query parameters', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({items:[],total:41,page:2,page_size:10}), {status:200,headers:{'Content-Type':'application/json'}}));
    vi.stubGlobal('fetch', fetchMock);
    const result = await api.history(7, undefined, {pageIndex:1,pageSize:10,sorting:{id:'finding_count',direction:'desc'},globalFilter:'completed',filters:{'status.eq':'completed'},snapshot:41});
    expect(result.total).toBe(41);
    const url = String(fetchMock.mock.calls[0][0]);
    expect(url).toContain('page=2'); expect(url).toContain('page_size=10'); expect(url).toContain('sort=finding_count'); expect(url).toContain('order=desc'); expect(url).toContain('q=completed'); expect(url).toContain('filter.status.eq=completed'); expect(url).toContain('snapshot=41');
  });
});

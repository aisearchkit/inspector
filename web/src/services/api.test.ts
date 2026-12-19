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
      .mockResolvedValueOnce(new Response(JSON.stringify([]), {status:200,headers:{'Content-Type':'application/json'}}));
    vi.stubGlobal('fetch', fetchMock);
    await expect(api.history(1)).rejects.toBeInstanceOf(ApiError);
    await expect(api.history(1)).resolves.toEqual([]);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});

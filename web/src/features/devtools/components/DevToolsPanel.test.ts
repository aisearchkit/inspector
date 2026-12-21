import { describe, expect, it } from 'vitest';
import { buildConsoleCurl, isMutatingDevtoolsRequest, parseConsoleRequest } from './DevToolsPanel';

describe('DevTools operation safety policy', () => {
  it('allows GET requests without operation mode', () => {
    expect(isMutatingDevtoolsRequest('GET', '/_cluster/health')).toBe(false);
  });

  it.each(['/_search', '/logs-*/_search', '/_count', '/_msearch', '/_field_caps', '/_validate/query', '/_analyze', '/_terms_enum', '/_rank_eval', '/_search_shards', '/_cluster/allocation/explain'])('allows allowlisted read-only POST endpoint %s', path => {
    expect(isMutatingDevtoolsRequest('POST', path)).toBe(false);
  });

  it.each(['PUT', 'PATCH', 'DELETE', 'POST'])('requires operation mode for mutating method %s', method => {
    expect(isMutatingDevtoolsRequest(method, '/my-index/_doc/1')).toBe(true);
  });
});

describe('Kibana-style Console request parsing', () => {
  it('parses the active editor request without relying on delayed React state', () => {
    expect(parseConsoleRequest('GET /_cluster/health')).toEqual({ method: 'GET', path: '/_cluster/health', body: '' });
    expect(parseConsoleRequest('POST /logs-*/_search\n{\n  \"query\": { \"match_all\": {} }\n}')).toEqual({ method: 'POST', path: '/logs-*/_search', body: '{\n  \"query\": { \"match_all\": {} }\n}' });
  });
  it('returns null for an incomplete request line', () => { expect(parseConsoleRequest('GET')).toBeNull(); });
});


describe('Console cURL export', () => {
  it('exports method, endpoint and JSON body with shell-safe quoting', () => {
    expect(buildConsoleCurl({ method: 'POST', path: '/logs-*/_search', body: '{\"query\":{\"match_all\":{}}}' }, 'https://es.example.test:9200', 'basic')).toContain("curl -X POST 'https://es.example.test:9200/logs-*/_search'");
    expect(buildConsoleCurl({ method: 'GET', path: '/_cluster/health', body: '' }, 'https://es.example.test:9200', 'basic')).toContain("-u '<username>:<password>'");
    const safe = buildConsoleCurl({ method: 'GET', path: '/_cluster/health', body: '' }, 'https://alice:secret@es.example.test:9200/base?token=hidden#frag', 'basic');
    expect(safe).toContain('https://es.example.test:9200/base/_cluster/health');
    expect(safe).not.toContain('secret');
    expect(safe).not.toContain('hidden');
    expect(buildConsoleCurl({ method: 'GET', path: '/_cluster/health', body: '' })).not.toContain('--data-raw');
    const withProxy = buildConsoleCurl({ method: 'GET', path: '/_cluster/health', body: '' }, 'https://es.example.test:9200', '', 'http://proxy-user:proxy-secret@proxy.example.test:7890?token=hidden');
    expect(withProxy).toContain("--proxy 'http://proxy.example.test:7890'");
    expect(withProxy).not.toContain('proxy-secret');
    expect(withProxy).not.toContain('hidden');
  });
});

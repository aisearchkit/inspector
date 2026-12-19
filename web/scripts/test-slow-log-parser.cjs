const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

const source = fs.readFileSync(path.join(__dirname, '../src/features/offline-analysis/lib/slow-log-parser.ts'), 'utf8');
const javascript = ts.transpile(source, { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 });
const transpiledModule = { exports: {} };
new Function('module', 'exports', 'require', javascript)(transpiledModule, transpiledModule.exports, require);
const { analyzeSlowLog } = transpiledModule.exports;

const jsonLines = [
  JSON.stringify({ '@timestamp': '2026-12-13T10:00:00.000Z', 'log.level': 'WARN', 'log.logger': 'index.search.slowlog.query', 'node.name': 'data-1', 'node.id': 'node-id-1', index: { name: 'orders' }, shard: 2, took: '125ms', search_type: 'QUERY_THEN_FETCH', id: 'event-1', source: { query: { bool: { must: [{ match: { 'customer.email': 'alice@example.com' } }, { term: { status: 'paid' } }] } }, password: 'do-not-leak' } }),
  JSON.stringify({ timestamp: '2026-12-13T10:00:10Z', logger: 'index.search.slowlog.query', node_name: 'data-1', index: 'orders', shard: 2, took_millis: 250, source: { query: { bool: { must: [{ match: { 'customer.email': 'bob@example.com' } }, { term: { status: 'pending' } }] } } } }),
  JSON.stringify({ '@timestamp': '2026-12-13T10:00:20Z', component: 'index.indexing.slowlog.index', node: { name: 'data-2', id: 'node-id-2' }, index: { name: 'products' }, shard: '0', took_nanos: 9000000, source_event_id: 'event-3', source: { doc: { title: 'private title' } } }),
].join('\n');
const json = analyzeSlowLog(jsonLines, 'slowlog.ndjson');
assert.equal(json.parsed_events, 3);
assert.equal(json.summary.search_count, 2);
assert.equal(json.summary.indexing_count, 1);
assert.equal(json.events[0].node_name, 'data-1');
assert.equal(json.events[0].node_id, 'node-id-1');
assert.equal(json.events[0].index, 'orders');
assert.equal(json.events[0].shard, 2);
assert.equal(json.events[0].took_ms, 125);
assert.equal(json.events[2].took_ms, 9);
const openSearch = analyzeSlowLog(JSON.stringify({ type: 'index_search_slowlog', timestamp: '2026-12-13T10:00:30Z', node: 'os-data-1', index: 'customers', shard: '1', took_millis: 75, search_type: 'DFS_QUERY_THEN_FETCH', id: 'os-event-1' }), 'opensearch-slowlog.json');
assert.equal(openSearch.parsed_events, 1);
assert.equal(openSearch.events[0].operation, 'search');
assert.equal(openSearch.events[0].node_name, 'os-data-1');
assert.equal(openSearch.events[0].index, 'customers');
assert.equal(openSearch.events[0].shard, 1);
assert.equal(openSearch.events[0].took_ms, 75);
assert.equal(json.events[0].source_event_id, 'event-1');
assert.equal(json.events[0].timestamp_timezone_known, true);
assert.equal(json.query_groups.length, 2);
assert.equal(json.query_groups[0].count, 2);
assert.ok(!JSON.stringify(json).includes('alice@example.com'));
assert.ok(!JSON.stringify(json).includes('do-not-leak'));
assert.ok(!JSON.stringify(json).includes('private title'));
assert.equal(json.events[0].query_fingerprint, json.events[1].query_fingerprint);
assert.ok(json.events[0].query_summary.includes('customer.email'));
assert.ok(!json.events[0].query_summary.includes('must'));

const plain = '[2026-12-13T10:01:00,123][WARN ][i.s.s.query] [es-data-3] [catalog][4] took[42.5ms], took_millis[42], search_type[QUERY_THEN_FETCH], source[{"query":{"match":{"name":"sensitive literal"}}}], id[plain-event-1]';
const old = analyzeSlowLog(plain, 'elasticsearch-slow.log');
assert.equal(old.parsed_events, 1);
assert.equal(old.events[0].node_name, 'es-data-3');
assert.equal(old.events[0].index, 'catalog');
assert.equal(old.events[0].shard, 4);
assert.equal(old.events[0].operation, 'search');
assert.equal(old.events[0].took_ms, 42.5);
assert.equal(old.events[0].source_event_id, 'plain-event-1');
assert.equal(old.events[0].timestamp_timezone_known, false);
assert.ok(old.warnings.some(warning => warning.includes('no explicit timezone')));
assert.ok(!JSON.stringify(old).includes('sensitive literal'));

const indexing = '[2026-12-13T10:02:00.000Z][WARN ][i.i.s.index] [es-data-4] [catalog][1] took[2.5ms], took_millis[2], id[index-event]';
const indexResult = analyzeSlowLog(indexing, 'easysearch-index-slow.log');
assert.equal(indexResult.summary.indexing_count, 1);
assert.equal(indexResult.events[0].operation, 'indexing');
assert.equal(indexResult.events[0].timestamp_timezone_known, true);


const structuredMessage = analyzeSlowLog(JSON.stringify({
  timestamp: '2026-12-13T10:03:00.000Z', component: 'i.s.s.query', node_name: 'data-5',
  message: '[message-index][3] took[9ms], took_millis[9], search_type[QUERY_THEN_FETCH], source[{"query":{"term":{"id":123}}}], id[message-event]',
}), 'structured-message.json');
assert.equal(structuredMessage.parsed_events, 1);
assert.equal(structuredMessage.events[0].node_name, 'data-5');
assert.equal(structuredMessage.events[0].index, 'message-index');
assert.equal(structuredMessage.events[0].shard, 3);
assert.equal(structuredMessage.events[0].took_ms, 9);
assert.equal(structuredMessage.events[0].source_event_id, 'message-event');
assert.equal(structuredMessage.events[0].timestamp_timezone_known, true);
assert.ok(!JSON.stringify(structuredMessage).includes('123'));

const localTime = analyzeSlowLog(JSON.stringify({ timestamp: '2026-12-13T10:04:00', logger: 'index.search.slowlog.query', node_name: 'data-1', took_millis: 10 }), 'local-time.json');
assert.equal(localTime.events[0].timestamp_timezone_known, false);
assert.ok(localTime.warnings.some(warning => warning.includes('no explicit timezone')));

const empty = analyzeSlowLog('ordinary application log line\nnot a slow log', 'empty.log');
assert.equal(empty.parsed_events, 0);
assert.equal(empty.unparsed_lines, 2);
assert.ok(empty.warnings.length > 0);

const tooMany = Array.from({ length: 25010 }, (_, index) => JSON.stringify({ timestamp: '2026-12-13T10:00:00Z', logger: 'index.search.slowlog.query', node_name: 'node', index: 'idx', took_millis: index, source: { query: { match_all: {} } } })).join('\n');
const capped = analyzeSlowLog(tooMany, 'large.ndjson');
assert.equal(capped.parsed_events, 25000);
assert.ok(capped.warnings.some(warning => warning.includes('25,000')));

const oversizedJSON = JSON.stringify({ timestamp: '2026-12-13T10:00:00Z', logger: 'index.search.slowlog.query', took_millis: 10, source: { query: { match: { field: 'x'.repeat(1_048_600) } } } });
const oversizedLine = analyzeSlowLog(oversizedJSON, 'oversized-line.ndjson');
assert.equal(oversizedLine.parsed_events, 0);
assert.ok(oversizedLine.warnings.some(warning => warning.includes('1 MiB')));
console.log('Slow-log parser tests passed (JSON/NDJSON, Elasticsearch text, operation detection, redaction, fingerprinting, bounds).');

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

const source = fs.readFileSync(path.join(__dirname, '../src/features/offline-analysis/lib/gc-parser.ts'), 'utf8');
const javascript = ts.transpile(source, { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 });
const transpiledModule = { exports: {} };
new Function('module', 'exports', 'require', javascript)(transpiledModule, transpiledModule.exports, require);
const { analyzeGCLog } = transpiledModule.exports;

const unified = [
  '[2026-12-11T12:00:00.000+0000][info][gc] GC(0) Pause Young (Normal) (G1 Evacuation Pause) 100M->40M(512M) 12.5ms',
  '[2026-12-11T12:01:00.000+0000][info][gc] GC(1) Pause Full (System.gc()) 400M->80M(512M) 1.25s',
  '[2026-12-11T12:02:00.000+0000][info][gc] GC(2) Pause Remark 80M->79M(512M) 2.5ms',
].join('\n');
const modern = analyzeGCLog(unified, 'gc.log');
assert.equal(modern.parsed_events, 3);
assert.equal(modern.summary.young_count, 1);
assert.equal(modern.summary.full_count, 1);
assert.equal(modern.events[2].kind, 'other');
assert.equal(modern.events[0].heap_before_bytes, 100 * 1024 * 1024);
assert.equal(modern.events[1].pause_ms, 1250);
assert.equal(modern.summary.p95_pause_ms, 1250);
assert.ok(modern.summary.estimated_allocation_rate_bytes_per_sec > 0);
assert.ok(modern.summary.peak_allocation_rate_bytes_per_sec >= modern.summary.estimated_allocation_rate_bytes_per_sec);
assert.ok(modern.events[1].estimated_allocation_rate_bytes_per_sec > 0);

const legacy = '[GC (Allocation Failure) 123456K->23456K(256000K), 0.0123456 secs]\n[Full GC 23456K->12000K(256000K), 1.234 secs]';
const old = analyzeGCLog(legacy, 'legacy.log');
assert.equal(old.parsed_events, 2);
assert.equal(old.summary.full_count, 1);
assert.ok(Math.abs(old.events[0].pause_ms - 12.3456) < 0.001);
assert.equal(old.events[0].heap_before_bytes, 123456 * 1024);

const empty = analyzeGCLog('ordinary application log line', 'empty.log');
assert.equal(empty.parsed_events, 0);
assert.ok(empty.warnings.length > 0);

const manyEvents = Array.from({ length: 25001 }, (_, index) => `[2026-12-11T12:00:${String(index % 60).padStart(2, '0')}.000+0000][info][gc] GC(${index}) Pause Young 10M->5M(100M) 1ms`).join('\n');
const capped = analyzeGCLog(manyEvents, 'large.log');
assert.equal(capped.total_lines, 25001);
assert.equal(capped.parsed_events, 25000);
assert.ok(capped.warnings.some(warning => warning.includes('first 25,000')));
console.log('GC parser tests passed (unified, legacy, generic pause, heap accounting, percentiles, empty input).');

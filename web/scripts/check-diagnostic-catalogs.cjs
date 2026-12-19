const fs = require('node:fs');
const path = require('node:path');
const locales = ['en-US', 'zh-CN'];
const manifest = JSON.parse(fs.readFileSync(path.join(__dirname, '../../internal/diagnostics/rules.json'), 'utf8'));
if (manifest.schema_version !== 1 || !Array.isArray(manifest.rules)) throw new Error('Invalid diagnostic rule manifest schema');
const ruleCodes = manifest.rules.map(rule => rule.code);
if (new Set(ruleCodes).size !== ruleCodes.length) throw new Error('Duplicate diagnostic rule code in manifest');
const fields = { finding: ['title','summary','recommendation'] };
const supportingCatalogs = { rootCause: ['ROOT_CAUSE_ALLOCATION_DISK_WATERMARK','ROOT_CAUSE_ALLOCATION_ALLOCATION_CONSTRAINTS','ROOT_CAUSE_ALLOCATION_ALLOCATION_DISABLED','ROOT_CAUSE_ALLOCATION_SHARD_LIMIT','ROOT_CAUSE_ALLOCATION_ALLOCATION_DECIDER','ROOT_CAUSE_UNASSIGNED_SHARDS','ROOT_CAUSE_JVM_HEAP_PRESSURE','ROOT_CAUSE_THREAD_POOL_REJECTIONS','ROOT_CAUSE_INDEX_NO_REPLICAS','ROOT_CAUSE_SHARD_PLACEMENT_SKEW','ROOT_CAUSE_CONCURRENT_NODE_PRESSURE','ROOT_CAUSE_SHARD_CONCENTRATION_CPU','ROOT_CAUSE_GC_SERVICE_TIME','ROOT_CAUSE_OLD_GC_HIGH_HEAP','ROOT_CAUSE_HEAP_GROWTH_GC','ROOT_CAUSE_HEAP_FORECAST','ROOT_CAUSE_HEAP_TREND','ROOT_CAUSE_INDEX_NODE_HOTSPOT'], recommendation: ['RECOMMENDATION_INFERRED','RECOMMENDATION_OBSERVED_CONDITION','RECOMMENDATION_CONFIGURATION_RISK','RECOMMENDATION_CORRELATED_CONDITION'] };
const supportingFields = { rootCause: ['title','description'], recommendation: ['title','action','risk','verification'] };
function get(object, dotted) { return dotted.split('.').reduce((value, key) => value && value[key], object); }
let failed = false;
for (const locale of locales) {
  const catalog = JSON.parse(fs.readFileSync(path.join(__dirname, '../src/shared/i18n/locales', locale, 'features.json'), 'utf8'));
  for (const code of ruleCodes) for (const field of fields.finding) {
    const key = `diagnostic.finding.${code}.${field}`;
    if (typeof get(catalog, key) !== 'string' || !get(catalog, key).trim()) {
      failed = true;
      process.stderr.write(`${locale}: missing ${key}\n`);
    }
  }
  for (const [kind, codes] of Object.entries(supportingCatalogs)) for (const code of codes) for (const field of supportingFields[kind]) {
    const key = `diagnostic.${kind}.${code}.${field}`;
    if (typeof get(catalog, key) !== 'string' || !get(catalog, key).trim()) { failed = true; process.stderr.write(`${locale}: missing ${key}\n`); }
  }
  for (const rule of manifest.rules) {
    if (rule.schema_version !== manifest.schema_version) { failed = true; process.stderr.write(`manifest: ${rule.code} schema_version mismatch\n`); }
    for (const param of rule.params || []) {
      if (!['string', 'integer', 'number', 'boolean'].includes(param.type) || !param.name || typeof param.required !== 'boolean') {
        failed = true; process.stderr.write(`manifest: invalid parameter schema for ${rule.code}.${param.name || '<unnamed>'}\n`);
      }
    }
    const messages = fields.finding.map(field => get(catalog, `diagnostic.finding.${rule.code}.${field}`) || '').join(' ');
    for (const [, name] of messages.matchAll(/\{\{\s*([a-zA-Z0-9_]+)\s*\}\}/g)) {
      if (!(rule.params || []).some(param => param.name === name)) {
        failed = true; process.stderr.write(`${locale}: ${rule.code} summary placeholder ${name} is missing from the rule manifest\n`);
      }
    }
  }
}
if (failed) process.exit(1);
process.stdout.write(`Diagnostic catalogs cover all ${manifest.rules.length} manifest rules in en-US and zh-CN.\n`);

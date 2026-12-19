const fs = require('node:fs');
const path = require('node:path');
const zlib = require('node:zlib');

const outputDir = path.resolve(__dirname, '../.public');
const html = fs.readFileSync(path.join(outputDir, 'index.html'), 'utf8');
const assets = new Set();
for (const match of html.matchAll(/(?:src|href)="(\/assets\/[^\"]+\.js)"/g)) assets.add(match[1]);
if (!assets.size) throw new Error('No initial JavaScript assets found in .public/index.html');
const rows = [...assets].map(url => {
  const file = path.join(outputDir, url.replace(/^\/assets\//, 'assets/'));
  const bytes = fs.readFileSync(file);
  return { url, gzip: zlib.gzipSync(bytes, { level: 9 }).length };
});
const total = rows.reduce((sum, row) => sum + row.gzip, 0);
const budget = 150 * 1024;
console.log('Initial JavaScript (HTML entry + modulepreload):');
for (const row of rows) console.log(`  ${(row.gzip / 1024).toFixed(2)} KiB gzip  ${row.url}`);
console.log(`Total: ${(total / 1024).toFixed(2)} KiB gzip / ${(budget / 1024).toFixed(0)} KiB budget`);
if (total > budget) process.exitCode = 1;

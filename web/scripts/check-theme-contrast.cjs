const fs = require('node:fs');
const path = require('node:path');
const css = fs.readFileSync(path.join(__dirname, '../src/styles/globals.css'), 'utf8');
function block(selector) {
  const start = css.indexOf(selector);
  if (start < 0) throw new Error(`Missing theme selector: ${selector}`);
  const open = css.indexOf('{', start), close = css.indexOf('}', open);
  return css.slice(open + 1, close);
}
function tokens(source) {
  return Object.fromEntries([...source.matchAll(/--([\w-]+):\s*([\d.]+)\s+([\d.]+)%\s+([\d.]+)%/g)].map(m => [m[1], [+m[2], +m[3], +m[4]]]));
}
function rgb([h, s, l]) {
  s /= 100; l /= 100;
  const c = (1 - Math.abs(2 * l - 1)) * s, x = c * (1 - Math.abs((h / 60) % 2 - 1)), m = l - c / 2;
  const [r, g, b] = h < 60 ? [c, x, 0] : h < 120 ? [x, c, 0] : h < 180 ? [0, c, x] : h < 240 ? [0, x, c] : h < 300 ? [x, 0, c] : [c, 0, x];
  return [r + m, g + m, b + m];
}
function luminance(color) { return color.map(v => v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4).reduce((sum, v, i) => sum + v * [.2126, .7152, .0722][i], 0); }
function ratio(a, b) { const [high, low] = [luminance(rgb(a)), luminance(rgb(b))].sort((x, y) => y - x); return (high + .05) / (low + .05); }
const themes = { light: tokens(block(':root')), dark: tokens(block('.dark')) };
const checks = [['foreground', 'background'], ['muted-foreground', 'background'], ['muted-foreground', 'muted'], ['card-foreground', 'card'], ['popover-foreground', 'popover'], ['primary-foreground', 'primary'], ['secondary-foreground', 'secondary'], ['accent-foreground', 'accent']];
let failures = 0;
for (const [name, values] of Object.entries(themes)) {
  for (const [fg, bg] of checks) {
    if (!values[fg] || !values[bg]) { console.error(`[${name}] Missing token ${!values[fg] ? fg : bg}`); failures++; continue; }
    const value = ratio(values[fg], values[bg]);
    console.log(`[${name}] ${fg} / ${bg}: ${value.toFixed(2)}:1`);
    if (value < 4.5) { console.error(`  FAIL: requires 4.5:1 for normal text`); failures++; }
  }
}
if (failures) process.exitCode = 1;
else console.log('Theme contrast checks passed (WCAG AA normal-text threshold).');

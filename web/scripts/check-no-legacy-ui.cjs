const fs = require('node:fs');
const path = require('node:path');
const root = path.resolve(__dirname, '..');
const pkg = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'));
const dependencies = { ...pkg.dependencies, ...pkg.devDependencies };
const forbiddenPackages = Object.keys(dependencies).filter(name => name === 'antd' || name.startsWith('@ant-design/') || name.startsWith('@radix-ui/'));
const forbiddenTokens = ['from \'antd\'', 'from "antd"', '@ant-design/', '@radix-ui/', '.ant-'];
const extensions = new Set(['.ts', '.tsx', '.js', '.jsx', '.less', '.css']);
const violations = [...forbiddenPackages.map(name => `dependency: ${name}`)];
function walk(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const file = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(file);
    else if (extensions.has(path.extname(entry.name))) {
      const content = fs.readFileSync(file, 'utf8');
      for (const token of forbiddenTokens) if (content.includes(token)) violations.push(`${path.relative(root, file)}: ${token}`);
    }
  }
}
walk(path.join(root, 'src'));
const vite = fs.readFileSync(path.join(root, 'vite.config.ts'), 'utf8');
if (/antd|@ant-design|@radix-ui/.test(vite)) violations.push('vite.config.ts contains legacy UI chunk configuration');
if (violations.length) { console.error('Legacy UI dependencies/references found:\n' + violations.join('\n')); process.exit(1); }
console.log('No Ant Design, Ant Design Icons, or Radix UI dependencies/references remain in frontend source/build config.');

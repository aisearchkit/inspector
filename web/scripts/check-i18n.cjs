const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');
const root = path.join(__dirname, '../src');
const localeRoot = path.join(root, 'shared/i18n/locales');
const namespaces = ['common', 'settings', 'features'];
const languages = ['en-US', 'zh-CN'];
let failed = false;
const catalogs = Object.fromEntries(languages.map(language => [language, Object.fromEntries(namespaces.map(namespace => [namespace, JSON.parse(fs.readFileSync(path.join(localeRoot, language, `${namespace}.json`), 'utf8'))]))]));
const keys = new Set();
function flattenKeys(value, prefix = '') {
  return Object.entries(value).flatMap(([key, child]) => {
    const path = prefix ? `${prefix}.${key}` : key;
    return child && typeof child === 'object' && !Array.isArray(child)
      ? flattenKeys(child, path)
      : [path];
  }).sort();
}
for (const namespace of namespaces) {
  const reference = flattenKeys(catalogs['en-US'][namespace]);
  for (const language of languages) {
    const current = flattenKeys(catalogs[language][namespace]);
    const missing = reference.filter(key => !current.includes(key));
    const extra = current.filter(key => !reference.includes(key));
    for (const key of current) keys.add(key);
    if (missing.length || extra.length) {
      failed = true;
      console.error(`${namespace}/${language}: missing [${missing.join(', ')}], extra [${extra.join(', ')}]`);
    }
  }
  console.log(`${namespace}: ${reference.length} nested keys present in both locales`);
}
function scan(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const file = path.join(dir, entry.name);
    if (entry.isDirectory()) { scan(file); continue; }
    if (!/\.(tsx|ts)$/.test(file) || file.includes('.test.')) continue;
    const source = fs.readFileSync(file, 'utf8');
    if (source.includes('getFixedT(null')) { failed = true; console.error(`${path.relative(root, file)}: module-level fixed translator is forbidden; use useTranslation() in components`); }
    const kind = file.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
    const sf = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true, kind);
    function visit(node) {
      if (ts.isCallExpression(node)) {
        const expression = node.expression;
        const isTranslation = ts.isIdentifier(expression) && expression.text === 't' || ts.isPropertyAccessExpression(expression) && expression.name.text === 't';
        const key = node.arguments[0];
        if (isTranslation && key && ts.isStringLiteralLike(key) && !keys.has(key.text)) {
          failed = true;
          console.error(`${path.relative(root, file)}:${sf.getLineAndCharacterOfPosition(key.getStart(sf)).line + 1}: missing translation key "${key.text}"`);
        }
      }
      if (ts.isJsxText(node)) {
        const value = node.text.trim();
        if (/[\u4e00-\u9fff]/.test(value)) {
          failed = true;
          console.error(`${path.relative(root, file)}:${sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1}: untranslated Chinese JSX text "${value}"`);
        } else if (/[A-Za-z]{2}/.test(value) && !['ms', 'Inspect', 'ESInspector'].includes(value)) {
          failed = true;
          console.error(`${path.relative(root, file)}:${sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1}: untranslated English JSX text "${value}"`);
        }
      }
      if (ts.isJsxAttribute(node) && node.initializer && ts.isStringLiteral(node.initializer) && ['placeholder', 'title', 'aria-label', 'alt', 'label', 'empty', 'description'].includes(node.name.getText(sf))) {
        const value = node.initializer.text;
        if (/[\u4e00-\u9fff]/.test(value) || /[A-Za-z]{2}/.test(value) && !value.startsWith('http') && !value.startsWith('/') && !value.startsWith('ESInspector')) {
          failed = true;
          console.error(`${path.relative(root, file)}:${sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1}: untranslated JSX attribute ${node.name.getText(sf)}="${value}"`);
        }
      }
      ts.forEachChild(node, visit);
    }
    visit(sf);
  }
}
scan(root);
if (failed) process.exit(1);
console.log(`Translation source check passed (${keys.size} unique keys).`);

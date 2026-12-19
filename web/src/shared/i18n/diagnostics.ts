import i18n from './index';
import './features';

type MessageParams = Record<string, unknown> | undefined;

/** Resolve backend semantic message codes; never use English copy as a lookup key. */
export function diagnosticMessage(
  code: string | undefined,
  field: string,
  params: MessageParams,
  fallback: string,
  kind: 'finding' | 'rootCause' | 'recommendation' | 'rule' | 'inspection' = 'finding',
): string {
  const localizedFallback = () => {
    const isChinese = i18n.language.toLowerCase().startsWith('zh');
    const containsChinese = /[\u4e00-\u9fff]/.test(fallback);
    const containsLatinWords = /[A-Za-z]{2,}/.test(fallback);
    if (isChinese && !containsChinese && containsLatinWords) return i18n.t('Diagnostic details unavailable', { ns: 'features' });
    if (!isChinese && containsChinese) return i18n.t('Diagnostic details unavailable', { ns: 'features' });
    return fallback;
  };
  if (!code) return localizedFallback();
  const key = `diagnostic.${kind}.${code}.${field}`;
  if (!i18n.exists(key, { ns: 'features', lng: i18n.language })) return localizedFallback();
  const translated = i18n.t(key, { ns: 'features', ...(params ?? {}) });
  // Historical inspection snapshots predate message_params. Never show raw
  // interpolation tokens when rendering those records; keep their legacy copy.
  const missingParameter = translated.match(/{{\s*([\w.]+)\s*}}/g);
  if (missingParameter?.some(token => {
    const name = token.slice(2, -2).trim();
    return params?.[name] === undefined || params?.[name] === null;
  })) return localizedFallback();
  return translated;
}

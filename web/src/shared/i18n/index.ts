import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import enCommon from './locales/en-US/common.json';
import zhCommon from './locales/zh-CN/common.json';
import enSettings from './locales/en-US/settings.json';
import zhSettings from './locales/zh-CN/settings.json';

export const supportedLanguages = ['zh-CN', 'en-US'] as const;
export type SupportedLanguage = (typeof supportedLanguages)[number];
const LANGUAGE_KEY = 'inspect-preferences';

function detectLanguage(): SupportedLanguage {
  if (typeof window === 'undefined') return 'en-US';
  try {
    const saved = JSON.parse(window.localStorage.getItem(LANGUAGE_KEY) || '{}').language;
    if (supportedLanguages.includes(saved)) return saved;
  } catch { /* Use browser language when preferences are unavailable. */ }
  return navigator.languages?.some(language => language.toLowerCase().startsWith('zh')) || navigator.language.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en-US';
}

void i18n.use(initReactI18next).init({
  resources: {
    'en-US': { common: enCommon, settings: enSettings },
    'zh-CN': { common: zhCommon, settings: zhSettings },
  },
  lng: detectLanguage(),
  fallbackLng: 'en-US',
  supportedLngs: [...supportedLanguages],
  defaultNS: 'common',
  ns: ['common', 'settings'],
  showSupportNotice: false,
  interpolation: { escapeValue: false },
  returnNull: false,
  initImmediate: false,
});

export default i18n;

import i18n, { type SupportedLanguage } from '@/shared/i18n';
import { useSyncExternalStore } from 'react';

type Preferences = {
  language: SupportedLanguage;
  theme: 'light' | 'dark' | 'system';
  layout: 'comfortable' | 'compact';
  sidebarCollapsed: boolean;
  setLanguage: (language: SupportedLanguage) => void;
  setTheme: (theme: Preferences['theme']) => void;
  setLayout: (layout: Preferences['layout']) => void;
  setSidebarCollapsed: (value: boolean) => void;
};
type Snapshot = Pick<Preferences, 'language' | 'theme' | 'layout' | 'sidebarCollapsed'>;
const STORAGE_KEY = 'inspect-preferences';
const listeners = new Set<() => void>();
function readInitial(): Snapshot {
  const defaults: Snapshot = { language: i18n.language === 'zh-CN' ? 'zh-CN' : 'en-US', theme: 'light', layout: 'comfortable', sidebarCollapsed: false };
  if (typeof window === 'undefined') return defaults;
  try {
    const saved = JSON.parse(window.localStorage.getItem(STORAGE_KEY) || '{}');
    return { ...defaults, ...saved, language: saved.language === 'zh-CN' || saved.language === 'en-US' ? saved.language : defaults.language, theme: ['light', 'dark', 'system'].includes(saved.theme) ? saved.theme : defaults.theme, layout: ['comfortable', 'compact'].includes(saved.layout) ? saved.layout : defaults.layout, sidebarCollapsed: typeof saved.sidebarCollapsed === 'boolean' ? saved.sidebarCollapsed : defaults.sidebarCollapsed };
  } catch { return defaults; }
}
let snapshot = readInitial();
const subscribe = (listener: () => void) => { listeners.add(listener); return () => listeners.delete(listener); };
const getSnapshot = () => snapshot;
function update(patch: Partial<Snapshot>) {
  snapshot = { ...snapshot, ...patch };
  if (typeof window !== 'undefined') window.localStorage.setItem(STORAGE_KEY, JSON.stringify(snapshot));
  listeners.forEach(listener => listener());
}
const actions = {
  setLanguage: (language: Snapshot['language']) => { update({ language }); void i18n.changeLanguage(language); },
  setTheme: (theme: Snapshot['theme']) => update({ theme }),
  setLayout: (layout: Snapshot['layout']) => update({ layout }),
  setSidebarCollapsed: (sidebarCollapsed: boolean) => update({ sidebarCollapsed }),
};
export function useSettingsStore<T>(selector: (state: Preferences) => T): T {
  const state = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
  return selector({ ...state, ...actions });
}

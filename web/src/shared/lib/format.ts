import i18n from '@/shared/i18n';

export function formatBytes(n: number) {
  if (!n) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const index = Math.min(Math.floor(Math.log(n) / Math.log(1024)), units.length - 1);
  return `${(n / 1024 ** index).toFixed(1)} ${units[index]}`;
}
export function formatNumber(n: number) {
  return new Intl.NumberFormat(i18n.resolvedLanguage || i18n.language || undefined).format(n);
}

export function formatDateTime(value: string | number | Date) {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return '—';
  return new Intl.DateTimeFormat(i18n.resolvedLanguage || i18n.language || undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date);
}

export function formatTime(value: string | number | Date) {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return '—';
  return new Intl.DateTimeFormat(i18n.resolvedLanguage || i18n.language || undefined, { timeStyle: 'medium' }).format(date);
}

export function formatPercent(value: number, maximumFractionDigits = 1) {
  if (!Number.isFinite(value)) return '—';
  return new Intl.NumberFormat(i18n.resolvedLanguage || i18n.language || undefined, { style: 'percent', maximumFractionDigits, minimumFractionDigits: 0 }).format(value / 100);
}

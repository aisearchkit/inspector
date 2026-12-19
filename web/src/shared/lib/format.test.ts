import { describe, expect, it } from 'vitest';
import i18n from '@/shared/i18n';
import { formatPercent } from './format';

describe('formatPercent', () => {
  it('formats telemetry percentage values with bounded precision', async () => {
    await i18n.changeLanguage('en-US');
    expect(formatPercent(1.3234126118609588)).toBe('1.3%');
    expect(formatPercent(100)).toBe('100%');
    expect(formatPercent(Number.NaN)).toBe('—');
  });
  it('uses the active locale decimal separator', async () => {
    await i18n.changeLanguage('zh-CN');
    expect(formatPercent(1.3234126118609588)).toBe('1.3%');
  });
});

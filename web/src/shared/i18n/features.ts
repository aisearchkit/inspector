import i18n from './index';
import enFeatures from './locales/en-US/features.json';
import zhFeatures from './locales/zh-CN/features.json';

// Feature copy is loaded with the lazy feature chunk, not the initial application shell.
i18n.addResourceBundle('en-US', 'features', enFeatures, true, true);
i18n.addResourceBundle('zh-CN', 'features', zhFeatures, true, true);

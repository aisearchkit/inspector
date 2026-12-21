import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Globe, Info, Palette, PanelsTopLeft, Save, Settings2, Eraser, Send } from 'lucide-react';
import { toast } from '@/components/ui/toast';
import { api } from '@/services/api';
import { useSettingsStore } from '@/shared/store/settings';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input, PasswordInput } from '@/components/ui/input';
import { SelectField } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';

const fieldClass = 'mb-2 block text-sm font-medium';
const selectClass = 'w-full max-w-xs';

export function SettingsPanel() {
  const { t } = useTranslation('settings');
  const language = useSettingsStore(s => s.language);
  const setLanguage = useSettingsStore(s => s.setLanguage);
  const theme = useSettingsStore(s => s.theme);
  const setTheme = useSettingsStore(s => s.setTheme);
  const layout = useSettingsStore(s => s.layout);
  const setLayout = useSettingsStore(s => s.setLayout);
  const collapsed = useSettingsStore(s => s.sidebarCollapsed);
  const setCollapsed = useSettingsStore(s => s.setSidebarCollapsed);
  const [proxyURL, setProxyURL] = useState('');
  const [proxyError, setProxyError] = useState('');
  const [webhookError, setWebhookError] = useState('');
  const [proxyConfigured, setProxyConfigured] = useState(false);
  const [proxyLoading, setProxyLoading] = useState(true);
  const [webhookLoading, setWebhookLoading] = useState(true);
  const [proxyDisplayURL, setProxyDisplayURL] = useState('');
  const [webhookURL, setWebhookURL] = useState('');
  const [webhookConfigured, setWebhookConfigured] = useState(false);
  const [webhookSaving, setWebhookSaving] = useState(false);
  const [webhookTesting, setWebhookTesting] = useState(false);
  const [loading, setLoading] = useState(false);
  const [activeTab, setActiveTab] = useState<'network' | 'appearance' | 'workspace'>('network');

  useEffect(() => {
    api.settings()
      .then(value => { setProxyConfigured(value.proxy_configured); setProxyDisplayURL(value.proxy_display_url || ''); })
      .catch(error => toast.error(error instanceof Error ? error.message : t('Could not load settings')))
      .finally(() => setProxyLoading(false));
    api.webhookSettings().then(value => setWebhookConfigured(value.configured)).catch(error => toast.error(error instanceof Error ? error.message : t('Could not load webhook settings'))).finally(() => setWebhookLoading(false));
  }, []);

  const saveWebhook = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault(); setWebhookError('');
    if (webhookURL.trim()) { try { const parsed = new URL(webhookURL.trim()); if (parsed.protocol !== 'https:' || !parsed.hostname) throw new Error('invalid'); } catch { setWebhookError(t('Enter a valid HTTPS webhook URL.')); return; } }
    setWebhookSaving(true);
    try { const result = await api.saveWebhook(webhookURL); setWebhookConfigured(result.configured); setWebhookURL(''); toast.success(t('Webhook configuration saved. The URL is encrypted in the local database.')); }
    catch (error) { const message = error instanceof Error ? error.message : t('Could not save webhook'); setWebhookError(message); toast.error(message); }
    finally { setWebhookSaving(false); }
  };
  const testWebhook = async () => { setWebhookTesting(true); try { await api.testWebhook(); toast.success(t('Test notification delivered successfully.')); } catch (error) { toast.error(error instanceof Error ? error.message : t('Webhook test failed')); } finally { setWebhookTesting(false); } };

  const saveProxy = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setProxyError('');
    if (proxyURL.trim()) { try { const parsed = new URL(proxyURL.trim()); if (!['http:', 'https:', 'socks5:', 'socks5h:'].includes(parsed.protocol) || !parsed.hostname) throw new Error('invalid'); } catch { setProxyError(t('Enter a valid HTTP, HTTPS or SOCKS5 proxy URL.')); return; } }
    setLoading(true);
    try {
      const result = await api.saveSettings(proxyURL);
      setProxyConfigured(result.proxy_configured);
      setProxyDisplayURL(result.proxy_display_url || '');
      toast.success(t('Global proxy saved. It applies to new outbound cluster requests and survives restart.'));
    } catch (error) {
      const message = error instanceof Error ? error.message : t('Could not save proxy');
      setProxyError(message);
      toast.error(message);
    } finally { setLoading(false); }
  };

  const tabs = [
    { id: 'network' as const, label: t('Network'), icon: Globe },
    { id: 'appearance' as const, label: t('Appearance'), icon: Palette },
    { id: 'workspace' as const, label: t('Workspace'), icon: PanelsTopLeft },
  ];

  return <div className="settings-page">
    <div className="settings-layout">
    <section id={`settings-panel-${activeTab}`} role="tabpanel" aria-labelledby={`settings-tab-${activeTab}`} className="settings-tab-panel">
      {activeTab === 'network' && <Card>
        <CardHeader><CardTitle className="flex items-center gap-2"><Globe className="size-4" />{t('Global proxy')}</CardTitle><CardDescription>{t('Configure the server-side outbound proxy used by cluster connections and background collection.')}</CardDescription></CardHeader>
        <CardContent className="space-y-4">
          <div className="proxy-info-row"><span>{t('Server-side outbound proxy')}</span><button type="button" className="proxy-hint-icon" aria-label={t('Proxy configuration details')} title={t("The proxy is used by all Elasticsearch-compatible cluster connections and background performance collection. Leave empty to use the server's HTTP_PROXY / HTTPS_PROXY environment settings. Changes affect new connections; restart restores the saved configuration.")}><Info size={15}/></button></div>
          {proxyConfigured && <div role="status" className="proxy-configured-hint"><span className="proxy-configured-dot"/><span>{t('A global proxy is configured')}</span>{proxyDisplayURL && <code>{proxyDisplayURL}</code>}<span className="proxy-hint-wrap"><button type="button" className="proxy-hint-icon" aria-label={t('Proxy security details')} title={t('For security, proxy credentials are hidden. The endpoint above omits username, password, query and fragment. Re-enter the full proxy URL only when changing it; use an empty value to disable the application-level proxy.')}><Info size={15}/></button></span></div>}
          <form onSubmit={saveProxy} className="settings-form">
            <div><label className={fieldClass} htmlFor="global-proxy-url">{t('Proxy URL')}</label><Input id="global-proxy-url" aria-invalid={!!proxyError} value={proxyURL} onChange={event => {setProxyURL(event.target.value);if(proxyError)setProxyError('');}} placeholder={proxyConfigured ? t('Saved proxy (credentials hidden) — enter a new URL to change') : 'http://127.0.0.1:7890'} autoComplete="off"/>{proxyError&&<p role="alert" className="mt-1 text-xs text-red-600">{proxyError}</p>}<p className="mt-1 text-xs text-muted-foreground">{t('Examples: http://127.0.0.1:7890 · http://user:password@proxy.example:8080 · socks5://127.0.0.1:1080')}</p></div>
            <div className="settings-form-actions"><Button type="button" variant="outline" onClick={() => setProxyURL('')}><Eraser size={14}/>{t('Clear')}</Button><Button type="submit" disabled={loading||proxyLoading}><Save className="size-4" />{loading ? t('Saving…') : t('Save')}</Button></div>
          </form>
          <div className="border-t pt-4">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2"><div><h3 className="font-semibold">{t('Diagnostic alert webhook')}</h3><p className="mt-1 text-sm text-muted-foreground">{t('Receive firing and recovery notifications. Delivery is asynchronous with bounded retries.')}</p></div><span className={`settings-status-pill ${webhookConfigured?'is-success':''}`}>{webhookLoading?t('Loading…'):webhookConfigured?t('Configured'):t('Not configured')}</span></div>
            <div className="mb-3 rounded-md border border-amber-500/30 bg-amber-500/5 p-3 text-sm"><strong>{t('Encryption key required')}</strong><p className="mt-1 text-muted-foreground">{t('Set a random 32-byte-or-longer INSPECTOR_WEBHOOK_ENCRYPTION_KEY on the server before saving. Keep the key stable across restarts and backups; changing it makes the saved webhook URL unreadable.')}</p><p className="mt-1 text-muted-foreground">{t('Only public HTTPS hosts on port 443 are accepted. Private, loopback and link-local DNS results are blocked.')}</p></div>
            <form onSubmit={saveWebhook} className="space-y-3"><div><label className={fieldClass} htmlFor="diagnostic-webhook-url">{t('Webhook URL')}</label><PasswordInput id="diagnostic-webhook-url" aria-invalid={!!webhookError} value={webhookURL} onChange={event=>{setWebhookURL(event.target.value);if(webhookError)setWebhookError('');}} placeholder={webhookConfigured?t('Saved URL is hidden — enter a new URL to replace it'):'https://hooks.example.com/...'} autoComplete="new-password" showLabel={t('Show password')} hideLabel={t('Hide password')}/>{webhookError&&<p role="alert" className="mt-1 text-xs text-red-600">{webhookError}</p>}<p className="mt-1 text-xs text-muted-foreground">{t('The full URL is never returned by the API or written to application logs. Leave empty and save to clear the configuration.')}</p></div><div className="settings-form-actions webhook-form-actions"><Button type="button" variant="outline" disabled={webhookLoading||!webhookConfigured||webhookTesting} onClick={testWebhook}><Send size={14}/>{webhookTesting?t('Sending…'):t('Send test notification')}</Button><span className="settings-action-spacer"/><Button type="button" variant="outline" disabled={!webhookURL} onClick={()=>setWebhookURL('')}><Eraser size={14}/>{t('Clear')}</Button><Button type="submit" disabled={webhookSaving||webhookLoading}><Save size={14}/>{webhookSaving?t('Saving…'):t('Save')}</Button></div></form>
          </div>
        </CardContent>
      </Card>}
      {activeTab === 'appearance' && <Card>
        <CardHeader><CardTitle className="flex items-center gap-2"><Palette className="size-4" />{t('Display preferences')}</CardTitle><CardDescription>{t('Choose the visual theme and information density.')}</CardDescription></CardHeader>
        <CardContent className="grid gap-5 sm:grid-cols-2">
          <div><label className={fieldClass} htmlFor="settings-language">{t('Language')}</label><SelectField id="settings-language" className={selectClass} value={language} onValueChange={value => setLanguage(value as typeof language)} options={[{value:"zh-CN",label:t('简体中文')},{value:"en-US",label:t('English')}]} /><p className="mt-1 text-xs text-muted-foreground">{t('Choose the display language.')}</p></div>
          <div><label className={fieldClass} htmlFor="settings-theme">{t('Theme')}</label><SelectField id="settings-theme" className={selectClass} value={theme} onValueChange={value => setTheme(value as typeof theme)} options={[{value:"light",label:t('Light')},{value:"dark",label:t('Dark')},{value:"system",label:t('System')}]} /><p className="mt-1 text-xs text-muted-foreground">{t('System follows the operating system preference.')}</p></div>
          <div><label className={fieldClass} htmlFor="settings-layout">{t('Layout density')}</label><SelectField id="settings-layout" className={selectClass} value={layout} onValueChange={value => setLayout(value as typeof layout)} options={[{value:"comfortable",label:t('Comfortable')},{value:"compact",label:t('Compact')}]} /><p className="mt-1 text-xs text-muted-foreground">{t('Compact mode reduces spacing and navigation width to fit more operational data on screen.')}</p></div>
          <Switch checked={collapsed} onCheckedChange={setCollapsed} label={t('Collapse sidebar by default')} description={t('Use a narrower workspace navigation.')} />
        </CardContent>
      </Card>}
      {activeTab === 'workspace' && <Card>
        <CardHeader><CardTitle className="flex items-center gap-2"><PanelsTopLeft className="size-4" />{t('Workspace defaults')}</CardTitle></CardHeader>
        <CardContent><p className="text-sm text-muted-foreground">{t('Preferences are stored in this browser. Network proxy settings are stored in the local Inspect database and apply to all users of this server instance.')}</p></CardContent>
      </Card>}
    </section>
    <details className="settings-floating-menu">
      <summary aria-label={t('Settings sections')} title={t('Settings sections')}><Settings2 size={16}/><span>{t(tabs.find(tab=>tab.id===activeTab)?.label || 'Network')}</span></summary>
      <nav className="settings-tabs" role="tablist" aria-orientation="vertical" aria-label={t('Settings sections')}>
        <span className="settings-nav-caption">{t('PREFERENCES')}</span>
        {tabs.map(({id,label,icon:Icon}) => <button key={id} id={`settings-tab-${id}`} type="button" role="tab" aria-selected={activeTab===id} aria-controls={`settings-panel-${id}`} className="settings-tab" onClick={()=>{setActiveTab(id);const menu=document.querySelector('.settings-floating-menu');menu?.removeAttribute('open');}}><Icon size={16}/><span>{label}</span><span className="settings-tab-indicator"/></button>)}
      </nav>
    </details>
    </div>
  </div>;
}

import React, { type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { AlertTriangle, X, PlugZap } from 'lucide-react';
import { Dialog } from '@/components/ui/dialog';
import { Input, PasswordInput } from '@/components/ui/input';
import { Button } from '@/components/ui/button';
import { SelectField } from '@/components/ui/select';
import '@/shared/i18n/features';
import { diagnosticMessage } from '@/shared/i18n/diagnostics';

type Props = {
  wizardOpen: boolean;
  setWizardOpen: (open: boolean) => void;
  authType: string;
  setAuthType: (value: string) => void;
  testing: boolean;
  connectionError: string | null;
  onWizardSubmit: (event: FormEvent<HTMLFormElement>) => void;
  inspectionFindings: any | null;
  setInspectionFindings: (result: any | null) => void;
};

export default function ClusterDialogs({ wizardOpen, setWizardOpen, authType, setAuthType, testing, connectionError, onWizardSubmit, inspectionFindings, setInspectionFindings }: Props) {
  const { t } = useTranslation('common');
  return <>
    <Dialog.Root open={inspectionFindings !== null} onOpenChange={(open, eventDetails) => { if (!open && eventDetails.reason !== 'outside-press') setInspectionFindings(null); }}>
      <Dialog.Portal><Dialog.Backdrop className="dialog-overlay ui-dialog-backdrop"/><Dialog.Popup className="cluster-dialog inspection-dialog ui-dialog-popup">
        <Dialog.Title className="cluster-dialog-title">{t('Inspection completed')}</Dialog.Title>
        <Dialog.Description className="wizard-intro">{t('Findings from the latest cluster inspection.')}</Dialog.Description>
        {inspectionFindings?.checks?.length > 0 && <section className="mb-3 rounded-lg border p-3"><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><strong>{t('Inspection coverage')}</strong><span className="text-xs text-muted-foreground">{t('Executed checks')}: {inspectionFindings.checks.length} · {t('Duration')}: {inspectionFindings.duration_ms ?? 0} ms</span></div><div className="inspection-coverage-list">{inspectionFindings.checks.map((check: any) => <article key={check.code} className={`rounded-md border p-2 text-sm ${check.status === 'passed' ? 'border-emerald-500/25 bg-emerald-500/5' : check.status === 'critical' ? 'border-red-500/30 bg-red-500/5' : check.status === 'warning' ? 'border-amber-500/30 bg-amber-500/5' : check.status === 'info' ? 'border-blue-500/25 bg-blue-500/5' : 'bg-muted/40'}`}><div className="flex items-center justify-between gap-2"><strong>{t(check.title)}</strong><span className="text-xs font-semibold">{t(check.status)}</span></div><p className="mt-1 text-xs text-muted-foreground">{t(check.description)}</p><div className="mt-1 flex flex-wrap gap-x-3 text-xs text-muted-foreground"><span>{t('Checked')}: {check.checked}</span><span>{t('Findings')}: {check.findings}</span><code>{check.source}</code></div></article>)}</div></section>}
        <div className="inspection-findings">{(inspectionFindings?.findings || []).length ? inspectionFindings.findings.map((finding: any, index: number) => <div key={`${finding.title}-${index}`} className={`inspection-finding severity-${finding.severity || 'info'}`}><strong>{diagnosticMessage(finding.message_code || finding.code, 'title', finding.message_params, finding.title, 'inspection')}</strong><p>{diagnosticMessage(finding.message_code || finding.code, 'summary', finding.message_params, finding.detail, 'inspection')}</p></div>) : <p>{t('No findings were reported.')}</p>}</div>
        <div className="cluster-dialog-actions"><Button onClick={() => setInspectionFindings(null)}><X size={14}/>{t('Close')}</Button></div>
        <Dialog.Close className="dialog-close" aria-label={t('Close')}>×</Dialog.Close>
      </Dialog.Popup></Dialog.Portal>
    </Dialog.Root>
    <Dialog.Root open={wizardOpen} onOpenChange={(open, eventDetails) => { if (!testing && (open || eventDetails.reason !== 'outside-press')) setWizardOpen(open); }}>
      <Dialog.Portal><Dialog.Backdrop className="dialog-overlay ui-dialog-backdrop"/><Dialog.Popup className="cluster-dialog ui-dialog-popup">
        <Dialog.Title className="cluster-dialog-title">{t('Connect a cluster')}</Dialog.Title>
        <Dialog.Description className="wizard-intro">{t('Connect to an Elasticsearch, OpenSearch, or Easysearch cluster. Credentials are stored locally in your SQLite database.')}</Dialog.Description>
        <form onSubmit={onWizardSubmit} className="cluster-connect-form">
          <label>{t('Connection name')}<Input name="name" placeholder={t('Production cluster')} required /></label>
          <label>{t('Search engine')}<SelectField name="engine" defaultValue="auto" options={[{value:"auto",label:t('Auto detect')},{value:"elasticsearch",label:t('Elasticsearch')},{value:"opensearch",label:t('OpenSearch')},{value:"easysearch",label:t('Easysearch')}]} /></label>
          <label>{t('Endpoint URL')}<Input name="endpoint" type="url" placeholder="https://search.example.com:9200" required /></label>
          <label>{t('Authentication')}<SelectField name="auth_type" value={authType} onValueChange={setAuthType} options={[{value:"none",label:t('No Authorization')},{value:"basic",label:t('Basic Auth')},{value:"api_key",label:t('API Key')}]} /></label>
          {authType === 'basic' && <><label>{t('Username')}<Input name="username" autoComplete="off" required /></label><label>{t('Password')}<PasswordInput name="password" autoComplete="new-password" showLabel={t('Show password')} hideLabel={t('Hide password')} required /></label></>}
          {authType === 'api_key' && <label>{t('API Key')}<PasswordInput name="api_key" autoComplete="new-password" showLabel={t('Show password')} hideLabel={t('Hide password')} required /></label>}
          <label className="tls-option"><input name="insecure_skip_verify" type="checkbox"/> {t("Skip TLS certificate verification")}</label>
          {connectionError && <div className="connection-error" role="alert"><AlertTriangle size={18}/><div><strong>{t('Connection failed')}</strong><p>{connectionError}</p><span>{t('No cluster was saved. Correct the settings and retry.')}</span></div></div>}
          <div className="cluster-dialog-actions"><Dialog.Close render={<Button type="button" variant="outline" disabled={testing}><X size={14}/>{t('Cancel')}</Button>} /><Button type="submit" disabled={testing}><PlugZap size={14}/>{testing ? t("Connecting…") : t("Test & connect")}</Button></div>
        </form>
        <Dialog.Close className="dialog-close" aria-label={t('Close')}>×</Dialog.Close>
      </Dialog.Popup></Dialog.Portal>
    </Dialog.Root>
  </>;
}

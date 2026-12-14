import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { TextField } from '@omni/ui/components/text-field';
import { getRouteApi } from '@tanstack/react-router';
import { PlusIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import type { Domain, Provider, Settings } from '../../domain/sso';
import { MethodsForm } from '../components/methods-form';
import { ProviderForm } from '../components/provider-form';
import {
  useAddDomain,
  useCheckProvider,
  useCreateProvider,
  useDeleteDomain,
  useDeleteProvider,
  useSetProviderStatus,
  useStartProviderTest,
  useUpdateProvider,
  useUpdateSettings,
  useVerifyDomain,
} from '../hooks/mutations';
import { useAuthDomains, useAuthProviders, useAuthSettings } from '../hooks/queries';
import { errorMessage, fieldErrors, returnErrorMessage } from '../view-models/messages';

loadLazyTexts();

const route = getRouteApi('/authenticated/shell/tenant/settings/security/sign-in');

/** Settings → Security → Sign-in (spec 0022 §8): providers, domains and methods of the company. */
export function SignInSettingsPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  useDocumentTitle('ssoSettings.settings.title');
  const search = route.useSearch();
  const isAdmin = useActiveTenant().data?.role === 'admin';
  const settings = useAuthSettings(isAdmin);
  const providers = useAuthProviders(isAdmin);
  const domains = useAuthDomains(isAdmin);

  if (!isAdmin) {
    return (
      <PageContainer>
        <PageHeader title={t('ssoSettings.settings.title')} description={t('ssoSettings.settings.adminOnly')} />
      </PageContainer>
    );
  }
  const loading = settings.isPending || providers.isPending || domains.isPending;
  const failed = settings.isError || providers.isError || domains.isError;

  return (
    <PageContainer>
      <PageHeader title={t('ssoSettings.settings.title')} description={t('ssoSettings.settings.description')} />
      {search.tested ? <FormStatus>{t('ssoSettings.settings.testOk')}</FormStatus> : null}
      {search.sso_error ? (
        <FormError
          message={`${t('ssoSettings.settings.testFailed')} ${translate(returnErrorMessage(search.sso_error))}`}
        />
      ) : null}
      {loading ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-24 w-full" />
          ))}
        </div>
      ) : failed ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('ssoSettings.settings.loadError')}
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => {
              void settings.refetch();
              void providers.refetch();
              void domains.refetch();
            }}
          >
            {t('common.retry')}
          </Button>
        </div>
      ) : (
        <div className="flex flex-col gap-6">
          <ProvidersSection providers={providers.data.providers} redirectUrl={providers.data.redirectUrl} />
          <DomainsSection domains={domains.data} />
          <MethodsSection settings={settings.data} />
        </div>
      )}
    </PageContainer>
  );
}

function ProvidersSection({ providers, redirectUrl }: { providers: Provider[]; redirectUrl: string }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [copied, setCopied] = useState(false);
  const [editing, setEditing] = useState<Provider | 'new' | null>(null);
  const create = useCreateProvider();
  const update = useUpdateProvider();
  const status = useSetProviderStatus();
  const remove = useDeleteProvider();
  const check = useCheckProvider();
  const test = useStartProviderTest();
  const save = editing === 'new' ? create : update;
  const actionError = status.error ?? remove.error ?? check.error ?? test.error;

  return (
    <SectionCard title={t('ssoSettings.providers.title')}>
      <div className="flex flex-col gap-1">
        <label htmlFor="sso-redirect-url" className="text-sm font-medium">
          {t('ssoSettings.providers.redirectUrl')}
        </label>
        <div className="flex gap-2">
          <Input id="sso-redirect-url" readOnly value={redirectUrl} aria-describedby="sso-redirect-hint" />
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              void navigator.clipboard?.writeText(redirectUrl).then(() => setCopied(true));
            }}
          >
            {copied ? t('ssoSettings.providers.copied') : t('ssoSettings.providers.copy')}
          </Button>
        </div>
        <p id="sso-redirect-hint" className="text-sm text-muted-foreground">
          {t('ssoSettings.providers.redirectHint')}
        </p>
      </div>
      {providers.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('ssoSettings.providers.empty')}</p>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('ssoSettings.providers.title')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('ssoSettings.providers.name')}</TableHead>
              <TableHead scope="col">{t('ssoSettings.providers.kind')}</TableHead>
              <TableHead scope="col">{t('ssoSettings.providers.status')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('ssoSettings.providers.linked')}
              </TableHead>
              <TableHead scope="col">{t('ssoSettings.providers.actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {providers.map((p) => (
              <TableRow key={p.id}>
                <TableCell className="font-medium">{p.displayName}</TableCell>
                <TableCell>{t(`sso.kinds.${p.kind}`)}</TableCell>
                <TableCell>
                  <div className="flex flex-wrap gap-1">
                    <Badge variant={p.status === 'active' ? 'default' : 'secondary'}>
                      {t(`ssoSettings.statuses.${p.status}`)}
                    </Badge>
                    <Badge variant="outline">
                      {p.testedAt ? t('ssoSettings.providers.tested') : t('ssoSettings.providers.notTested')}
                    </Badge>
                  </div>
                </TableCell>
                <TableCell className="text-right tabular-nums">{p.linkedCount}</TableCell>
                <TableCell>
                  <div className="flex flex-wrap gap-1">
                    <Button type="button" size="sm" variant="outline" onClick={() => setEditing(p)}>
                      {t('ssoSettings.providers.edit')}
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={check.isPending}
                      onClick={() => check.mutate(p.id)}
                    >
                      {check.isPending && check.variables === p.id
                        ? t('ssoSettings.providers.checking')
                        : t('ssoSettings.providers.check')}
                    </Button>
                    {p.status !== 'disabled' ? (
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        disabled={test.isPending}
                        onClick={() => test.mutate(p.id)}
                      >
                        {t('ssoSettings.providers.test')}
                      </Button>
                    ) : null}
                    {p.status === 'active' ? (
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        disabled={status.isPending}
                        onClick={() => status.mutate({ id: p.id, status: 'disabled', version: p.version })}
                      >
                        {t('ssoSettings.providers.disable')}
                      </Button>
                    ) : (
                      <Button
                        type="button"
                        size="sm"
                        disabled={status.isPending || !p.testedAt}
                        title={p.testedAt ? undefined : t('ssoSettings.providers.activateNeedsTest')}
                        onClick={() => status.mutate({ id: p.id, status: 'active', version: p.version })}
                      >
                        {t('ssoSettings.providers.activate')}
                      </Button>
                    )}
                    <ConfirmDialog
                      trigger={
                        <Button type="button" size="sm" variant="destructive" disabled={remove.isPending}>
                          {t('ssoSettings.providers.delete')}
                        </Button>
                      }
                      title={t('ssoSettings.providers.deleteTitle', { name: p.displayName })}
                      description={t('ssoSettings.providers.deleteDescription')}
                      confirmLabel={t('ssoSettings.providers.delete')}
                      cancelLabel={t('ssoSettings.providers.cancel')}
                      onConfirm={() => remove.mutate({ id: p.id, version: p.version })}
                    />
                  </div>
                  {check.isSuccess && check.variables === p.id ? (
                    <p role="status" className="mt-1 text-sm text-muted-foreground">
                      {t('ssoSettings.providers.checkOk', {
                        keys: check.data.keyCount,
                        pkce: check.data.supportsPkce
                          ? t('ssoSettings.providers.pkceYes')
                          : t('ssoSettings.providers.pkceNo'),
                      })}
                    </p>
                  ) : null}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <FormError message={actionError ? translate(errorMessage(actionError)) : undefined} />
      <div>
        <Button type="button" onClick={() => setEditing('new')}>
          <PlusIcon aria-hidden="true" />
          {t('ssoSettings.providers.add')}
        </Button>
      </div>
      <Dialog
        open={editing !== null}
        onOpenChange={(o) => {
          if (!o) {
            create.reset();
            update.reset();
            setEditing(null);
          }
        }}
      >
        <DialogContent closeLabel={t('ssoSettings.providers.close')}>
          <DialogTitle>
            {editing === 'new' ? t('ssoSettings.providerForm.createTitle') : t('ssoSettings.providerForm.editTitle')}
          </DialogTitle>
          <DialogDescription>{t('ssoSettings.providerForm.description')}</DialogDescription>
          {editing === null ? null : (
            <ProviderForm
              key={editing === 'new' ? 'new' : editing.id}
              initial={editing === 'new' ? undefined : editing}
              busy={save.isPending}
              error={save.error ? errorMessage(save.error) : undefined}
              fieldErrors={fieldErrors(save.error)}
              onSubmit={(fields) => {
                const done = { onSuccess: () => setEditing(null) };
                if (editing === 'new') create.mutate(fields, done);
                else update.mutate({ id: editing.id, fields, version: editing.version }, done);
              }}
            />
          )}
        </DialogContent>
      </Dialog>
    </SectionCard>
  );
}

function DomainsSection({ domains }: { domains: Domain[] }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const add = useAddDomain();
  const verify = useVerifyDomain();
  const remove = useDeleteDomain();
  const [domain, setDomain] = useState('');
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (domain.trim() === '') return;
    add.mutate(domain.trim().toLowerCase(), { onSuccess: () => setDomain('') });
  };
  const actionError = verify.error ?? remove.error;

  return (
    <SectionCard title={t('ssoSettings.domains.title')}>
      <p className="text-sm text-muted-foreground">{t('ssoSettings.domains.description')}</p>
      {domains.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('ssoSettings.domains.empty')}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {domains.map((d) => (
            <li key={d.id} className="flex flex-col gap-1 rounded-lg border p-3">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium">{d.domain}</span>
                <Badge variant={d.verified ? 'default' : 'secondary'}>
                  {d.verified ? t('ssoSettings.domains.verified') : t('ssoSettings.domains.pending')}
                </Badge>
                <div className="ml-auto flex gap-1">
                  {d.verified ? null : (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={verify.isPending}
                      onClick={() => verify.mutate(d.id)}
                    >
                      {verify.isPending && verify.variables === d.id
                        ? t('ssoSettings.domains.verifying')
                        : t('ssoSettings.domains.verify')}
                    </Button>
                  )}
                  <ConfirmDialog
                    trigger={
                      <Button type="button" size="sm" variant="ghost" disabled={remove.isPending}>
                        {t('ssoSettings.domains.delete')}
                      </Button>
                    }
                    title={t('ssoSettings.domains.deleteTitle', { domain: d.domain })}
                    description={t('ssoSettings.domains.deleteDescription')}
                    confirmLabel={t('ssoSettings.domains.delete')}
                    cancelLabel={t('ssoSettings.providers.cancel')}
                    onConfirm={() => remove.mutate(d.id)}
                  />
                </div>
              </div>
              {d.verified ? null : (
                <div className="text-sm text-muted-foreground">
                  {t('ssoSettings.domains.txtHelp', { name: d.txtName })}
                  <code className="mt-1 block break-all rounded bg-muted px-2 py-1 text-foreground">{d.txtValue}</code>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      <FormError message={actionError ? translate(errorMessage(actionError)) : undefined} />
      <form onSubmit={submit} className="flex items-end gap-2" noValidate>
        <div className="flex-1">
          <TextField
            id="sso-domain"
            label={t('ssoSettings.domains.domain')}
            value={domain}
            maxLength={253}
            onChange={(e) => setDomain(e.target.value)}
            error={add.error ? translate(errorMessage(add.error)) : undefined}
          />
        </div>
        <Button type="submit" disabled={add.isPending}>
          {add.isPending ? t('ssoSettings.domains.adding') : t('ssoSettings.domains.add')}
        </Button>
      </form>
    </SectionCard>
  );
}

function MethodsSection({ settings }: { settings: Settings }) {
  const { t } = useTranslation();
  const update = useUpdateSettings();
  return (
    <SectionCard title={t('ssoSettings.methods.title')}>
      <MethodsForm
        // A new version (saved here or elsewhere) starts the form again from what is stored.
        key={settings.version}
        settings={settings}
        busy={update.isPending}
        saved={update.isSuccess}
        error={update.error ? errorMessage(update.error) : undefined}
        onSubmit={(fields) => update.mutate({ fields, version: settings.version })}
      />
    </SectionCard>
  );
}

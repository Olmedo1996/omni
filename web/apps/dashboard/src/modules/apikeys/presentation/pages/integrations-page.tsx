import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { TextField } from '@omni/ui/components/text-field';
import { CopyIcon, PlusIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { type ApiKey, EXPIRY_CHOICES, type Expiry, nameProblem } from '../../domain/apikeys';
import { LimitReachedError, NameTakenError } from '../../domain/errors';
import { useApiKeys, useCreateApiKey, useRevokeApiKey } from '../hooks/queries';

loadLazyTexts();

/** The form of a new key; the page shows the secret once it is created. */
function CreateKeyForm({ onCreated, onCancel }: { onCreated: (secret: string) => void; onCancel: () => void }) {
  const { t } = useTranslation();
  const create = useCreateApiKey();
  const [name, setName] = useState('');
  const [readOnly, setReadOnly] = useState(false);
  const [expiry, setExpiry] = useState<Expiry>(90);
  const [problem, setProblem] = useState('');

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const p = nameProblem(name);
    if (p) {
      setProblem(t(p === 'required' ? 'apikeys.keys.errors.nameRequired' : 'apikeys.keys.errors.nameTooLong'));
      return;
    }
    setProblem('');
    create.mutate({ name, readOnly, expiresInDays: expiry }, { onSuccess: (r) => onCreated(r.secret) });
  };

  const serverError =
    create.error instanceof NameTakenError
      ? t('apikeys.keys.errors.nameTaken')
      : create.error instanceof LimitReachedError
        ? t('apikeys.keys.errors.limit')
        : create.error
          ? t('common.errors.generic')
          : undefined;

  return (
    <form className="flex flex-col gap-4" onSubmit={submit} noValidate>
      <TextField
        id="apikey-name"
        label={t('apikeys.keys.create.name')}
        hint={t('apikeys.keys.create.nameHint')}
        value={name}
        maxLength={100}
        onChange={(e) => setName(e.target.value)}
        error={problem || (create.error instanceof NameTakenError ? t('apikeys.keys.errors.nameTaken') : undefined)}
      />
      <CheckboxField
        id="apikey-read-only"
        label={`${t('apikeys.keys.create.readOnly')} · ${t('apikeys.keys.create.readOnlyHint')}`}
        checked={readOnly}
        onCheckedChange={setReadOnly}
      />
      <SelectField
        id="apikey-expiry"
        label={t('apikeys.keys.create.expires')}
        options={EXPIRY_CHOICES.map((d) => ({ value: String(d), label: t(`apikeys.keys.create.expiry.d${d}`) }))}
        value={String(expiry)}
        onValueChange={(v) => setExpiry(Number(v) as Expiry)}
      />
      {serverError && !(create.error instanceof NameTakenError) ? <FormError message={serverError} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('apikeys.keys.create.cancel')}
        </Button>
        <Button type="submit" disabled={create.isPending}>
          {t('apikeys.keys.create.submit')}
        </Button>
      </div>
    </form>
  );
}

/** The secret of a key just created: shown once, with a button to copy it. */
function SecretView({ secret, onDone }: { secret: string; onDone: () => void }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <div className="flex flex-col gap-4">
      <label className="flex flex-col gap-1 text-sm" htmlFor="apikey-secret">
        {t('apikeys.keys.secret.label')}
        <div className="flex gap-2">
          <Input
            id="apikey-secret"
            readOnly
            value={secret}
            className="font-mono text-xs"
            onFocus={(e) => e.target.select()}
          />
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              void navigator.clipboard?.writeText(secret).then(() => setCopied(true));
            }}
          >
            <CopyIcon aria-hidden />
            {t('apikeys.keys.secret.copy')}
          </Button>
        </div>
      </label>
      <p className="text-muted-foreground text-xs">{t('apikeys.keys.secret.usage')}</p>
      {copied ? <FormStatus>{t('apikeys.keys.secret.copied')}</FormStatus> : null}
      <div className="flex justify-end">
        <Button type="button" onClick={onDone}>
          {t('apikeys.keys.secret.done')}
        </Button>
      </div>
    </div>
  );
}

/** /settings/integrations (spec 0043 §9): the company's API keys, for admins. */
export function IntegrationsPage() {
  const { t, i18n } = useTranslation();
  useDocumentTitle('apikeys.title');
  const keys = useApiKeys();
  const revoke = useRevokeApiKey();
  const [open, setOpen] = useState(false);
  const [secret, setSecret] = useState<string | null>(null);
  const [notice, setNotice] = useState('');
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' });
  const ago = (d: Date | null) => (d ? when.format(d) : t('apikeys.keys.notUsed'));

  const close = () => {
    setOpen(false);
    setSecret(null);
  };

  const rows: ApiKey[] = keys.data ?? [];

  return (
    <PageContainer>
      <PageHeader title={t('apikeys.title')} description={t('apikeys.description')} />
      <div role="tablist" aria-label={t('apikeys.title')} className="flex gap-1 border-b">
        <button
          type="button"
          role="tab"
          aria-selected="true"
          className="-mb-px border-primary border-b-2 px-3 py-2 font-medium text-sm"
        >
          {t('apikeys.tabs.keys')}
        </button>
      </div>
      <section aria-label={t('apikeys.tabs.keys')} className="flex flex-col gap-3">
        <div className="flex justify-end">
          <Button onClick={() => setOpen(true)}>
            <PlusIcon aria-hidden />
            {t('apikeys.keys.new')}
          </Button>
        </div>
        {notice ? <FormStatus>{notice}</FormStatus> : null}
        {keys.isPending ? (
          <Skeleton className="h-32 w-full" />
        ) : keys.isError ? (
          <p role="alert" className="text-sm">
            {t('apikeys.keys.loadError')}
          </p>
        ) : rows.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t('apikeys.keys.empty')}</EmptyTitle>
              <EmptyDescription>{t('apikeys.keys.emptyHint')}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <Table>
            <TableCaption className="sr-only">{t('apikeys.tabs.keys')}</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead>{t('apikeys.keys.name')}</TableHead>
                <TableHead>{t('apikeys.keys.permission')}</TableHead>
                <TableHead>{t('apikeys.keys.expires')}</TableHead>
                <TableHead>{t('apikeys.keys.lastUsed')}</TableHead>
                <TableHead>{t('apikeys.keys.createdBy')}</TableHead>
                <TableHead>{t('apikeys.keys.state')}</TableHead>
                <TableHead className="sr-only">{t('apikeys.keys.revoke')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((k) => (
                <TableRow key={k.id}>
                  <TableCell>
                    <span className="font-medium">{k.name}</span>
                    <span className="block font-mono text-muted-foreground text-xs">{`omni_…${k.hint}`}</span>
                  </TableCell>
                  <TableCell>{k.readOnly ? t('apikeys.keys.readOnly') : t('apikeys.keys.readWrite')}</TableCell>
                  <TableCell>{k.expiresAt ? when.format(k.expiresAt) : t('apikeys.keys.never')}</TableCell>
                  <TableCell>{ago(k.lastUsedAt)}</TableCell>
                  <TableCell>{k.createdByName}</TableCell>
                  <TableCell>
                    <Badge variant={k.state === 'active' ? 'default' : 'secondary'}>
                      {t(`apikeys.keys.states.${k.state}`)}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-right">
                    {k.state === 'revoked' ? null : (
                      <ConfirmDialog
                        trigger={
                          <Button
                            variant="ghost"
                            size="sm"
                            aria-label={t('apikeys.keys.revokeLabel', { name: k.name })}
                          >
                            {t('apikeys.keys.revoke')}
                          </Button>
                        }
                        title={t('apikeys.keys.revokeTitle', { name: k.name })}
                        description={t('apikeys.keys.revokeBody')}
                        cancelLabel={t('apikeys.keys.create.cancel')}
                        confirmLabel={t('apikeys.keys.revoke')}
                        onConfirm={() => {
                          setNotice('');
                          revoke.mutate(k.id, { onSuccess: () => setNotice(t('apikeys.keys.revoked')) });
                        }}
                      />
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </section>
      <Dialog open={open} onOpenChange={(o) => (o ? setOpen(true) : close())}>
        <DialogContent closeLabel={t('apikeys.keys.create.cancel')}>
          <DialogTitle>{secret ? t('apikeys.keys.secret.title') : t('apikeys.keys.create.title')}</DialogTitle>
          <DialogDescription>
            {secret ? t('apikeys.keys.secret.body') : t('apikeys.keys.create.description')}
          </DialogDescription>
          {secret ? (
            <SecretView secret={secret} onDone={close} />
          ) : (
            <CreateKeyForm onCreated={setSecret} onCancel={close} />
          )}
        </DialogContent>
      </Dialog>
    </PageContainer>
  );
}

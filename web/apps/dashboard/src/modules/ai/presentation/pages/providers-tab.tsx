import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormStatus } from '@omni/ui/components/form-alert';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { PencilIcon, PlayIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import type { Provider, ProviderFields } from '../../domain/ai';
import { ProviderForm } from '../components/provider-form';
import { useDeleteProvider, useSaveProvider, useTestProvider } from '../hooks/mutations';
import { useAiProviders } from '../hooks/queries';
import { ago } from '../view-models/format';
import { errorText, reasonText, serverFieldErrors } from '../view-models/messages';
import { Loading } from './loading';

/** The providers of the company (spec 0040 §9). */
export function ProvidersTab() {
  const { t, i18n } = useTranslation();
  const providers = useAiProviders();
  const save = useSaveProvider();
  const remove = useDeleteProvider();
  const test = useTestProvider();
  const [editing, setEditing] = useState<Provider | 'new' | null>(null);
  const [notice, setNotice] = useState('');
  const now = new Date();

  const submit = (fields: ProviderFields) => {
    const current = editing === 'new' ? null : editing;
    save.mutate(
      { id: current?.id ?? null, version: current?.version ?? 0, fields },
      {
        onSuccess: () => {
          setNotice(current ? t('ai.saved') : t('ai.providers.created'));
          setEditing(null);
        },
      },
    );
  };

  const status = (p: Provider) => {
    if (p.lastError && p.lastErrorAt) {
      return (
        <span className="text-destructive">
          {t('ai.providers.failed', { reason: reasonText(t, p.lastError) })} · {ago(p.lastErrorAt, now, i18n.language)}
        </span>
      );
    }
    if (p.lastOkAt) {
      return (
        <span>
          <Badge variant="outline" className="mr-1">
            {t('ai.providers.works')}
          </Badge>
          <span className="text-muted-foreground">{ago(p.lastOkAt, now, i18n.language)}</span>
        </span>
      );
    }
    return <span className="text-muted-foreground">{t('ai.providers.neverTested')}</span>;
  };

  const rows = providers.data ?? [];
  return (
    <div className="flex flex-col gap-4">
      <div className="flex justify-end">
        <Button
          type="button"
          onClick={() => {
            save.reset();
            setEditing('new');
          }}
        >
          <PlusIcon aria-hidden="true" />
          {t('ai.providers.add')}
        </Button>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {remove.error ? <p role="alert">{errorText(t, remove.error)}</p> : null}
      {test.error ? <p role="alert">{errorText(t, test.error)}</p> : null}
      {providers.isPending ? (
        <Loading />
      ) : providers.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('ai.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void providers.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : rows.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('ai.providers.empty')}</EmptyTitle>
            <EmptyDescription>{t('ai.providers.emptyHint')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('ai.tabs.providers')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('ai.providers.name')}</TableHead>
              <TableHead scope="col">{t('ai.providers.key')}</TableHead>
              <TableHead scope="col">{t('ai.providers.status')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('ai.providers.actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((p) => (
              <TableRow key={p.id}>
                <TableCell>
                  <span className="font-medium">{p.name}</span>
                  <span className="block text-xs text-muted-foreground">{t(`ai.kinds.${p.kind}`)}</span>
                </TableCell>
                <TableCell className="font-mono text-xs">
                  {p.hasKey ? `…${p.keyLast4}` : t('ai.providers.noKey')}
                </TableCell>
                <TableCell className="text-sm">{status(p)}</TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={test.isPending}
                      onClick={() =>
                        test.mutate(p.id, {
                          onSuccess: (r) =>
                            setNotice(
                              r.ok
                                ? t('ai.providers.testOk', { count: r.models.length })
                                : t('ai.providers.testFailed', { reason: reasonText(t, r.reason) }),
                            ),
                        })
                      }
                    >
                      <PlayIcon aria-hidden="true" />
                      {test.isPending && test.variables === p.id ? t('ai.testing') : t('ai.test')}
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={`${t('ai.edit')} ${p.name}`}
                      onClick={() => {
                        save.reset();
                        setEditing(p);
                      }}
                    >
                      <PencilIcon aria-hidden="true" />
                    </Button>
                    <ConfirmDialog
                      trigger={
                        <Button type="button" size="icon" variant="ghost" aria-label={`${t('ai.delete')} ${p.name}`}>
                          <Trash2Icon aria-hidden="true" />
                        </Button>
                      }
                      title={t('ai.delete')}
                      description={t('ai.providers.deleteConfirm', { name: p.name })}
                      confirmLabel={t('ai.delete')}
                      cancelLabel={t('ai.cancel')}
                      onConfirm={() => remove.mutate(p.id, { onSuccess: () => setNotice(t('ai.providers.deleted')) })}
                    />
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <Dialog open={editing !== null} onOpenChange={(o) => (o ? undefined : setEditing(null))}>
        <DialogContent closeLabel={t('ai.cancel')}>
          <DialogTitle>{editing === 'new' ? t('ai.providers.add') : t('ai.providers.editTitle')}</DialogTitle>
          <DialogDescription className="sr-only">{t('ai.description')}</DialogDescription>
          {editing !== null ? (
            <ProviderForm
              key={editing === 'new' ? 'new' : editing.id}
              initial={editing === 'new' ? undefined : editing}
              busy={save.isPending}
              error={save.error ? errorText(t, save.error) : undefined}
              serverErrors={Object.fromEntries(
                Object.entries(serverFieldErrors(save.error)).map(([k, v]) => [k, t(v)]),
              )}
              onSubmit={submit}
              onCancel={() => setEditing(null)}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </div>
  );
}

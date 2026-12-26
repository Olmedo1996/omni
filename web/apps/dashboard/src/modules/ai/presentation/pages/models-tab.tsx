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

import type { Model, ModelFields } from '../../domain/ai';
import { ModelForm } from '../components/model-form';
import { useDeleteModel, useSaveModel, useTestModel } from '../hooks/mutations';
import { useAiModels, useAiProviders } from '../hooks/queries';
import { price } from '../view-models/format';
import { errorText, reasonText, serverFieldErrors } from '../view-models/messages';
import { Loading } from './loading';

/** The models of the company, with their prices and where they are used (spec 0040 §9). */
export function ModelsTab() {
  const { t, i18n } = useTranslation();
  const models = useAiModels();
  const providers = useAiProviders();
  const save = useSaveModel();
  const remove = useDeleteModel();
  const test = useTestModel();
  const [editing, setEditing] = useState<Model | 'new' | null>(null);
  const [notice, setNotice] = useState('');
  const providerList = providers.data ?? [];
  const providerName = (id: string) => providerList.find((p) => p.id === id)?.name ?? '';
  const rows = models.data ?? [];

  const submit = (fields: ModelFields) => {
    const current = editing === 'new' ? null : editing;
    save.mutate(
      { id: current?.id ?? null, version: current?.version ?? 0, fields },
      {
        onSuccess: () => {
          setNotice(current ? t('ai.saved') : t('ai.models.created'));
          setEditing(null);
        },
      },
    );
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center justify-end gap-3">
        {providerList.length === 0 && providers.isSuccess ? (
          <span className="text-sm text-muted-foreground">{t('ai.models.needProvider')}</span>
        ) : null}
        <Button
          type="button"
          disabled={providerList.length === 0}
          onClick={() => {
            save.reset();
            setEditing('new');
          }}
        >
          <PlusIcon aria-hidden="true" />
          {t('ai.models.add')}
        </Button>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {remove.error ? <p role="alert">{errorText(t, remove.error)}</p> : null}
      {test.error ? <p role="alert">{errorText(t, test.error)}</p> : null}
      {models.isPending ? (
        <Loading />
      ) : models.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('ai.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void models.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : rows.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('ai.models.empty')}</EmptyTitle>
            <EmptyDescription>{t('ai.models.emptyHint')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('ai.tabs.models')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('ai.models.model')}</TableHead>
              <TableHead scope="col">{t('ai.models.prices')}</TableHead>
              <TableHead scope="col">{t('ai.models.usedBy')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('ai.providers.actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((m) => (
              <TableRow key={m.id}>
                <TableCell>
                  <span className="font-mono text-sm">{m.model}</span>
                  <span className="block text-xs text-muted-foreground">
                    {providerName(m.providerId)} · {t(`ai.models.purposes.${m.purpose}`)}
                    {m.vision ? ` · ${t('ai.models.visionBadge')}` : null}
                  </span>
                </TableCell>
                <TableCell className="text-sm tabular-nums">
                  {(m.purpose === 'audio' ? m.minutePrice === 0 : m.inputPrice === 0 && m.outputPrice === 0) ? (
                    <span className="text-amber-700 dark:text-amber-300">{t('ai.models.free')}</span>
                  ) : m.purpose === 'audio' ? (
                    t('ai.models.minuteValue', { price: price(m.minutePrice, i18n.language) })
                  ) : (
                    t('ai.models.priceValue', {
                      input: price(m.inputPrice, i18n.language),
                      output: price(m.outputPrice, i18n.language),
                    })
                  )}
                </TableCell>
                <TableCell>
                  {m.features.length === 0 ? (
                    <span className="text-sm text-muted-foreground">{t('ai.models.unused')}</span>
                  ) : (
                    <div className="flex flex-wrap gap-1">
                      {m.features.map((f) => (
                        <Badge key={f} variant="outline">
                          {t(`ai.features.names.${f}`)}
                        </Badge>
                      ))}
                    </div>
                  )}
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={test.isPending}
                      onClick={() =>
                        test.mutate(m.id, {
                          onSuccess: (r) =>
                            setNotice(
                              r.ok
                                ? t('ai.models.testOk')
                                : t('ai.models.testFailed', { reason: reasonText(t, r.reason) }),
                            ),
                        })
                      }
                    >
                      <PlayIcon aria-hidden="true" />
                      {test.isPending && test.variables === m.id ? t('ai.testing') : t('ai.test')}
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={`${t('ai.edit')} ${m.model}`}
                      onClick={() => {
                        save.reset();
                        setEditing(m);
                      }}
                    >
                      <PencilIcon aria-hidden="true" />
                    </Button>
                    <ConfirmDialog
                      trigger={
                        <Button type="button" size="icon" variant="ghost" aria-label={`${t('ai.delete')} ${m.model}`}>
                          <Trash2Icon aria-hidden="true" />
                        </Button>
                      }
                      title={t('ai.delete')}
                      description={t('ai.models.deleteConfirm', { name: m.model })}
                      confirmLabel={t('ai.delete')}
                      cancelLabel={t('ai.cancel')}
                      onConfirm={() => remove.mutate(m.id, { onSuccess: () => setNotice(t('ai.models.deleted')) })}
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
          <DialogTitle>{editing === 'new' ? t('ai.models.add') : t('ai.models.editTitle')}</DialogTitle>
          <DialogDescription className="sr-only">{t('ai.models.pricesHint')}</DialogDescription>
          {editing !== null ? (
            <ModelForm
              key={editing === 'new' ? 'new' : editing.id}
              initial={editing === 'new' ? undefined : editing}
              providers={providerList}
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

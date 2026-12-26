import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@omni/ui/components/alert-dialog';
import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@omni/ui/components/sheet';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useInboxes } from '@/modules/inboxes';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { type AttributeDefinition, type AttributeModel, MODELS, sorted } from '../../domain/attribute';
import { AttributeForm } from '../components/attribute-form';
import { useDeleteDefinition, useSaveDefinition } from '../hooks/mutations';
import { useDefinitions, useUsage } from '../hooks/queries';
import { definitionFieldErrors, errorMessage } from '../view-models/messages';

loadLazyTexts();

/** /settings/attributes (spec 0038 §9): the company's custom attributes, for admins. */
export function AttributesPage() {
  const { t } = useTranslation();
  const inboxes = (useInboxes(false).data ?? []).map((i) => ({ id: i.id, name: i.name }));
  const translate = useTranslateMessage();
  useDocumentTitle('attributes.title');
  const [model, setModel] = useState<AttributeModel>('contact');
  const [editing, setEditing] = useState<AttributeDefinition | 'new' | null>(null);
  const [removing, setRemoving] = useState<AttributeDefinition | null>(null);
  const [notice, setNotice] = useState('');
  const defs = useDefinitions(model);
  const save = useSaveDefinition();
  const remove = useDeleteDefinition();
  const usage = useUsage(removing?.id ?? null);
  const rows = sorted(defs.data ?? []);
  const fieldErrors = Object.fromEntries(
    Object.entries(definitionFieldErrors(save.error)).map(([k, v]) => [k, t(v)]),
  ) as Record<string, string>;
  const formError =
    save.error && Object.keys(fieldErrors).length === 0 ? translate(errorMessage(save.error)) : undefined;

  const open = (target: AttributeDefinition | 'new') => {
    save.reset();
    setEditing(target);
  };
  const done = (text: string) => {
    setNotice(text);
    setEditing(null);
  };

  return (
    <PageContainer>
      <PageHeader title={t('attributes.title')} description={t('attributes.description')} />
      <div role="tablist" aria-label={t('attributes.title')} className="flex gap-1 border-b">
        {MODELS.map((m) => (
          <button
            key={m}
            type="button"
            role="tab"
            aria-selected={model === m}
            onClick={() => {
              setModel(m);
              setNotice('');
            }}
            className="-mb-px border-transparent border-b-2 px-3 py-2 text-sm aria-selected:border-primary aria-selected:font-medium"
          >
            {t(`attributes.models.${m}`)}
          </button>
        ))}
      </div>
      <div className="flex justify-end">
        <Button type="button" onClick={() => open('new')}>
          <PlusIcon aria-hidden="true" />
          {t('attributes.new')}
        </Button>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {remove.error ? <p role="alert">{translate(errorMessage(remove.error))}</p> : null}
      {defs.isPending ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-10 w-full" />
          ))}
        </div>
      ) : defs.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('attributes.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void defs.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : rows.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('attributes.empty')}</EmptyTitle>
            <EmptyDescription>{t('attributes.emptyHint')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t(`attributes.models.${model}`)}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('attributes.table.name')}</TableHead>
              <TableHead scope="col">{t('attributes.table.key')}</TableHead>
              <TableHead scope="col">{t('attributes.table.type')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('attributes.table.actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((d) => (
              <TableRow key={d.id}>
                <TableCell>
                  <span className="font-medium">{d.name}</span>
                  {d.description ? (
                    <span className="block max-w-96 truncate text-xs text-muted-foreground">{d.description}</span>
                  ) : null}
                </TableCell>
                <TableCell className="font-mono text-xs">{d.key}</TableCell>
                <TableCell>
                  <Badge variant="outline">{t(`attributes.types.${d.type}`)}</Badge>
                  {d.requiredToResolve ? (
                    <Badge variant="secondary" className="ml-1">
                      {t('attributes.requiredBadge')}
                    </Badge>
                  ) : null}
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('attributes.editNamed', { name: d.name })}
                      onClick={() => open(d)}
                    >
                      <PencilIcon aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('attributes.deleteNamed', { name: d.name })}
                      onClick={() => {
                        remove.reset();
                        setRemoving(d);
                      }}
                    >
                      <Trash2Icon aria-hidden="true" />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <Sheet open={editing !== null} onOpenChange={(o) => (o ? undefined : setEditing(null))}>
        <SheetContent closeLabel={t('attributes.form.cancel')} className="overflow-y-auto">
          <SheetHeader>
            <SheetTitle>
              {editing === 'new' ? t('attributes.form.createTitle') : t('attributes.form.editTitle')}
            </SheetTitle>
            <SheetDescription>
              {editing === 'new' ? t('attributes.form.createDescription') : t('attributes.form.editDescription')}
            </SheetDescription>
          </SheetHeader>
          <div className="px-4 pb-4">
            {editing !== null ? (
              <AttributeForm
                key={editing === 'new' ? `new-${model}` : editing.id}
                model={model}
                editing={editing === 'new' ? undefined : editing}
                busy={save.isPending}
                error={formError}
                serverErrors={fieldErrors}
                inboxes={inboxes}
                onCancel={() => setEditing(null)}
                onCreate={(create) => save.mutate({ create }, { onSuccess: () => done(t('attributes.created')) })}
                onUpdate={(changes) =>
                  editing !== 'new' &&
                  save.mutate(
                    { id: editing.id, version: editing.version, changes },
                    { onSuccess: () => done(t('attributes.saved')) },
                  )
                }
              />
            ) : null}
          </div>
        </SheetContent>
      </Sheet>
      <AlertDialog open={removing !== null} onOpenChange={(o) => (o ? undefined : setRemoving(null))}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('attributes.remove.title', { name: removing?.name ?? '' })}</AlertDialogTitle>
            <AlertDialogDescription>
              {usage.isPending
                ? t('attributes.remove.counting')
                : (usage.data ?? 0) > 0
                  ? t('attributes.remove.count', { count: usage.data ?? 0 })
                  : t('attributes.remove.none')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('attributes.form.cancel')}</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={usage.isPending || remove.isPending}
              onClick={() => {
                if (!removing) return;
                remove.mutate(removing.id, { onSuccess: () => setNotice(t('attributes.deleted')) });
              }}
            >
              {t('attributes.remove.yes')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </PageContainer>
  );
}
